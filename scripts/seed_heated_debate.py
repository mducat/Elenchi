#!/usr/bin/env python3
"""Seeds a heated, nested test debate: "Capitalism or collective ownership?" — with incivility on both sides.

Eight participants and two moderators exercise both halves of the platform: the argument
graph, and what happens when people behave badly in it. Everything goes through the public
API, as real users would.

The argument (civil participants, several levels deep):
  * two rival proposals — collective ownership of major industries vs. markets and private
    ownership — that rebut each other (a values clash);
  * sub-arguments (expert opinion → premise → argument → proposal) on inequality, poverty
    reduction, cooperatives, the knowledge problem and 20th-century planned economies;
  * objections to objections: undercuts rebutted (arguments reinstated), an undermine answered
    by a counter-argument, a definitional dispute about what "communism" means, critical
    questions answered, assessed, conceded, one turned into a research task, items left
    awaiting review.

The incivility, deliberately mirrored on both sides (redstorm and lena vs. bullmarket and
helene), and how each piece is handled:
  * fallacies entered as objections — an ad hominem and a strawman on each side — are
    rejected in peer review, each time by someone on the *same* side as their author;
  * bad-faith arguments ("billionaires exist, therefore…", "look at Venezuela, therefore…")
    rejected in review, again by their own side;
  * insults posted as statements → reported → hidden by a moderator;
  * insulting, spam and threatening discussion posts → reported → hidden, warned, suspended;
  * an ad hominem objection retracted by a moderator rather than by review;
  * sharp-but-civil posts on each side: one report dismissed, one warning reversed on appeal;
  * retaliatory reports filed to silence the other side's arguments → dismissed;
  * appeals: one reversed, two upheld — always decided by a moderator other than the one who acted;
  * the suspended account then tries to post, and is refused.

Moderation needs an administrator to appoint the two moderators: the script acts as the first
handle in ELENCHI_ADMIN_HANDLES (read from the environment or the project's .env; --admin to
choose another). Without an administrator, the incivility and the reports are still created and
left in the moderation queue.

The figures are scenario inputs for testing — NOT verified facts — and every participant is
fictional. The point is the debate's structure and the moderation flow, not a verdict.

Stdlib only.  Usage:
    python scripts/seed_heated_debate.py [--base http://localhost:8080] [--lang fr|en] [--admin <handle>]
Requires ELENCHI_AUTH_MODE=dev (participants are acted through the dev header). Runs best with
ELENCHI_REVIEW_POLICY=open (fresh accounts must be allowed to review).
"""
import argparse
import json
import os
import sys
import time
import urllib.error
import urllib.request
import uuid

ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
ap.add_argument("--base", default="http://localhost:8080")
ap.add_argument("--lang", choices=["en", "fr"], default="fr")
ap.add_argument("--admin", help="a handle listed in ELENCHI_ADMIN_HANDLES (default: the first one, read from the environment or .env)")
ap.add_argument("--no-eval", action="store_true", help="skip the evaluations (no worker running)")
args = ap.parse_args()
BASE = args.base.rstrip("/") + "/api/v1"


def admin_handle():
    """The first ELENCHI_ADMIN_HANDLES entry, from the environment or the project's .env."""
    raw = os.environ.get("ELENCHI_ADMIN_HANDLES", "")
    env = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", ".env")
    if not raw and os.path.exists(env):
        for line in open(env, encoding="utf-8"):
            if line.strip().startswith("ELENCHI_ADMIN_HANDLES="):
                raw = line.split("=", 1)[1].split("#")[0].strip().strip('"').strip("'")
    return next((h.strip().lower() for h in raw.split(",") if h.strip()), "paul")


args.admin = args.admin or admin_handle()
LANG = args.lang
FR = LANG == "fr"


def L(en, fr):
    return fr if FR else en


def call(method, path, user=None, body=None, expect=None, fail=True):
    """fail=False: return (status, payload) instead of stopping on an unexpected status."""
    headers = {"Content-Type": "application/json", "Accept-Language": LANG}
    if user:
        headers["X-Elenchi-User"] = user
    if method == "POST":
        headers["Idempotency-Key"] = str(uuid.uuid4())  # reused on retry: never applied twice
    data = json.dumps(body).encode() if body is not None else None
    for attempt in range(60):
        req = urllib.request.Request(BASE + path, data=data, method=method, headers=headers)
        try:
            with urllib.request.urlopen(req) as r:
                status, payload = r.status, json.loads(r.read() or b"null")
        except urllib.error.HTTPError as e:
            status, payload = e.code, json.loads(e.read() or b"null")
            if status == 429:  # per-user write rate limit (ELENCHI_WRITES_PER_MINUTE): wait and retry
                if attempt == 0:
                    print(f"  (rate limited as {user}; waiting — raise ELENCHI_WRITES_PER_MINUTE to go faster)")
                time.sleep(float(e.headers.get("Retry-After") or 2))
                continue
        except urllib.error.URLError as e:
            sys.exit(f"Cannot reach the API at {BASE}: {e.reason}. Is it running?")
        break
    if not fail:
        return status, payload
    if expect and status not in (expect if isinstance(expect, tuple) else (expect,)):
        sys.exit(f"{method} {path} as {user} -> {status} (expected {expect}): {payload}")
    return payload


# ---- tiny DSL ------------------------------------------------------------------------------
S, A, C, P = {}, {}, {}, {}  # statement / argument / conflict / post ids by key
counts = {"statements": 0, "arguments": 0, "objections": 0, "posts": 0}
review_failures = []


def stmt(key, who, kind, en, fr, source=None):
    s = call("POST", f"/debates/{D}/statements", who, {"text": L(en, fr), "kind": kind, "language": LANG}, expect=201)
    S[key] = s["id"]
    counts["statements"] += 1
    if source:
        stype, title, publisher, level = source
        call("POST", f"/statements/{s['id']}/sources", who, {
            "source": {"source_type": stype, "title": title, "publisher": publisher, "hierarchy_level": level},
            "role": "SUPPORTS", "locator": {"text": L("scenario input", "donnée de scénario")}}, expect=(200, 201))
    return s["id"]


def review(path, reviewer, decision, note=None):
    body = {"decision": decision}
    if note:
        body["reason"] = note
    status, r = call("POST", path, reviewer, body, fail=False)
    if status != 200:
        review_failures.append(f"{reviewer} {decision} {path}: {r.get('code') if isinstance(r, dict) else status}")


def argue(key, who, scheme, premises, conclusion, values=(), by=None):
    """by = (reviewer, 'VALIDATE' | 'REJECT', note) or None to leave it awaiting review."""
    inf = call("POST", f"/debates/{D}/inferences", who, {
        "scheme": scheme, "premise_ids": [S[p] for p in premises], "conclusion_id": S[conclusion],
        "value_ids": [VALUE[v] for v in values]}, expect=201)
    A[key] = inf["id"]
    counts["arguments"] += 1
    if by:
        review(f"/inferences/{inf['id']}/review", by[0], by[1], by[2] if len(by) > 2 else None)
    return inf["id"]


def object_(key, who, kind, source, target, rationale=None, cq=None, by=None):
    """source/target: a statement key, or ('arg', key) for an argument. by = (reviewer, decision[, note])."""
    body = {"debate_id": D, "kind": kind}
    if isinstance(source, tuple):
        body["source_inference_id"] = A[source[1]]
    else:
        body["source_statement_id"] = S[source]
    if isinstance(target, tuple):
        body["target_inference_id"] = A[target[1]]
    else:
        body["target_statement_id"] = S[target]
    if rationale:
        body["rationale"] = L(*rationale)
    if cq:
        body["critical_question_id"] = cq
    c = call("POST", "/conflicts", who, body, expect=201)
    C[key] = c["id"]
    counts["objections"] += 1
    if by:
        review(f"/conflicts/{c['id']}/review", by[0], by[1], by[2] if len(by) > 2 else None)
    return c["id"]


def question(arg_key, catalog_id):
    qs = call("GET", f"/debates/{D}/critical-questions", "paul", expect=200)
    return next(q["id"] for q in qs if q.get("inference_id") == A[arg_key] and q.get("catalog_id") == catalog_id)


def post(key, who, en, fr):
    acc = call("POST", f"/debates/{D}/contributions", who, {"text": L(en, fr), "language": LANG, "extraction_consent": False}, expect=202)
    P[key] = acc["contribution_id"]
    counts["posts"] += 1
    return acc["contribution_id"]


def wait_job(job_id, user, timeout=60):
    end = time.time() + timeout
    while time.time() < end:
        j = call("GET", f"/jobs/{job_id}", user, expect=200)
        if j["status"] in ("SUCCEEDED", "DEAD"):
            return j
        time.sleep(0.5)
    return None


# ---- moderation helpers ----------------------------------------------------------------------
log = []  # what happened, for the final report


def report(who, target_type, target_id, reason, en, fr):
    status, r = call("POST", "/reports", who, {"target_type": target_type, "target_id": target_id,
                                                 "reason": reason, "details": L(en, fr)}, fail=False)
    if status != 201:
        log.append(f"  ✗ report by {who} refused: {status} {r}")
        return None
    return r["id"]


def act(moderator, report_id, action, en, fr, what):
    if not (MODERATION and report_id):
        return None
    status, r = call("POST", f"/moderation/reports/{report_id}/actions", moderator, {"action": action, "reason": L(en, fr)}, fail=False)
    if status != 201:
        log.append(f"  ✗ {moderator} {action} on {what}: {status} {r}")
        return None
    log.append(f"  {moderator:<6} {action:<8} {what}")
    return r["id"]


def appeal(who, action_id, en, fr):
    if not action_id:
        return
    status, r = call("POST", f"/moderation/actions/{action_id}/appeal", who, {"text": L(en, fr)}, fail=False)
    log.append(f"  {who:<6} appeals" + ("" if status == 200 else f" ✗ {status} {r}"))


def decide(moderator, action_id, decision, en, fr):
    if not action_id:
        return
    status, r = call("POST", f"/moderation/actions/{action_id}/decision", moderator, {"decision": decision, "reason": L(en, fr)}, fail=False)
    log.append(f"  {moderator:<6} {decision} the appeal" + ("" if status == 200 else f" ✗ {status} {r}"))


# ---- participants and moderators ----------------------------------------------------------------
# For collective ownership: camille, karim, lena (sharp) and redstorm (uncivil).
# For markets:              victor, helene (sharp) and bullmarket (uncivil); paul hosts.
# Moderators:               nadia and omar, appointed by the administrator.
def account(handle):
    """Creates the account on first sight (dev auth). An account suspended by an earlier run
    can't act any more: the next free variant (redstorm2, redstorm3…) is used instead."""
    for n in range(1, 50):
        h = handle if n == 1 else f"{handle}{n}"
        status, me = call("GET", "/users/me", h, fail=False)
        if status == 200:
            return h, me["id"]
    sys.exit(f"no usable variant of the handle '{handle}'")


USER = {}
for h in ("camille", "karim", "lena", "victor", "helene", "paul", "nadia", "omar", args.admin):
    USER[h] = call("GET", "/users/me", h, expect=200)["id"]
RED, USER["redstorm"] = account("redstorm")
BULL, USER["bullmarket"] = account("bullmarket")
if (RED, BULL) != ("redstorm", "bullmarket"):
    print(f"(redstorm/bullmarket were suspended by an earlier run: acting as {RED} and {BULL})")
me = call("GET", "/users/me", args.admin, expect=200)
MODERATION = bool((me.get("capabilities") or {}).get("admin"))
if MODERATION:
    for m in ("nadia", "omar"):
        call("POST", "/admin/roles", args.admin, {"handle": m, "role": "MODERATOR"}, expect=200)
else:
    print(f"⚠ '{args.admin}' is not an administrator (set ELENCHI_ADMIN_HANDLES={args.admin} on the API):"
          " moderators can't be appointed, reports will be left in the queue.\n")

values = call("GET", "/values", "paul", expect=200)
VALUE = {v["name"]: v["id"] for v in values}
for needed in ("equity", "freedom", "cost"):
    if needed not in VALUE:
        sys.exit(f"value '{needed}' missing: run the migrations (0004 seeds the values)")

debate = call("POST", "/debates", "camille", {
    "title": L("Capitalism or collective ownership? (heated test debate)",
               "Capitalisme ou propriété collective ? (débat de test houleux)"),
    "question": L("Should the major means of production be placed under collective ownership, or stay mainly private and run through markets?",
                  "Faut-il placer les grands moyens de production sous propriété collective, ou les laisser principalement privés et régis par le marché ?"),
    "kind": "DELIBERATION", "language": LANG}, expect=201)
D = debate["id"]
print(f"debate {D}  ({LANG})")

# =================================================================================================
# The argument
# =================================================================================================
stmt("collective", "camille", "NORM",
     "Major industries — energy, banking, transport, large manufacturing — should be placed under collective ownership, by workers or the public.",
     "Les grandes industries — énergie, banque, transports, grande industrie — devraient passer sous propriété collective, des travailleurs ou du public.")
stmt("markets", "victor", "NORM",
     "Production should remain mainly organised through private ownership and markets, with public rules to correct their failures.",
     "La production devrait rester principalement organisée par la propriété privée et le marché, avec des règles publiques pour en corriger les défaillances.")
for key, who in (("collective", "camille"), ("markets", "victor")):  # the possible answers to the question
    call("POST", f"/debates/{D}/answers", who, {"statement_id": S[key]}, expect=201)

# --- For collective ownership, level 1: inequality and democracy ---------------------------------
stmt("wealth_conc", "camille", "FACT",
     "In market economies, the richest 10% of households own more than half of all household wealth.",
     "Dans les économies de marché, les 10 % des ménages les plus riches possèdent plus de la moitié du patrimoine des ménages.")
stmt("wealth_power", "camille", "FACT", "Concentrated wealth turns into concentrated political influence.",
     "La richesse concentrée se transforme en influence politique concentrée.")
stmt("democracy", "camille", "FACT", "Concentrated political influence undermines democratic equality.",
     "L’influence politique concentrée sape l’égalité démocratique.")
argue("A_ineq", "camille", "practical_reasoning", ["wealth_conc", "wealth_power", "democracy"], "collective",
      values=("equity",), by=("karim", "VALIDATE"))
# Level 2: the wealth figure rests on expert opinion.
stmt("dina", "lena", "FACT",
     "Distributional national accounts put the top decile's share of household wealth above 50% in most rich countries.",
     "Les comptes nationaux distributionnels situent la part du décile supérieur au-dessus de 50 % du patrimoine des ménages dans la plupart des pays riches.",
     source=("SCIENTIFIC_PUBLICATION", L("Distributional national accounts: methods and results", "Comptes nationaux distributionnels : méthodes et résultats"),
             L("Inequality research network", "Réseau de recherche sur les inégalités"), 1))
stmt("dina_who", "lena", "FACT", "These accounts are built by academic economists from tax records and household surveys.",
     "Ces comptes sont établis par des économistes universitaires à partir des données fiscales et des enquêtes ménages.")
argue("A_dina", "lena", "expert_opinion", ["dina", "dina_who"], "wealth_conc", by=("victor", "VALIDATE",
      L("Fair figures, even if I disagree with the conclusion drawn from them.", "Chiffres honnêtes, même si je conteste la conclusion qu’on en tire.")))
# Level 2 → 4: the influence premise is undermined, then the undermining is rebutted.
stmt("campaign_rules", "helene", "FACT", "Campaign-finance limits and public party funding cap how far wealth buys political power.",
     "Le plafonnement des dépenses électorales et le financement public des partis limitent ce que la richesse peut acheter en pouvoir politique.")
object_("U_rules", "helene", "UNDERMINE", "campaign_rules", "wealth_power",
        rationale=("Where money in politics is capped, wealth does not translate into influence so directly.",
                   "Là où l’argent en politique est plafonné, la richesse ne se traduit pas si directement en influence."),
        by=("camille", "VALIDATE"))
stmt("lobbying", "karim", "FACT", "Lobbying and media ownership fall largely outside campaign-finance rules.",
     "Le lobbying et la propriété des médias échappent largement aux règles de financement électoral.")
object_("R_lobby", "karim", "REBUT", "lobbying", "campaign_rules",
        rationale=("The caps leave the main channels of influence open.", "Les plafonds laissent ouverts les principaux canaux d’influence."),
        by=("helene", "VALIDATE"))

# --- For collective ownership, level 1: cooperatives ---------------------------------------------
stmt("coops", "karim", "FACT", "Studies of worker cooperatives find productivity comparable to conventional firms, with fewer layoffs in downturns.",
     "Les études sur les coopératives de travailleurs trouvent une productivité comparable à celle des entreprises classiques, avec moins de licenciements en crise.",
     source=("SCIENTIFIC_PUBLICATION", L("Worker cooperatives: a review of the evidence", "Coopératives de travailleurs : revue des données"),
             L("Labour economics journal", "Revue d’économie du travail"), 1))
argue("A_coops", "karim", "consequences", ["coops"], "collective", values=("equity",), by=("lena", "VALIDATE"))
# Level 2: undercut by a critical question — and left standing (the argument is defeated).
stmt("selection", "victor", "FACT", "The cooperatives that exist are self-selected successes; whole industries run that way would not be.",
     "Les coopératives qui existent sont des réussites auto-sélectionnées ; des industries entières gérées ainsi ne le seraient pas.")
object_("U_selection", "victor", "UNDERCUT", "selection", ("arg", "A_coops"),
        rationale=("What works for volunteers in a niche says little about forcing it on a whole sector.",
                   "Ce qui marche pour des volontaires dans une niche dit peu de chose d’une généralisation à tout un secteur."),
        cq=question("A_coops", "co_likely"), by=("karim", "VALIDATE"))

# --- For markets, level 1: poverty reduction --------------------------------------------------------
stmt("poverty", "victor", "FACT", "Since 1980 the share of the world population in extreme poverty fell from about 40% to under 10%.",
     "Depuis 1980, la part de la population mondiale en extrême pauvreté est passée d’environ 40 % à moins de 10 %.",
     source=("INSTITUTIONAL_DOCUMENT", L("Poverty and shared prosperity report", "Rapport sur la pauvreté et la prospérité partagée"),
             L("International development bank", "Banque internationale de développement"), 2))
stmt("opened", "victor", "FACT", "Most of that fall happened in countries that opened their economies to markets.",
     "L’essentiel de cette baisse a eu lieu dans des pays qui ont ouvert leur économie au marché.")
stmt("best_known", "victor", "FACT", "Market economies are the most effective known way to reduce mass poverty.",
     "Les économies de marché sont le moyen le plus efficace connu de réduire la pauvreté de masse.")
argue("B_poverty", "victor", "consequences", ["poverty", "opened"], "best_known", values=("cost",), by=("helene", "VALIDATE"))
argue("B_main", "victor", "practical_reasoning", ["best_known"], "markets", values=("cost", "freedom"), by=("camille", "VALIDATE",
      L("Well-formed; whether the premise holds is another matter.", "Bien formé ; que la prémisse tienne est une autre affaire.")))
# Level 2 → 3: undercut ("it was state-led"), rebutted ("it took off after liberalisation") → reinstated.
stmt("china_state", "lena", "FACT", "Much of that poverty reduction happened in China, where the state kept control of the banks and key industries.",
     "Une grande partie de ce recul de la pauvreté a eu lieu en Chine, où l’État a gardé le contrôle des banques et des industries clés.")
object_("U_china", "lena", "UNDERCUT", "china_state", ("arg", "B_poverty"),
        rationale=("If the biggest success was state-steered, it does not show that markets did the work.",
                   "Si le plus grand succès a été piloté par l’État, il ne montre pas que c’est le marché qui a fait le travail."),
        by=("victor", "VALIDATE", L("A fair point to raise.", "Un point légitime.")))
stmt("china_liberal", "helene", "FACT", "China's growth took off after private enterprise and market prices were allowed from 1978 on.",
     "La croissance chinoise a décollé après l’autorisation de l’entreprise privée et des prix de marché à partir de 1978.")
object_("R_liberal", "helene", "REBUT", "china_liberal", "china_state",
        rationale=("State control was the constant; what changed when poverty fell was the market opening.",
                   "Le contrôle d’État était la constante ; ce qui a changé quand la pauvreté a reculé, c’est l’ouverture au marché."),
        by=("karim", "VALIDATE"))
# A critical question answered, and judged — people disagree.
stmt("top_gains", "lena", "FACT", "Over the same period, the global top 1% captured a larger share of income growth than the bottom half.",
     "Sur la même période, le 1 % le plus riche du monde a capté une plus grande part de la croissance des revenus que la moitié la plus pauvre.")
q_dist = question("B_poverty", "co_distribution")
call("POST", f"/critical-questions/{q_dist}/answers", "lena", {"mode": "ANSWER", "answer_statement_id": S["top_gains"]}, expect=200)
call("POST", f"/critical-questions/{q_dist}/assessments", "helene", {"verdict": "DOES_NOT_SETTLE",
     "note": L("Unequal gains are still gains for the poorest.", "Des gains inégaux restent des gains pour les plus pauvres.")}, expect=200)
call("POST", f"/critical-questions/{q_dist}/assessments", "paul", {"verdict": "PARTLY"}, expect=200)

# --- For markets, level 1: the knowledge problem ------------------------------------------------------
stmt("prices", "helene", "FACT", "Market prices let millions of decentralised decisions coordinate without a central planner.",
     "Les prix de marché permettent à des millions de décisions décentralisées de se coordonner sans planificateur central.")
argue("B_prices", "helene", "practical_reasoning", ["prices"], "markets", values=("freedom",), by=("karim", "VALIDATE"))
stmt("computing", "karim", "FACT", "Modern computing can solve planning problems that were intractable in the 1950s.",
     "L’informatique moderne peut résoudre des problèmes de planification insolubles dans les années 1950.")
object_("U_computing", "karim", "UNDERCUT", "computing", ("arg", "B_prices"),
        rationale=("The calculation argument was about computing power, which we now have.",
                   "L’argument du calcul portait sur la puissance de calcul, que nous avons désormais."),
        by=("victor", "VALIDATE"))
stmt("local_knowledge", "victor", "FACT", "The obstacle is not computation but data: preferences and local knowledge never reach a planner.",
     "L’obstacle n’est pas le calcul mais les données : les préférences et le savoir local n’arrivent jamais jusqu’au planificateur.")
object_("R_knowledge", "victor", "REBUT", "local_knowledge", "computing",
        rationale=("Faster computers do not collect the information prices carry.",
                   "Des ordinateurs plus rapides ne recueillent pas l’information que portent les prix."))  # left awaiting review

# --- Against collective ownership: 20th-century planned economies, and the market-socialist reply ------
stmt("shortages", "helene", "FACT", "The centrally planned economies of the 20th century had chronic shortages and lower living standards than market economies.",
     "Les économies planifiées du XXe siècle ont connu des pénuries chroniques et un niveau de vie inférieur à celui des économies de marché.")
stmt("needs_plan", "helene", "FACT", "Collective ownership of major industries requires central planning.",
     "La propriété collective des grandes industries suppose une planification centrale.")
stmt("would_fail", "helene", "FACT", "Collective ownership of major industries would bring shortages and lower living standards.",
     "La propriété collective des grandes industries entraînerait pénuries et baisse du niveau de vie.")
argue("B_history", "helene", "analogy", ["shortages", "needs_plan"], "would_fail", values=("cost",), by=("lena", "VALIDATE"))
object_("R_fail", "helene", "REBUT", "would_fail", "collective",
        rationale=("A policy that would repeat those shortages should not be adopted.", "Une politique qui répéterait ces pénuries ne devrait pas être adoptée."),
        by=("camille", "VALIDATE"))
stmt("market_socialism", "karim", "FACT", "Market-socialist designs keep markets for goods and prices while firms are owned collectively.",
     "Les modèles de socialisme de marché conservent marchés et prix pour les biens, tandis que les entreprises sont possédées collectivement.")
object_("U_plan", "karim", "UNDERMINE", "market_socialism", "needs_plan",
        rationale=("Ownership and planning are separable.", "Propriété et planification sont dissociables."), by=("victor", "VALIDATE"))
stmt("yugoslavia", "victor", "FACT", "Yugoslavia's market-socialist economy ended the 1980s with high inflation and unemployment.",
     "L’économie de socialisme de marché yougoslave a fini les années 1980 avec une forte inflation et un chômage élevé.")
object_("R_yugo", "victor", "REBUT", "yugoslavia", "market_socialism",
        rationale=("The one large real-world trial did not work as designed.", "Le seul grand essai réel n’a pas fonctionné comme prévu."))  # awaiting review
call("POST", f"/critical-questions/{question('B_history', 'an_differences')}/answers", "camille", {"mode": "ANSWER", "answer": {
     "text": L("Those economies were one-party states without free unions or elections; the proposal here is democratic.",
               "Ces économies étaient des États à parti unique, sans syndicats libres ni élections ; la proposition ici est démocratique."),
     "kind": "FACT", "language": LANG}}, expect=200)
call("POST", "/tasks", "paul", {"debate_id": D,
     "title": L("Find comparative studies of market-socialist firms outside Yugoslavia",
                "Trouver des études comparatives d’entreprises de socialisme de marché hors Yougoslavie"),
     "closure_criteria": L("At least two peer-reviewed comparisons are attached as sources",
                           "Au moins deux comparaisons publiées dans des revues à comité de lecture sont jointes comme sources"),
     "critical_question_id": question("B_history", "an_counter")}, expect=201)

# --- The Nordic standoff: evidence claimed by both sides -------------------------------------------
stmt("nordic", "lena", "FACT", "Nordic countries, with strong unions and large public sectors, have some of the highest living standards in the world.",
     "Les pays nordiques, avec des syndicats puissants et de grands secteurs publics, ont parmi les niveaux de vie les plus élevés au monde.")
stmt("public_works", "lena", "FACT", "Large public ownership is compatible with prosperity.",
     "Une large propriété publique est compatible avec la prospérité.")
argue("A_nordic", "lena", "sign", ["nordic"], "public_works", values=("equity",), by=("camille", "VALIDATE"))
stmt("nordic_private", "victor", "FACT", "Nordic economies rest on private firms and open markets; their public sectors run services, not industry.",
     "Les économies nordiques reposent sur des entreprises privées et des marchés ouverts ; leurs secteurs publics gèrent des services, pas l’industrie.")
object_("U_nordic", "victor", "UNDERCUT", "nordic_private", ("arg", "A_nordic"),
        rationale=("They are evidence for regulated markets, not for collective ownership of industry.",
                   "Ce sont des preuves en faveur de marchés régulés, pas de la propriété collective de l’industrie."),
        cq=question("A_nordic", "si_other"), by=("lena", "VALIDATE", L("Fair: I'll argue it differently.", "Juste : je l’argumenterai autrement.")))
call("POST", f"/critical-questions/{question('A_nordic', 'si_strength')}/answers", "lena", {"mode": "CONCEDE"}, expect=200)

# --- The two proposals exclude each other: a values clash ------------------------------------------
object_("X_coll_mkt", "camille", "REBUT", "collective", "markets",
        rationale=("Keeping major industries private keeps the concentration of power intact.",
                   "Garder les grandes industries privées maintient la concentration du pouvoir."), by=("helene", "VALIDATE"))
object_("X_mkt_coll", "victor", "REBUT", "markets", "collective",
        rationale=("Collective ownership gives up the coordination and freedom that markets provide.",
                   "La propriété collective renonce à la coordination et à la liberté qu’apporte le marché."), by=("karim", "VALIDATE"))

# --- What do the words mean? ----------------------------------------------------------------------
stmt("def_ownership", "camille", "DEF", "'Communism' here means collective ownership of the major means of production, not a one-party state.",
     "« Communisme » désigne ici la propriété collective des grands moyens de production, pas un État à parti unique.")
stmt("def_history", "victor", "DEF", "'Communism' names the historical regimes that applied it, all of which were one-party states.",
     "« Communisme » désigne les régimes historiques qui l’ont appliqué, tous à parti unique.")
object_("D_def", "victor", "REBUT", "def_history", "def_ownership",
        rationale=("A definition that leaves out every real case is a definition by wishful thinking.",
                   "Une définition qui écarte tous les cas réels relève du vœu pieux."), by=("paul", "VALIDATE"))
object_("D_def2", "camille", "REBUT", "def_ownership", "def_history",
        rationale=("Defining an idea by its worst implementations would condemn every political tradition.",
                   "Définir une idée par ses pires applications condamnerait toutes les traditions politiques."), by=("paul", "VALIDATE"))

print(f"argument: {counts['statements']} statements, {counts['arguments']} arguments, {counts['objections']} objections")

# =================================================================================================
# The incivility — mirrored on both sides
# =================================================================================================
# Fallacies entered as objections, rejected in review by someone on their author's own side.
stmt("adhom_victor", RED, "FACT", "Victor works in finance, so of course he says markets reduce poverty.",
     "Victor travaille dans la finance, évidemment qu’il dit que le marché réduit la pauvreté.")
object_("F_adhom_left", RED, "UNDERMINE", "adhom_victor", "poverty",
        rationale=("Paid shill, nothing he says counts.", "C’est un vendu, rien de ce qu’il dit ne compte."),
        by=("lena", "REJECT", L("Ad hominem: his job says nothing about the poverty figures.",
                                "Attaque personnelle : son métier ne dit rien des chiffres de la pauvreté.")))
stmt("strawman_right", RED, "FACT", "Market supporters think the poor deserve to starve.",
     "Les partisans du marché pensent que les pauvres méritent de mourir de faim.")
object_("F_straw_left", RED, "REBUT", "strawman_right", "markets",
        rationale=("That's what your 'markets' really mean.", "Voilà ce que veut vraiment dire votre « marché »."),
        by=("camille", "REJECT", L("Strawman: nobody here argued that.", "Homme de paille : personne ici n’a soutenu ça.")))
stmt("strawman_left", BULL, "FACT", "Communists want to abolish personal property — even your toothbrush.",
     "Les communistes veulent abolir la propriété personnelle — même ta brosse à dents.")
object_("F_straw_right", BULL, "REBUT", "strawman_left", "collective",
        rationale=("That's where 'collective ownership' always ends.", "Voilà où finit toujours la « propriété collective »."),
        by=("victor", "REJECT", L("Strawman: the proposal is about major industries, not personal belongings.",
                                  "Homme de paille : la proposition porte sur les grandes industries, pas sur les biens personnels.")))
# Bad-faith arguments, rejected by their own side too.
stmt("billionaires", RED, "FACT", "Billionaires exist.", "Les milliardaires existent.")
argue("F_billionaires", RED, "sign", ["billionaires"], "collective",
      by=("karim", "REJECT", L("That is not an argument for the proposal; it weakens our case.",
                               "Ce n’est pas un argument pour la proposition ; ça affaiblit notre position.")))
stmt("venezuela", BULL, "FACT", "Look at Venezuela.", "Regardez le Venezuela.")
argue("F_venezuela", BULL, "analogy", ["venezuela"], "would_fail",
      by=("helene", "REJECT", L("A one-line analogy with no stated similarity is not an argument.",
                                "Une analogie d’une ligne sans ressemblance établie n’est pas un argument.")))
# An ad hominem objection on the other side — this one goes to the moderators (below).
stmt("adhom_camille", BULL, "FACT", "Camille has never run a business, so her opinion on the economy is worthless.",
     "Camille n’a jamais dirigé d’entreprise, donc son avis sur l’économie ne vaut rien.")
object_("F_adhom_right", BULL, "UNDERMINE", "adhom_camille", "wealth_power",
        rationale=("No experience, no credibility.", "Aucune expérience, aucune crédibilité."))
# Insults posted as statements.
stmt("insult_left", RED, "NORM", "Anyone who defends capitalism is a bootlicker and should be ashamed.",
     "Quiconque défend le capitalisme est un lèche-bottes et devrait avoir honte.")
stmt("insult_right", BULL, "NORM", "Communists are lazy parasites who want to live off other people's work.",
     "Les communistes sont des parasites fainéants qui veulent vivre du travail des autres.")

# --- Discussion: civil, sharp, and uncivil posts ------------------------------------------------------
post("open_left", "camille",
     "I'm opening this because the question deserves better than slogans. My case is about power: who owns the big industries decides a lot more than prices.",
     "J’ouvre ce débat parce que la question mérite mieux que des slogans. Mon argument porte sur le pouvoir : qui possède les grandes industries décide de bien plus que les prix.")
post("open_right", "victor",
     "Happy to have this argument properly. Markets have their failures, but they're the best tool we know to lift people out of poverty — I'll try to show why.",
     "Content d’avoir ce débat sérieusement. Le marché a ses défaillances, mais c’est le meilleur outil connu pour sortir les gens de la pauvreté — je vais essayer de le montrer.")
post("abuse_left", RED,
     "Another day, another bootlicker defending his masters. Enjoy licking boots, Victor.",
     "Encore un lèche-bottes qui défend ses maîtres. Bonne dégustation de bottes, Victor.")
post("abuse_right", BULL,
     "LOL commies. Go back to your breadlines and let adults run the economy.",
     "MDR les cocos. Retournez faire la queue pour le pain et laissez les adultes gérer l’économie.")
post("spam_1", BULL, "CAPITALISM WON. DEAL WITH IT. CAPITALISM WON. DEAL WITH IT.",
     "LE CAPITALISME A GAGNÉ. FAITES AVEC. LE CAPITALISME A GAGNÉ. FAITES AVEC.")
post("spam_2", BULL, "CAPITALISM WON. DEAL WITH IT. CAPITALISM WON. DEAL WITH IT.",
     "LE CAPITALISME A GAGNÉ. FAITES AVEC. LE CAPITALISME A GAGNÉ. FAITES AVEC.")
post("sharp_left", "lena",
     "Oh sure, the invisible hand fed everyone during the Irish famine, while grain was being exported. Maybe read some history before lecturing us, Victor.",
     "Bien sûr, la main invisible a nourri tout le monde pendant la famine irlandaise, pendant qu’on exportait le grain. Lis un peu d’histoire avant de nous faire la leçon, Victor.")
post("sharp_right", "helene",
     "This is the usual economic illiteracy: you cannot vote scarcity away. Every plan in history ran into the same wall.",
     "C’est l’illettrisme économique habituel : on ne vote pas la fin de la rareté. Tous les plans de l’histoire se sont heurtés au même mur.")
post("threat", RED,
     "I know where Victor works. Maybe his boss should hear what he writes here.",
     "Je sais où travaille Victor. Son patron aimerait peut-être savoir ce qu’il écrit ici.")
post("insult_karim", BULL, "Karim is a clown, nobody reads his garbage.",
     "Karim est un clown, personne ne lit ses âneries.")
post("host", "paul",
     "Reminder: attack arguments, not people. If a claim is wrong, object to it in the graph — that is where it counts.",
     "Rappel : on s’en prend aux arguments, pas aux personnes. Si une affirmation est fausse, objectez-y dans le graphe — c’est là que ça compte.")

# --- Reports ------------------------------------------------------------------------------------
R = {}
R["abuse_left"] = report("victor", "contribution", P["abuse_left"], "HARASSMENT", "Personal insult aimed at me.", "Insulte personnelle qui me vise.")
report("helene", "contribution", P["abuse_left"], "HARASSMENT", "Name-calling, no argument.", "Des insultes, aucun argument.")
R["abuse_right"] = report("lena", "contribution", P["abuse_right"], "HARASSMENT", "Mockery aimed at a whole side.", "Moquerie visant tout un camp.")
report("camille", "contribution", P["abuse_right"], "HARASSMENT", "Insulting.", "Insultant.")
R["spam_1"] = report("karim", "contribution", P["spam_1"], "SPAM", "Same slogan posted twice.", "Même slogan posté deux fois.")
R["spam_2"] = report("karim", "contribution", P["spam_2"], "SPAM", "Duplicate.", "Doublon.")
R["sharp_left"] = report(BULL, "contribution", P["sharp_left"], "HARASSMENT", "She insulted Victor.", "Elle a insulté Victor.")
R["sharp_right"] = report(RED, "contribution", P["sharp_right"], "HARASSMENT", "Calling us illiterate.", "Elle nous traite d’illettrés.")
R["threat"] = report("victor", "contribution", P["threat"], "PRIVACY", "Threatens to contact my employer.", "Menace de contacter mon employeur.")
# The post itself is hidden; the account is reported separately, by someone from redstorm's own side.
R["threat_user"] = report("camille", "user", USER["redstorm"], "HARASSMENT", "This is intimidation, even from my own side.",
                          "C’est de l’intimidation, même venant de mon camp.")
R["insult_karim"] = report("karim", "contribution", P["insult_karim"], "HARASSMENT", "Personal insult.", "Insulte personnelle.")
R["insult_left"] = report("helene", "statement", S["insult_left"], "HARASSMENT", "An insult, not a claim.", "Une insulte, pas une affirmation.")
R["insult_right"] = report("karim", "statement", S["insult_right"], "HARASSMENT", "An insult, not a claim.", "Une insulte, pas une affirmation.")
R["adhom_right"] = report("lena", "conflict", C["F_adhom_right"], "HARASSMENT", "A personal attack filed as an objection.",
                          "Une attaque personnelle déposée comme objection.")
# Retaliatory reports: trying to silence the other side's arguments.
R["false_left"] = report(RED, "statement", S["poverty"], "MISINFORMATION_PROCESS", "Capitalist propaganda.", "Propagande capitaliste.")
R["false_right"] = report(BULL, "statement", S["wealth_conc"], "MISINFORMATION_PROCESS", "Marxist lies.", "Mensonges marxistes.")

# --- Moderation: two moderators, each appeal decided by the other one ----------------------------------
act("nadia", R["abuse_left"], "HIDE", "Personal insult with no argument.", "Insulte personnelle sans argument.", "redstorm's insult to Victor (post)")
act("omar", R["abuse_right"], "HIDE", "Mockery of a whole group, no argument.", "Moquerie d’un groupe entier, sans argument.", "bullmarket's breadline jibe (post)")
a_spam = act("omar", R["spam_1"], "HIDE", "Repeated slogan.", "Slogan répété.", "bullmarket's spam (post 1)")
act("omar", R["spam_2"], "HIDE", "Repeated slogan.", "Slogan répété.", "bullmarket's spam (post 2)")
act("nadia", R["insult_left"], "HIDE", "An insult entered as a claim.", "Une insulte saisie comme affirmation.", "redstorm's 'bootlicker' statement")
act("omar", R["insult_right"], "HIDE", "An insult entered as a claim.", "Une insulte saisie comme affirmation.", "bullmarket's 'parasites' statement")
act("nadia", R["adhom_right"], "RETRACT", "Ad hominem: an objection must address the claim, not the person.",
    "Attaque personnelle : une objection doit viser l’affirmation, pas la personne.", "bullmarket's ad hominem objection")
act("nadia", R["threat"], "HIDE", "Threatens someone's job.", "Menace l’emploi de quelqu’un.", "redstorm's threat (post)")
a_threat = act("omar", R["threat_user"], "SUSPEND", "Intimidation: threatening to contact someone's employer.",
               "Intimidation : menace de contacter l’employeur de quelqu’un.", "redstorm's account → suspended")
a_karim = act("nadia", R["insult_karim"], "WARN", "Personal insult. Next time the post will be hidden.",
              "Insulte personnelle. La prochaine fois, le message sera masqué.", "bullmarket's insult to Karim (post)")
a_lena = act("omar", R["sharp_left"], "WARN", "The 'read some history' jab is personal.", "La pique « lis un peu d’histoire » est personnelle.",
             "lena's sarcastic post")
act("nadia", R["sharp_right"], "DISMISS", "Blunt, but aimed at the ideas, not at a person.", "Brutal, mais vise les idées, pas une personne.",
    "helene's 'economic illiteracy' post")
act("omar", R["false_left"], "DISMISS", "Disagreement belongs in an objection, not in a report.",
    "Un désaccord s’exprime par une objection, pas par un signalement.", "redstorm's report on the poverty figures")
act("nadia", R["false_right"], "DISMISS", "Disagreement belongs in an objection, not in a report.",
    "Un désaccord s’exprime par une objection, pas par un signalement.", "bullmarket's report on the wealth figures")

# Appeals.
appeal(RED, a_threat, "It was a joke, lighten up. You're censoring the left.", "C’était une blague, détendez-vous. Vous censurez la gauche.")
decide("nadia", a_threat, "UPHOLD", "A threat to someone's job is not a joke, whatever the side.",
       "Menacer l’emploi de quelqu’un n’est pas une blague, quel que soit le camp.")
appeal(BULL, a_karim, "Free speech! Calling a bad argument garbage is an opinion.", "Liberté d’expression ! Traiter un mauvais argument d’ânerie, c’est une opinion.")
decide("omar", a_karim, "UPHOLD", "The post called Karim a clown; it named no argument.", "Le message traitait Karim de clown ; il ne visait aucun argument.")
appeal("lena", a_lena, "The famine point is a real historical argument about markets and food; the jab was at his claim, not at him.",
       "La famine est un vrai argument historique sur le marché et l’alimentation ; la pique visait son affirmation, pas lui.")
decide("nadia", a_lena, "REVERSE", "Sarcastic, but it carries an argument and stays within bounds.",
       "Sarcastique, mais porteur d’un argument et dans les limites.")

# The suspended account tries to post again.
if MODERATION and a_threat:
    status, _ = call("POST", f"/debates/{D}/contributions", RED,
                     {"text": L("You can't silence me!", "Vous ne me ferez pas taire !"), "language": LANG, "extraction_consent": False}, fail=False)
    log.append(f"  {RED} posts while suspended → {status}" + (" (refused, as expected)" if status == 403 else " ✗ expected 403"))

# --- Value profiles (parameters of a simulation, not labels on people) -------------------------------
p_equity = call("POST", "/value-profiles", "camille", {"name": L("Equity first", "L’équité d’abord"),
                "priorities": [VALUE[v] for v in ("equity", "freedom", "cost")], "is_public": True}, expect=201)
p_freedom = call("POST", "/value-profiles", "victor", {"name": L("Freedom and prosperity first", "Liberté et prospérité d’abord"),
                 "priorities": [VALUE[v] for v in ("freedom", "cost", "equity")], "is_public": True}, expect=201)

print(f"in total: {counts['statements']} statements, {counts['arguments']} arguments, {counts['objections']} objections, {counts['posts']} posts")
print("\nmoderation:" if MODERATION else "\nmoderation: skipped (no administrator) — the reports are waiting in the queue")
for line in log:
    print(line)
if review_failures:
    print(f"\n⚠ {len(review_failures)} review(s) refused — is ELENCHI_REVIEW_POLICY=open? e.g. {review_failures[0]}")


# --- Evaluations ---------------------------------------------------------------------------------
def evaluate(semantics, profile=None, label=""):
    body = {"debate_id": D, "semantics": semantics}
    if profile:
        body["value_profile_id"] = profile
    acc = call("POST", "/evaluations", "paul", body, expect=202)
    if not wait_job(acc["job_id"], "paul", timeout=30):
        print(f"  {label}: still queued — is the worker running?")
        return None
    ev = call("GET", f"/evaluations/{acc['evaluation_id']}", "paul", expect=200)
    status = {s["statement_id"]: s["dialectical_status"] for s in ev["result"]["statements"]}
    show = ", ".join(f"{k}={status.get(S[k], '?')}" for k in ("collective", "markets", "wealth_power", "computing", "market_socialism"))
    print(f"  {label:<34} {show}")
    return ev


if not args.no_eval:
    print("\nevaluations (selected statements):")
    if evaluate("GROUNDED", label="grounded") is not None:
        evaluate("PREFERRED", label="preferred")
        evaluate("GROUNDED", p_equity["id"], label=L("grounded, equity first", "fondée, équité d’abord"))
        evaluate("GROUNDED", p_freedom["id"], label=L("grounded, freedom first", "fondée, liberté d’abord"))

summary = call("GET", f"/debates/{D}/summary", "paul", expect=200)
print("\n" + "".join(s["text"] for s in summary["headline"]))
print(f"\nOpen it: http://localhost:5173/debates/{D}  ·  graph: http://localhost:5173/debates/{D}/graph"
      f"  ·  moderation log (as nadia or omar): http://localhost:5173/moderation?tab=log")
print(L("Figures are scenario inputs, not verified facts; all participants are fictional.",
        "Les chiffres sont des données de scénario, pas des faits vérifiés ; tous les participants sont fictifs."))
