#!/usr/bin/env bash
# Opens the Elenchi of this server to others, with accounts and passwords: see docs/SERVER.md.
# Run on the server, with the account that runs Elenchi.
set -euo pipefail
umask 077
cd "$(dirname "$0")"

REALM=elenchi

die() { echo "✗ $*" >&2; exit 1; }
compose() { docker compose -f compose.yml "$@"; }
secret() { od -An -N32 -tx1 /dev/urandom | tr -d ' \n'; }

usage() {
	cat <<'EOF'
Usage :
  online.sh setup https://mon-domaine ADRESSE:PORT NOM
                         met Elenchi en ligne : connexion par mot de passe, à l'écoute sur ADRESSE:PORT
                         pour le proxy qui tient le HTTPS. NOM sera administrateur.
  online.sh add NOM      crée un compte et affiche son mot de passe provisoire
  online.sh password NOM donne un nouveau mot de passe provisoire
  online.sh block NOM    ferme un compte et ses connexions en cours. Ses textes restent
  online.sh unblock NOM  le rouvre
  online.sh list         les comptes
EOF
	exit 1
}

# -- settings, in .env (never in Git)
value() { [ -f .env ] && sed -n "s|^$1=||p" .env | tail -n 1 || true; }
put() {
	touch .env
	grep -v "^$1=" .env > .env.new || true
	printf '%s=%s\n' "$1" "$2" >> .env.new
	mv .env.new .env
}
keep() { [ -n "$(value "$1")" ] || put "$1" "$2"; }

name() { [[ "${1:-}" =~ ^[a-z0-9][a-z0-9_-]{1,23}$ ]] || die "Le nom doit avoir de 2 à 24 lettres minuscules sans accent, chiffres, - ou _"; }
online() { [ "$(value ELENCHI_AUTH_MODE)" = oidc ] || die "Commence par « online.sh setup »"; }

sql() { compose exec -T db psql -qAtX -v ON_ERROR_STOP=1 -U elenchi -d elenchi "$@"; }

# Runs lines of kcadm in the container of Keycloak, signed in. $1, $2… are given to them. No password in an argument.
keycloak() {
	local script=$1
	shift
	compose exec -T keycloak bash -c '
		set -euo pipefail
		config=$(mktemp); trap "rm -f $config" EXIT
		kc() { /opt/keycloak/bin/kcadm.sh "$@" --config "$config"; }
		KC_CLI_PASSWORD=$KC_BOOTSTRAP_ADMIN_PASSWORD kc config credentials --server http://localhost:8080/auth --realm master --user admin >/dev/null 2>&1 ||
			{ echo "Keycloak ne répond pas encore : réessaie dans une minute" >&2; exit 1; }
		'"$script" bash "$@"
}
ID='id=$(kc get users -r '$REALM' -q username="$1" -q exact=true --fields id --format csv --noquotes); [ -n "$id" ] || { echo "Aucun compte à ce nom" >&2; exit 1; };'

temporary() { # gives the account $1 a password to change at the first sign-in
	local password
	password=$(secret | cut -c1-16)
	printf '%s' "$password" | keycloak "$ID"'
		IFS= read -r password || true
		printf "{\"type\":\"password\",\"temporary\":true,\"value\":\"%s\"}" "$password" | kc update "users/$id/reset-password" -r '$REALM' -n -f - ' "$1"
	echo "  Adresse :                 $(value ELENCHI_PUBLIC_URL)"
	echo "  Nom :                     $1"
	echo "  Mot de passe provisoire : $password"
	echo "  Il faudra en choisir un autre, de 10 caractères au moins, à la première connexion."
}

setup() {
	local url=${1:-} door=${2:-} admin=${3:-} known
	[[ "$url" =~ ^https://[a-z0-9.-]+$ ]] || die "L'adresse doit être de la forme https://mon-domaine, sans rien après"
	[[ "$door" =~ ^[0-9]+(\.[0-9]+){3}:[0-9]+$ ]] || die "L'adresse d'écoute doit être de la forme 172.18.0.1:5175"
	[[ "$door" != 0.0.0.0:* ]] || die "0.0.0.0 ouvrirait Elenchi à tout Internet, sans HTTPS : donne l'adresse que le proxy peut joindre"
	name "$admin"
	known=$(value ELENCHI_PUBLIC_URL)
	[ -z "$known" ] || [ "$known" = "$url" ] || die "Elenchi est déjà en ligne à $known : ses comptes y sont liés"
	docker image inspect elenchi-server-site >/dev/null 2>&1 || die "Elenchi n'est pas construit ici : « Mettre à jour » dans le lanceur d'abord"
	docker run --rm --entrypoint grep elenchi-server-site -q '^:8081' /etc/caddy/Caddyfile ||
		die "La version en place est trop ancienne : « Mettre à jour » dans le lanceur d'abord"

	keep KEYCLOAK_DB_PASSWORD "$(secret)"
	keep KEYCLOAK_ADMIN_PASSWORD "$(secret)"
	keep ELENCHI_OIDC_CLIENT_SECRET "$(secret)"
	keep ELENCHI_SESSION_SECRET "$(secret)"
	chmod -R a+rX keycloak # read by the user of the container; it holds no secret
	put ELENCHI_PUBLIC_URL "$url"
	put ELENCHI_ALLOWED_ORIGINS "$url"
	put ELENCHI_OIDC_ISSUER "$url/auth/realms/$REALM"
	put ELENCHI_OIDC_DISCOVERY_URL "http://keycloak:8080/auth/realms/$REALM"
	put ELENCHI_OIDC_CLIENT_ID elenchi-web
	put ELENCHI_OIDC_PROMPT login
	keep ELENCHI_ADMIN_HANDLES "$admin"
	put ELENCHI_DOOR "$door"
	put ELENCHI_AUTH_MODE oidc
	put COMPOSE_PROFILES online # last: before it, nothing new is published

	compose up -d --quiet-pull
	echo "› la connexion s'ouvre, une minute environ…"
	for _ in $(seq 90); do
		if [[ "$(compose exec -T site wget -qO- http://api:8080/api/v1/auth/session 2>/dev/null)" == *'"mode":"oidc"'* ]]; then
			echo "✓ Elenchi demande maintenant un mot de passe, et écoute sur $door"
			[ -n "$(keycloak 'kc get users -r '$REALM' -q username="$1" -q exact=true --fields id --format csv --noquotes' "$admin")" ] || add "$admin"
			return
		fi
		[[ "$(compose ps --status restarting --services 2>/dev/null)" != *keycloak* ]] || break
		sleep 2
	done
	die "Elenchi ne répond pas : regarde « docker compose -f deploy/server/compose.yml logs api keycloak »"
}

add() {
	name "${1:-}"
	online
	local id linked
	id=$(keycloak 'kc create users -r '$REALM' -s username="$1" -s enabled=true -i' "$1") || die "Le compte n'a pas été créé (il existe peut-être déjà)"
	# Somebody who already wrote under this name, before there were passwords, finds their texts again.
	linked=$(sql -v subject="$(value ELENCHI_OIDC_ISSUER)|$id" -v handle="$1" <<-'EOF'
		UPDATE app_user SET oidc_subject = :'subject' WHERE handle = :'handle' AND oidc_subject IS NULL AND deleted_at IS NULL RETURNING handle;
	EOF
	)
	echo "✓ Compte créé"
	temporary "$1"
	[ -z "$linked" ] || echo "  Il reprend ce qui a déjà été écrit sous ce nom, du temps où il n'y avait pas de mot de passe."
}

password() {
	name "${1:-}"
	online
	temporary "$1"
}

enabled() {
	name "${1:-}"
	online
	local id
	id=$(keycloak "$ID"' kc update "users/$id" -r '$REALM' -s enabled="$2" >&2; echo "$id"' "$1" "$2")
	[ "$2" = true ] || sql -v subject="$(value ELENCHI_OIDC_ISSUER)|$id" <<-'EOF'
		DELETE FROM user_session WHERE user_id = (SELECT id FROM app_user WHERE oidc_subject = :'subject');
	EOF
}

case "${1:-}" in
	setup) shift; setup "$@" ;;
	add) add "${2:-}" ;;
	password) password "${2:-}" ;;
	block) enabled "${2:-}" false; echo "✓ Compte fermé" ;;
	unblock) enabled "${2:-}" true; echo "✓ Compte rouvert" ;;
	list) online; keycloak 'kc get users -r '$REALM' --fields username,enabled --format csv --noquotes' | sed 's/,true$//; s/,false$/ (fermé)/' ;;
	*) usage ;;
esac
