#!/usr/bin/env bash
# Backups of the Elenchi of this server, debates and accounts: see docs/SERVER.md.
# The service "backup" of compose.yml runs this file each day. Run by hand, it makes, lists and restores them.
set -euo pipefail
umask 077
cd "$(dirname "$0")"

DAYS=14   # one a day for two weeks,
MONTHS=12 # then the first of each month for a year
DUMPS=backups

die() { echo "✗ $*" >&2; exit 1; }
compose() { docker compose -f compose.yml "$@"; }
value() { [ ! -f "${2:-.env}" ] || sed -n "s|^$1=||p" "${2:-.env}" | tail -n 1; }
newest() { find "$DUMPS" -maxdepth 1 -name 'elenchi-*.tar.gz' 2>/dev/null | sort | tail -n 1; }

usage() {
	cat <<'EOF'
Usage :
  backup.sh now             sauvegarde tout de suite
  backup.sh list            les sauvegardes, la plus récente en dernier
  backup.sh restore FICHIER remet les débats et les comptes comme dans cette sauvegarde.
                            Ce qu'ils étaient juste avant est gardé
EOF
	exit 1
}

# -- in the container
once() {
	local work name
	name=elenchi-$(date -u +%Y-%m-%dT%H%M%SZ).tar.gz
	work=$(mktemp -d)
	# shellcheck disable=SC2064
	trap "rm -rf '$work' '$DUMPS/$name.part'" EXIT
	# Without the graph of AGE: it is made again from the tables, and it cannot be copied.
	PGPASSWORD=elenchi pg_dump -h db -U elenchi -d elenchi -Fc -N argument_graph -N ag_catalog -f "$work/elenchi.dump"
	pg_restore --list "$work/elenchi.dump" | grep 'TABLE DATA public debate ' >/dev/null || { echo "✗ sauvegarde incomplète"; return 1; }
	if [ "$(value COMPOSE_PROFILES)" = online ]; then
		PGPASSWORD=$(value KEYCLOAK_DB_PASSWORD) pg_dump -h accounts -U keycloak -d keycloak -Fc -f "$work/accounts.dump"
		pg_restore --list "$work/accounts.dump" | grep 'TABLE DATA public user_entity ' >/dev/null || { echo "✗ sauvegarde des comptes incomplète"; return 1; }
	fi
	[ ! -f .env ] || cp .env "$work/env"
	tar -C "$work" -czf "$DUMPS/$name.part" .
	chown --reference=backup.sh "$DUMPS/$name.part" # the account that runs all this can read it
	mv "$DUMPS/$name.part" "$DUMPS/$name"
	echo "✓ $name ($(du -h "$DUMPS/$name" | cut -f1))"
	tidy
}

# Keeps the last of each of the last days that have one, and the first of each of the last months.
tidy() {
	local all keep
	all=$(cd "$DUMPS" && find . -maxdepth 1 -name 'elenchi-*.tar.gz' | sed 's|^\./||' | sort)
	keep=$({ sort -r <<<"$all" | awk '!seen[substr($0, 1, 18)]++' | head -n "$DAYS"
		awk '!seen[substr($0, 1, 15)]++' <<<"$all" | tail -n "$MONTHS"; })
	grep -vxF -e "$keep" <<<"$all" | while read -r old; do rm -f "$DUMPS/$old"; done || true
}

daily() {
	while :; do
		if [ -z "$(find "$DUMPS" -maxdepth 1 -name 'elenchi-*.tar.gz' -mmin -1430)" ]; then
			bash backup.sh _once || echo "✗ la sauvegarde a échoué, nouvel essai dans une heure"
		fi
		sleep 3600 &
		wait $!
	done
}

# -- on the server
restore() {
	local file=${1:-} work aside
	[ -f "$file" ] || file=$DUMPS/$file
	[ -f "$file" ] || die "Donne le nom d'une sauvegarde : « backup.sh list »"
	work=$(mktemp -d)
	# shellcheck disable=SC2064
	trap "rm -rf '$work'" EXIT
	tar -xzf "$file" -C "$work"
	[ -f "$work/elenchi.dump" ] || die "Ce fichier n'est pas une sauvegarde d'Elenchi"
	aside=before_$(date -u +%Y%m%d%H%M%S)

	if [ ! -f .env ] && [ -f "$work/env" ]; then # a new server
		cp "$work/env" .env
	elif [ -f "$work/accounts.dump" ]; then
		[ "$(value ELENCHI_PUBLIC_URL)" = "$(value ELENCHI_PUBLIC_URL "$work/env")" ] ||
			die "Cette sauvegarde vient de $(value ELENCHI_PUBLIC_URL "$work/env") : ses comptes ne marcheraient pas ici"
		# Known by the accounts as they were.
		for key in ELENCHI_OIDC_CLIENT_SECRET KEYCLOAK_ADMIN_PASSWORD; do
			{ grep -v "^$key=" .env; echo "$key=$(value "$key" "$work/env")"; } > .env.new
			mv .env.new .env
		done
	fi

	compose up -d --quiet-pull --wait db
	compose --profile online stop api worker keycloak backup
	# If this stops halfway, what was there runs again.
	# shellcheck disable=SC2064
	trap "rm -rf '$work'; docker compose -f compose.yml up -d; echo '✗ La restauration s’est arrêtée avant la fin.' >&2" EXIT
	replace db elenchi elenchi "$aside" "CREATE EXTENSION age" < "$work/elenchi.dump"
	compose exec -T db psql -qX -v ON_ERROR_STOP=1 -U elenchi -d elenchi < ../../backend/db/migrations/0003_age.sql
	if [ -f "$work/accounts.dump" ]; then
		compose up -d --quiet-pull --wait accounts
		replace accounts keycloak keycloak "$aside" "" < "$work/accounts.dump"
	fi
	compose run --rm -T migrate
	compose up -d
	# shellcheck disable=SC2064
	trap "rm -rf '$work'" EXIT
	echo "✓ $(basename "$file") est en place. Les données d'avant sont gardées dans la base « $aside »."
}

# Puts the dump given on stdin in place of the database $3 of the service $1, and renames the one that was there.
# $5 is done first.
replace() {
	# shellcheck disable=SC2016
	compose exec -T "$1" sh -c '
		set -e
		export PGOPTIONS="-c client_min_messages=warning"
		dump=$(mktemp); trap "rm -f $dump" EXIT; cat > "$dump"
		sql() { psql -qX -v ON_ERROR_STOP=1 -U "$1" -d postgres -c "$2"; }
		sql "$1" "DROP DATABASE IF EXISTS restoring"
		sql "$1" "CREATE DATABASE restoring TEMPLATE template0"
		[ -z "$4" ] || psql -qX -v ON_ERROR_STOP=1 -U "$1" -d restoring -c "$4"
		pg_restore --exit-on-error --no-owner -U "$1" -d restoring "$dump"
		sql "$1" "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '\''$2'\''" >/dev/null
		sql "$1" "ALTER DATABASE \"$2\" RENAME TO \"$3\""
		sql "$1" "ALTER DATABASE restoring RENAME TO \"$2\""' sh "$2" "$3" "$4" "$5"
}

case "${1:-}" in
	_daily) trap 'exit 0' TERM INT; daily ;;
	_once) once ;;
	now) compose run --rm -T backup _once ;;
	list) find "$DUMPS" -maxdepth 1 -name 'elenchi-*.tar.gz' -printf '%f  %k Ko\n' 2>/dev/null | sort ;;
	newest) # for the launcher, which keeps a copy
		file=$(newest)
		[ -z "$file" ] || echo "backup:$(basename "$file"):$(sha256sum "$file" | cut -d' ' -f1)" ;;
	restore) restore "${2:-}" ;;
	*) usage ;;
esac
