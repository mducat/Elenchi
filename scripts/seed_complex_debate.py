#!/usr/bin/env python3
"""Seeds a complex, nested test debate: "Should the city centre be closed to cars?"

Six participants build a debate several levels deep, through the public API only:

  * two rival proposals (ban vs. congestion charge) that rebut each other — a values clash;
  * a factual standoff (two figures contradicting each other) that leaves the ban open:
    undecided under grounded semantics, accepted in only one of the preferred positions;
  * arguments supported by sub-arguments (expert opinion → premise → main claim);
  * objections to objections: an undercut that is itself rebutted (the argument is reinstated),
    an undermine answered by a counter-argument (an attack made by an *argument*);
  * an undercut that cites a critical question instead of a rationale;
  * a definitional dispute, a rejected (malformed) inference, items left awaiting review;
  * sources, answered / disputed / conceded critical questions, a research task;
  * discussion posts, two public value profiles, and evaluations under several settings.

The figures are made-up scenario inputs for testing — NOT verified facts.

Stdlib only.  Usage:
    python scripts/seed_complex_debate.py [--base http://localhost:8080] [--lang en|fr]
Requires ELENCHI_AUTH_MODE=dev (participants are acted through the dev header).
"""
import argparse
import json
import sys
import time
import urllib.error
import urllib.request
import uuid

ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
ap.add_argument("--base", default="http://localhost:8080")
ap.add_argument("--lang", choices=["en", "fr"], default="en")
ap.add_argument("--no-eval", action="store_true", help="skip the evaluations (no worker running)")
args = ap.parse_args()
BASE = args.base.rstrip("/") + "/api/v1"
LANG = args.lang
FR = LANG == "fr"


def L(en, fr):
    return fr if FR else en


def call(method, path, user=None, body=None, expect=None):
    headers = {"Content-Type": "application/json", "Accept-Language": LANG}
    if user:
        headers["X-Elenchi-User"] = user
    if method == "POST":
        headers["Idempotency-Key"] = str(uuid.uuid4())  # reused on retry: never applied twice
    data = json.dumps(body).encode() if body is not None else None
    for attempt in range(40):
        req = urllib.request.Request(BASE + path, data=data, method=method, headers=headers)
        try:
            with urllib.request.urlopen(req) as r:
                status, payload = r.status, json.loads(r.read() or b"null")
        except urllib.error.HTTPError as e:
            status, payload = e.code, json.loads(e.read() or b"null")
            if status == 429:  # per-user write rate limit (ELENCHI_WRITES_PER_MINUTE): wait and retry
                wait = float(e.headers.get("Retry-After") or 2)
                if attempt == 0:
                    print(f"  (rate limited as {user}; waiting — raise ELENCHI_WRITES_PER_MINUTE to go faster)")
                time.sleep(wait)
                continue
        except urllib.error.URLError as e:
            sys.exit(f"Cannot reach the API at {BASE}: {e.reason}. Is it running?")
        break
    if expect and status not in (expect if isinstance(expect, tuple) else (expect,)):
        sys.exit(f"{method} {path} as {user} -> {status} (expected {expect}): {payload}")
    return payload


# ---- tiny DSL ------------------------------------------------------------------------
S, A, C = {}, {}, {}  # statement / argument (inference) / conflict ids by key
TEXT = {}
counts = {"statements": 0, "arguments": 0, "objections": 0}


def stmt(key, who, kind, en, fr, source=None):
    s = call("POST", f"/debates/{D}/statements", who, {"text": L(en, fr), "kind": kind, "language": LANG}, expect=201)
    S[key], TEXT[s["id"]] = s["id"], s["text"]
    counts["statements"] += 1
    if source:
        stype, title, publisher, level = source
        call("POST", f"/statements/{s['id']}/sources", who, {
            "source": {"source_type": stype, "title": title, "publisher": publisher, "hierarchy_level": level},
            "role": "SUPPORTS", "locator": {"text": L("scenario input", "donnée de scénario")}}, expect=(200, 201))
    return s["id"]


def argue(key, who, scheme, premises, conclusion, values=(), review=None):
    """review = (reviewer, 'VALIDATE' | 'REJECT', note) or None to leave it PROPOSED."""
    inf = call("POST", f"/debates/{D}/inferences", who, {
        "scheme": scheme, "premise_ids": [S[p] for p in premises], "conclusion_id": S[conclusion],
        "value_ids": [VALUE[v] for v in values]}, expect=201)
    A[key] = inf["id"]
    counts["arguments"] += 1
    if review:
        reviewer, decision, note = review
        body = {"decision": decision}
        if note:
            body["reason"] = note
        call("POST", f"/inferences/{inf['id']}/review", reviewer, body, expect=200)
    return inf["id"]


def object_(key, who, kind, source, target, rationale=None, cq=None, review=None):
    """source/target: a statement key, or ('arg', key) for an argument."""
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
    if review:
        reviewer, decision = review
        call("POST", f"/conflicts/{c['id']}/review", reviewer, {"decision": decision}, expect=200)
    return c["id"]


def question(arg_key, catalog_id):
    qs = call("GET", f"/debates/{D}/critical-questions", "paul", expect=200)
    return next(q["id"] for q in qs if q.get("inference_id") == A[arg_key] and q.get("catalog_id") == catalog_id)


def wait_job(job_id, user, timeout=60):
    end = time.time() + timeout
    while time.time() < end:
        j = call("GET", f"/jobs/{job_id}", user, expect=200)
        if j["status"] in ("SUCCEEDED", "DEAD"):
            return j
        time.sleep(0.5)
    return None


# ---- the debate ----------------------------------------------------------------------
values = call("GET", "/values", "paul", expect=200)
VALUE = {v["name"]: v["id"] for v in values}
for needed in ("climate", "equity", "freedom", "cost"):
    if needed not in VALUE:
        sys.exit(f"value '{needed}' missing: run the migrations (0004 seeds the values)")

debate = call("POST", "/debates", "martin", {
    "title": L("Car-free city centre (complex test debate)", "Centre-ville sans voitures (débat de test complexe)"),
    "question": L("Should our city centre be closed to private cars?",
                  "Faut-il fermer notre centre-ville aux voitures particulières ?"),
    "kind": "DELIBERATION", "language": LANG}, expect=201)
D = debate["id"]
print(f"debate {D}  ({LANG})")

# Two rival proposals.
stmt("ban", "martin", "NORM", "The city centre should be closed to private cars.",
     "Le centre-ville devrait être fermé aux voitures particulières.")
stmt("charge", "zoe", "NORM", "The city centre should stay open to cars, with a congestion charge instead.",
     "Le centre-ville devrait rester ouvert aux voitures, avec un péage urbain à la place.")
for key, who in (("ban", "martin"), ("charge", "zoe")):  # the possible answers to the question
    call("POST", f"/debates/{D}/answers", who, {"statement_id": S[key]}, expect=201)

# --- Level 1: the health argument for the ban ------------------------------------------
stmt("no2", "martin", "FACT", "Road traffic is the main source of nitrogen dioxide (NO2) in the city centre.",
     "Le trafic routier est la principale source de dioxyde d’azote (NO2) dans le centre-ville.")
stmt("health", "martin", "FACT", "Lower NO2 levels improve residents' health.",
     "Une baisse du NO2 améliore la santé des habitants.")
stmt("cut", "martin", "FACT", "Closing the centre to cars removes most of that traffic.",
     "Fermer le centre aux voitures supprime l’essentiel de ce trafic.")
argue("A_health", "martin", "practical_reasoning", ["no2", "health", "cut"], "ban", values=("climate", "equity"),
      review=("dubois", "VALIDATE", L("well-formed, even if I doubt the third premise", "bien formé, même si je doute de la troisième prémisse")))

# --- Level 2: the NO2 premise rests on expert opinion ------------------------------------
stmt("agency_says", "leroy", "FACT",
     "The regional air-quality agency attributes about half of the centre's NO2 to road traffic.",
     "L’agence régionale de la qualité de l’air attribue environ la moitié du NO2 du centre au trafic routier.",
     source=("INSTITUTIONAL_DOCUMENT", L("Annual air-quality report", "Bilan annuel de la qualité de l’air"),
             L("Regional air-quality agency", "Agence régionale de la qualité de l’air"), 2))
stmt("agency_is", "leroy", "FACT", "The agency is the accredited monitor of air quality for the region.",
     "L’agence est l’organisme agréé de surveillance de la qualité de l’air de la région.")
argue("A_no2", "leroy", "expert_opinion", ["agency_says", "agency_is"], "no2", review=("amina", "VALIDATE", None))

# Level 3: Dubois undercuts the expert argument, citing a critical question...
stmt("stale_model", "dubois", "FACT", "The agency's model was calibrated on pre-2020 traffic and may be out of date.",
     "Le modèle de l’agence a été calibré sur le trafic d’avant 2020 et pourrait être dépassé.")
object_("U_model", "dubois", "UNDERCUT", "stale_model", ("arg", "A_no2"),
        rationale=("An outdated model does not support a claim about today's sources.",
                   "Un modèle dépassé ne permet pas de conclure sur les sources actuelles."),
        cq=question("A_no2", "ex_evidence"), review=("paul", "VALIDATE"))
# ...Level 4: and Amina rebuts the undercutter, which reinstates the expert argument.
stmt("recalibrated", "amina", "FACT", "The 2024 report re-calibrated the model on current traffic counts.",
     "Le rapport 2024 a recalibré le modèle sur les comptages de trafic actuels.",
     source=("INSTITUTIONAL_DOCUMENT", L("Air-quality report 2024, methods annex", "Rapport 2024, annexe méthodologique"),
             L("Regional air-quality agency", "Agence régionale de la qualité de l’air"), 2))
object_("R_recal", "amina", "REBUT", "recalibrated", "stale_model",
        rationale=("The calibration problem was fixed in the latest report.",
                   "Le problème de calibration a été corrigé dans le dernier rapport."),
        review=("leroy", "VALIDATE"))

# --- Level 2: the health premise rests on a causal argument -------------------------------
stmt("asthma_link", "leroy", "FACT", "Long-term NO2 exposure is associated with childhood asthma.",
     "L’exposition prolongée au NO2 est associée à l’asthme de l’enfant.",
     source=("SCIENTIFIC_PUBLICATION", L("Systematic review of NO2 and paediatric asthma", "Revue systématique NO2 et asthme pédiatrique"),
             L("Medical journal", "Revue médicale"), 1))
stmt("asthma_fell", "leroy", "FACT", "Where NO2 fell, hospital admissions for asthma fell too.",
     "Là où le NO2 a baissé, les hospitalisations pour asthme ont baissé aussi.")
argue("A_asthma", "leroy", "causal_reasoning", ["asthma_link", "asthma_fell"], "health", values=("equity",),
      review=("amina", "VALIDATE", None))
# A critical question answered with a statement, then judged — people disagree.
stmt("smoking_ban", "dubois", "FACT", "Indoor smoking bans came in over the same period and also reduce asthma.",
     "Les interdictions de fumer en intérieur sont arrivées à la même période et réduisent aussi l’asthme.")
q_alt = question("A_asthma", "cr_alternatives")
call("POST", f"/critical-questions/{q_alt}/answers", "dubois", {"mode": "ANSWER", "answer_statement_id": S["smoking_ban"]}, expect=200)
call("POST", f"/critical-questions/{q_alt}/assessments", "amina", {"verdict": "DOES_NOT_SETTLE",
     "note": L("Smoking bans do not explain the local pattern.", "Les interdictions de fumer n’expliquent pas la répartition locale.")}, expect=200)
call("POST", f"/critical-questions/{q_alt}/assessments", "paul", {"verdict": "SETTLES"}, expect=200)
# Another question becomes a research task.
call("POST", "/tasks", "leroy", {"debate_id": D,
     "title": L("Find a counterfactual estimate for asthma admissions", "Trouver une estimation contrefactuelle des hospitalisations"),
     "closure_criteria": L("A difference-in-differences or synthetic-control study is attached as a source",
                           "Une étude en différences de différences ou par contrôle synthétique est jointe comme source"),
     "critical_question_id": question("A_asthma", "cr_counterfactual")}, expect=201)

# --- Level 2: the "cut" premise is undermined, and defended by a counter-argument -----------
stmt("shift", "dubois", "FACT", "Closing the centre only moves the traffic to the ring road; it does not reduce it.",
     "Fermer le centre ne fait que déplacer le trafic vers le périphérique ; cela ne le réduit pas.")
object_("U_shift", "dubois", "UNDERMINE", "shift", "cut",
        rationale=("If traffic moves rather than vanishes, the premise is false.",
                   "Si le trafic se déplace au lieu de disparaître, la prémisse est fausse."),
        review=("zoe", "VALIDATE"))
stmt("evaporation", "amina", "FACT", "Studies of road closures find that 15–25% of the traffic disappears altogether.",
     "Les études sur les fermetures de voies montrent que 15 à 25 % du trafic disparaît purement et simplement.")
stmt("review70", "amina", "FACT", "A review of about 70 road-capacity reductions measured the traffic that vanished.",
     "Une revue d’environ 70 réductions de capacité routière a mesuré le trafic qui a disparu.",
     source=("SCIENTIFIC_PUBLICATION", L("Review of traffic evaporation after road-capacity reductions",
                                         "Revue sur l’évaporation du trafic après réduction de capacité"),
             L("Transport research journal", "Revue de recherche en transports"), 1))
stmt("researchers", "amina", "FACT", "Its authors are transport researchers with no stake in the debate.",
     "Ses auteurs sont des chercheurs en transports sans intérêt dans le débat.")
argue("A_evap", "amina", "expert_opinion", ["review70", "researchers"], "evaporation", review=("paul", "VALIDATE", None))
# The counter-objection is made by the *argument*, not just a statement.
object_("R_evap", "amina", "REBUT", ("arg", "A_evap"), "shift",
        rationale=("Measured evaporation contradicts 'it only moves'.", "L’évaporation mesurée contredit « il ne fait que se déplacer »."),
        review=("leroy", "VALIDATE"))

# --- Level 1: the local-commerce argument for the ban, and the shopkeepers' reply ----------
stmt("footfall", "amina", "FACT", "Pedestrianised streets see more pedestrians and shoppers.",
     "Les rues piétonnes voient passer plus de piétons et de clients.")
argue("A_shops", "amina", "consequences", ["footfall"], "ban", values=("cost",), review=("martin", "VALIDATE", None))
stmt("tourists", "zoe", "FACT", "The extra footfall comes mostly from tourists, not from residents who used to drive in.",
     "Le surcroît de passage vient surtout des touristes, pas des habitants qui venaient en voiture.")
object_("U_tourists", "zoe", "UNDERCUT", "tourists", ("arg", "A_shops"),
        rationale=("More walkers does not mean the same customers keep coming.",
                   "Plus de passants ne veut pas dire que les mêmes clients continuent de venir."))  # left for review
stmt("drive_in", "zoe", "FACT", "A third of our customers drive in from the suburbs.",
     "Un tiers de nos clients viennent en voiture depuis la périphérie.")  # deliberately unsourced
stmt("trade_loss", "zoe", "FACT", "Closing the centre would cost small shops the customers who come by car.",
     "Fermer le centre ferait perdre aux petits commerces les clients qui viennent en voiture.")
argue("A_trade", "zoe", "consequences", ["drive_in"], "trade_loss", values=("cost",), review=("dubois", "VALIDATE", None))
# Level 3: a factual standoff — two figures that contradict each other. Neither side wins
# outright, so the ban becomes undecided (grounded) / accepted in one position only (preferred).
stmt("survey", "amina", "FACT", "A survey of the centre's shoppers found that fewer than one in five arrive by car.",
     "Une enquête auprès des clients du centre a montré que moins d’un sur cinq vient en voiture.",
     source=("INSTITUTIONAL_DOCUMENT", L("Shopper mobility survey", "Enquête sur la mobilité des clients"),
             L("City planning department", "Service d’urbanisme de la ville"), 3))
object_("X_survey", "amina", "REBUT", "survey", "drive_in",
        rationale=("The measured share of car-borne customers is far below a third.",
                   "La part mesurée de clients venus en voiture est bien inférieure au tiers."),
        review=("martin", "VALIDATE"))
object_("X_drive", "zoe", "REBUT", "drive_in", "survey",
        rationale=("Our till receipts and parking validations show otherwise for small shops.",
                   "Nos tickets de caisse et nos validations de parking disent le contraire pour les petits commerces."),
        review=("dubois", "VALIDATE"))
object_("R_trade", "zoe", "REBUT", "trade_loss", "ban",
        rationale=("A measure that empties local shops should not be adopted as it stands.",
                   "Une mesure qui vide les commerces de proximité ne devrait pas être adoptée en l’état."),
        review=("paul", "VALIDATE"))

# --- The rival proposal: an argument by analogy, undercut through a critical question --------
stmt("london", "zoe", "FACT", "A congestion charge cut central London traffic by about 30% in its first years.",
     "Un péage urbain a réduit d’environ 30 % le trafic du centre de Londres dans ses premières années.",
     source=("MEDIA", L("Ten years of the congestion charge", "Dix ans de péage urbain"), L("Newspaper", "Quotidien"), 4))
stmt("same_problem", "zoe", "FACT", "Our city centre has the same congestion problem London had.",
     "Notre centre-ville a le même problème de congestion que Londres à l’époque.")
stmt("access", "zoe", "FACT", "A charge keeps access for those who need it: deliveries, tradespeople, disabled drivers.",
     "Un péage préserve l’accès de ceux qui en ont besoin : livraisons, artisans, conducteurs handicapés.")
argue("B_london", "zoe", "analogy", ["london", "same_problem"], "charge", values=("freedom", "cost"),
      review=("dubois", "VALIDATE", None))
argue("B_access", "zoe", "practical_reasoning", ["access"], "charge", values=("freedom", "equity"))  # awaiting review
stmt("buses", "martin", "FACT", "London's charge came with a large expansion of bus services, which our city has not planned.",
     "Le péage de Londres s’est accompagné d’un fort développement des bus, que notre ville n’a pas prévu.")
object_("U_buses", "martin", "UNDERCUT", "buses", ("arg", "B_london"),
        cq=question("B_london", "an_differences"), review=("amina", "VALIDATE"))  # no rationale: the question is the reason
call("POST", f"/critical-questions/{question('B_london', 'an_holds')}/answers", "zoe", {"mode": "CONCEDE"}, expect=200)

# The two proposals exclude each other: a values clash.
object_("X_ban_charge", "martin", "REBUT", "ban", "charge",
        rationale=("A charge keeps the traffic that harms health; both cannot be the policy.",
                   "Un péage garde le trafic qui nuit à la santé ; les deux ne peuvent pas être la politique retenue."),
        review=("leroy", "VALIDATE"))
object_("X_charge_ban", "zoe", "REBUT", "charge", "ban",
        rationale=("A charge reaches the goal without shutting people out.",
                   "Un péage atteint l’objectif sans exclure personne."),
        review=("dubois", "VALIDATE"))

# --- A definitional dispute and a rejected (malformed) argument ------------------------------
stmt("def_ring", "amina", "DEF", "'City centre' means the whole area inside the inner ring road.",
     "Le « centre-ville » désigne toute la zone à l’intérieur du boulevard circulaire.")
stmt("def_core", "dubois", "DEF", "'City centre' means only the historic core.",
     "Le « centre-ville » désigne seulement le cœur historique.")
object_("D_def", "dubois", "REBUT", "def_core", "def_ring",
        rationale=("The scope changes every figure in this debate.", "Le périmètre change tous les chiffres de ce débat."),
        review=("paul", "VALIDATE"))
stmt("shops_closing", "dubois", "FACT", "Several shops have closed on the high street this year.",
     "Plusieurs commerces ont fermé dans la rue principale cette année.")
argue("A_bad", "dubois", "sign", ["shops_closing"], "ban",
      review=("leroy", "REJECT", L("The premise does not bear on the conclusion.", "La prémisse ne porte pas sur la conclusion.")))

# --- Discussion posts --------------------------------------------------------------------
for who, en, fr, consent in [
    ("martin", "Our streets were built for people before cars. Closing the centre would give them back, and the air would be cleaner for everyone.",
     "Nos rues ont été faites pour les gens avant les voitures. Fermer le centre nous les rendrait, et l’air serait plus sain pour tout le monde.", False),
    ("zoe", "I run a bakery in the centre. A third of my customers drive in. A charge, yes; a ban, no.",
     "Je tiens une boulangerie dans le centre. Un tiers de mes clients viennent en voiture. Un péage, oui ; une interdiction, non.", False),
    ("dubois", "Before choosing, can we agree on what 'the centre' is? The numbers change completely depending on the perimeter.",
     "Avant de choisir, peut-on s’entendre sur ce qu’est « le centre » ? Les chiffres changent du tout au tout selon le périmètre.", False),
    ("paul", "Pollution in the centre comes mostly from traffic, so closing the centre would improve health.",
     "La pollution du centre vient surtout du trafic, donc fermer le centre améliorerait la santé.", True),
]:
    call("POST", f"/debates/{D}/contributions", who, {"text": L(en, fr), "language": LANG, "extraction_consent": consent}, expect=202)

# --- Value profiles (parameters of a simulation, not labels on people) -------------------------
p_health = call("POST", "/value-profiles", "leroy", {"name": L("Health and climate first", "Santé et climat d’abord"),
                "priorities": [VALUE[v] for v in ("climate", "equity", "cost", "freedom")], "is_public": True}, expect=201)
p_freedom = call("POST", "/value-profiles", "zoe", {"name": L("Freedom and cost first", "Liberté et coût d’abord"),
                 "priorities": [VALUE[v] for v in ("freedom", "cost", "equity", "climate")], "is_public": True}, expect=201)

print(f"created {counts['statements']} statements, {counts['arguments']} arguments, {counts['objections']} objections")


# --- Evaluations ---------------------------------------------------------------------------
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
    show = ", ".join(f"{k}={status.get(S[k], '?')}" for k in ("ban", "charge", "cut", "shift", "drive_in", "survey"))
    print(f"  {label:<34} {show}")
    return ev


if not args.no_eval:
    print("\nevaluations (selected statements):")
    if evaluate("GROUNDED", label="grounded") is not None:
        evaluate("PREFERRED", label="preferred")
        evaluate("GROUNDED", p_health["id"], label=L("grounded, health & climate first", "fondée, santé et climat d’abord"))
        evaluate("GROUNDED", p_freedom["id"], label=L("grounded, freedom & cost first", "fondée, liberté et coût d’abord"))

summary = call("GET", f"/debates/{D}/summary", "paul", expect=200)
print("\n" + "".join(s["text"] for s in summary["headline"]))
for sec in summary["sections"]:
    print(f"  {sec['title']}: {len(sec['items']) + sec['more']}")
print(f"\nOpen it: http://localhost:5173/debates/{D}  ·  graph: http://localhost:5173/debates/{D}/graph")
print(L("Figures are made-up test inputs, not facts.", "Les chiffres sont des données de test inventées, pas des faits."))
