#!/usr/bin/env python3
"""Replays the car-free city centre debate the way real users would: as raw text.

Six participants post fourteen natural-language messages. Each post goes through the
real pipeline — extraction by the worker's configured provider (e.g. a local model on
Ollama), then review of the proposed breakdown by its author — and peers validate the
arguments and objections that result, as they would in the "To review" tab.

Replies quote or restate the claim they answer, as people do ("Martin says that …").
Extraction sees one post at a time, so a reply reaches an earlier claim through the
duplicate match the API proposes for a restated claim; accepting that match reuses the
existing statement, and the objection inside the reply lands on it. The final report
shows, post by post, what was extracted and whether each reply got connected — which is
also a measure of how well the extraction model does the job.

Its content mirrors scripts/seed_complex_debate.py (built directly through the API),
so the two graphs can be compared. Figures are made-up test inputs, not facts.

Stdlib only.  Usage:
    python scripts/seed_natural_debate.py [--base http://localhost:8080] [--lang fr|en]
Needs the API and the worker running, ELENCHI_AUTH_MODE=dev, and for a realistic run
ELENCHI_LLM_PROVIDER=local (see docs/LOCAL_LLM.md). A local model takes ~10 s to a few
minutes per post.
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
ap.add_argument("--lang", choices=["en", "fr"], default="fr")
ap.add_argument("--job-timeout", type=int, default=900, help="seconds to wait for one extraction (default 900)")
ap.add_argument("--leave-last", type=int, default=1, help="posts whose arguments/objections are left awaiting review (default 1)")
args = ap.parse_args()
BASE = args.base.rstrip("/") + "/api/v1"
LANG = args.lang
FR = LANG == "fr"


def L(en, fr):
    return fr if FR else en


def call(method, path, user=None, body=None, expect=None, fail=True):
    headers = {"Content-Type": "application/json", "Accept-Language": LANG}
    if user:
        headers["X-Elenchi-User"] = user
    if method == "POST":
        headers["Idempotency-Key"] = str(uuid.uuid4())  # reused on retry: never applied twice
    data = json.dumps(body).encode() if body is not None else None
    for _ in range(60):
        req = urllib.request.Request(BASE + path, data=data, method=method, headers=headers)
        try:
            with urllib.request.urlopen(req) as r:
                status, payload = r.status, json.loads(r.read() or b"null")
        except urllib.error.HTTPError as e:
            status, payload = e.code, json.loads(e.read() or b"null")
            if status == 429:  # per-user write rate limit: wait and retry
                time.sleep(float(e.headers.get("Retry-After") or 2))
                continue
        except urllib.error.URLError as e:
            sys.exit(f"Cannot reach the API at {BASE}: {e.reason}. Is it running?")
        break
    ok = expect is None or status in (expect if isinstance(expect, tuple) else (expect,))
    if not ok and fail:
        sys.exit(f"{method} {path} as {user} -> {status} (expected {expect}): {payload}")
    return (status, payload) if not fail else payload


# ---- the conversation --------------------------------------------------------------------
# reply: ("support" | "object", index of the earlier post it answers) — checked in the report:
# a supporting reply must end up sharing the claim it backs; an objection must land on it.
POSTS = [
    dict(who="martin", reply=None,
         en="I think the city centre should be closed to private cars. Road traffic is the main source of nitrogen "
            "dioxide in the centre, and lower NO2 levels improve residents' health. Closing the centre to cars "
            "removes most of that traffic.",
         fr="Je pense qu’il faut fermer le centre-ville aux voitures particulières. Le trafic routier est la principale "
            "source de dioxyde d’azote dans le centre, et une baisse du NO2 améliore la santé des habitants. Or fermer "
            "le centre aux voitures supprime l’essentiel de ce trafic."),
    dict(who="leroy", reply=("support", 0),
         en="I can back up the NO2 point: the regional air-quality agency attributes about half of the centre's NO2 "
            "to road traffic, and it is the accredited body for measuring air quality in the region. So yes, road "
            "traffic is the main source of NO2 in the centre.",
         fr="Je confirme pour le NO2 : l’agence régionale de la qualité de l’air attribue environ la moitié du NO2 du "
            "centre au trafic routier, et c’est l’organisme agréé pour mesurer la qualité de l’air dans la région. "
            "Donc oui, le trafic routier est la principale source de NO2 dans le centre."),
    dict(who="dubois", reply=("object", 1),
         en="Leroy relies on the agency, but the agency's model was calibrated on pre-2020 traffic and may be out "
            "of date. That is not enough to conclude that \"the agency attributes about half of the centre's NO2 to "
            "road traffic\" today.",
         fr="Leroy s’appuie sur l’agence, mais le modèle de l’agence a été calibré sur le trafic d’avant 2020 et "
            "pourrait être dépassé. Ça ne suffit pas pour affirmer aujourd’hui que « l’agence attribue environ la "
            "moitié du NO2 du centre au trafic routier »."),
    dict(who="amina", reply=("object", 2),
         en="\"The agency's model was calibrated on pre-2020 traffic\": that stopped being true with the 2024 "
            "report, which re-calibrated the model on current traffic counts.",
         fr="« Le modèle de l’agence a été calibré sur le trafic d’avant 2020 » : ce n’est plus vrai depuis le "
            "rapport 2024, qui a recalibré le modèle sur les comptages de trafic actuels."),
    dict(who="dubois", reply=("object", 0),
         en="Martin writes that \"closing the centre to cars removes most of that traffic\". I don't buy it: closing "
            "the centre only moves the traffic to the ring road, it does not reduce it.",
         fr="Martin écrit que « fermer le centre aux voitures supprime l’essentiel de ce trafic ». Je n’y crois pas : "
            "fermer le centre ne fait que déplacer le trafic vers le périphérique, ça ne le réduit pas."),
    dict(who="amina", reply=("object", 4),
         en="About the shift to the ring road: studies of road closures find that 15 to 25% of the traffic simply "
            "disappears — a review of about 70 cases measured it. So it is wrong to say that closing the centre only "
            "moves the traffic to the ring road.",
         fr="Sur le report vers le périphérique : les études sur les fermetures de voies montrent que 15 à 25 % du "
            "trafic disparaît purement et simplement, une revue d’environ 70 cas l’a mesuré. Il est donc faux de dire "
            "que fermer le centre ne fait que déplacer le trafic vers le périphérique."),
    dict(who="leroy", reply=("support", 0),
         en="On health: long-term NO2 exposure is associated with childhood asthma, and where NO2 fell, hospital "
            "admissions for asthma fell too. This shows that lower NO2 levels improve residents' health.",
         fr="Côté santé : l’exposition prolongée au NO2 est associée à l’asthme de l’enfant, et là où le NO2 a baissé, "
            "les hospitalisations pour asthme ont baissé aussi. Cela montre qu’une baisse du NO2 améliore la santé des "
            "habitants."),
    dict(who="amina", reply=None,
         en="Another argument for the ban: pedestrianised streets see more pedestrians and shoppers, so closing the "
            "centre to cars would be good for local shops.",
         fr="Autre argument pour la fermeture : les rues piétonnes voient passer plus de piétons et de clients, donc "
            "fermer le centre aux voitures serait bon pour le commerce local."),
    dict(who="zoe", reply=("object", 7),
         en="I run a bakery in the centre. A third of our customers drive in from the suburbs, so closing the centre "
            "would cost small shops the customers who come by car. And the extra footfall Amina mentions comes mostly "
            "from tourists, not from residents who used to drive in.",
         fr="Je tiens une boulangerie dans le centre. Un tiers de nos clients viennent en voiture depuis la périphérie, "
            "donc fermer le centre ferait perdre aux petits commerces les clients qui viennent en voiture. Et le "
            "surcroît de passage dont parle Amina vient surtout des touristes, pas des habitants qui venaient en voiture."),
    dict(who="amina", reply=("object", 8),
         en="Zoé says \"a third of our customers drive in from the suburbs\". Yet a survey of the centre's shoppers "
            "found that fewer than one in five arrive by car.",
         fr="Zoé dit qu’« un tiers de nos clients viennent en voiture depuis la périphérie ». Pourtant une enquête "
            "auprès des clients du centre a montré que moins d’un sur cinq vient en voiture."),
    dict(who="zoe", reply=None,
         en="Rather than a ban, I propose a congestion charge: the city centre should stay open to cars, with a "
            "charge. In London, a congestion charge cut central traffic by about 30% in its first years, and our "
            "centre has the same congestion problem London had. A charge also keeps access for deliveries, "
            "tradespeople and disabled drivers.",
         fr="Plutôt qu’une interdiction, je propose un péage urbain : le centre-ville devrait rester ouvert aux "
            "voitures, avec un péage. À Londres, le péage a réduit d’environ 30 % le trafic du centre dans ses "
            "premières années, et notre centre a le même problème de congestion que Londres à l’époque. Un péage "
            "préserve aussi l’accès des livraisons, des artisans et des conducteurs handicapés."),
    dict(who="martin", reply=("object", 10),
         en="The London comparison doesn't hold: \"our centre has the same congestion problem London had\" ignores "
            "that London's charge came with a large expansion of bus services, which our city has not planned.",
         fr="La comparaison avec Londres ne tient pas : dire que « notre centre a le même problème de congestion que "
            "Londres » oublie que le péage de Londres s’est accompagné d’un fort développement des bus, que notre "
            "ville n’a pas prévu."),
    dict(who="dubois", reply=None,
         en="Before deciding, we should agree on terms: to me, the \"city centre\" means only the historic core, not "
            "the whole area inside the inner ring road. The perimeter changes every figure in this debate.",
         fr="Avant de trancher, il faudrait s’entendre : pour moi, le « centre-ville » désigne seulement le cœur "
            "historique, pas toute la zone à l’intérieur du boulevard circulaire. Le périmètre change tous les "
            "chiffres de ce débat."),
    dict(who="paul", reply=None,
         en="To sum up: everyone agrees that traffic pollutes, but not that closing the centre really reduces "
            "traffic. I think we need a counterfactual study of asthma admissions before deciding.",
         fr="Si je résume : tout le monde admet que le trafic pollue, mais pas que la fermeture réduise vraiment le "
            "trafic. Je pense qu’il faudrait une étude contrefactuelle sur les hospitalisations pour asthme avant de "
            "décider."),
]
PEOPLE = ["martin", "leroy", "dubois", "amina", "zoe", "paul"]


def wait_job(job_id, user):
    start, last = time.time(), ""
    while time.time() - start < args.job_timeout:
        j = call("GET", f"/jobs/{job_id}", user, expect=200)
        if j["status"] in ("SUCCEEDED", "DEAD"):
            return j, time.time() - start
        if j["status"] != last:
            last = j["status"]
        time.sleep(1.5)
    return None, time.time() - start


def debate_statements():
    return {s["id"]: s["text"] for s in call("GET", f"/debates/{D}/statements", "paul", expect=200)}


def short(s, n=70):
    return s if len(s) <= n else s[: n - 1] + "…"


# ---- run ----------------------------------------------------------------------------------
debate = call("POST", "/debates", "martin", {
    "title": L("Car-free city centre (natural-language test debate)", "Centre-ville sans voitures (débat de test en langage naturel)"),
    "question": L("Should our city centre be closed to private cars?", "Faut-il fermer notre centre-ville aux voitures particulières ?"),
    "kind": "DELIBERATION", "language": LANG}, expect=201)
D = debate["id"]
print(f"debate {D}  ({LANG})\n")

made_by_post = []  # statement ids each post ended up with (new or reused)
report = []
to_validate = []  # (post index, kind, id, author)
model = None
asthma_inference = None

for k, post in enumerate(POSTS):
    who, text = post["who"], L(post["en"], post["fr"])
    print(f"#{k + 1:<2} {who:<7} {short(text, 90)}")
    acc = call("POST", f"/debates/{D}/contributions", who, {"text": text, "language": LANG, "extraction_consent": True}, expect=202)
    if not acc.get("job_id"):
        sys.exit("No extraction job was created: is extraction enabled (ELENCHI_EXTRACTION_ENABLED)?")
    job, took = wait_job(acc["job_id"], who)
    row = dict(n=k + 1, who=who, took=took, spans=0, reused=0, inferences=0, relations=0, errors=[], link=None, why="")
    report.append(row)
    if job is None:
        row["errors"].append(f"extraction still running after {args.job_timeout}s — is the worker running?")
        made_by_post.append(set())
        print(f"     ✗ {row['errors'][-1]}")
        continue
    if job["status"] == "DEAD":
        row["errors"].append("extraction failed: " + short(job.get("last_error") or "?", 160))
        made_by_post.append(set())
        print(f"     ✗ {row['errors'][-1]}")
        continue
    result = job.get("result") or {}
    if model is None:
        model = result.get("model_id", "?")
        print(f"     extraction model: {model}")
        if str(model).startswith("heuristic"):
            print("     ⚠ the worker uses the offline heuristic, not an LLM: set ELENCHI_LLM_PROVIDER=local and restart it")

    # --- the author reviews the proposed breakdown --------------------------------------------
    existing = debate_statements()
    sugg = call("GET", f"/contributions/{acc['contribution_id']}/suggestions", who, expect=200)
    by_kind = {}
    for s in sugg:
        by_kind.setdefault(s["kind"], []).append(s)

    def review(s, decision="ACCEPT"):
        status, r = call("POST", f"/suggestions/{s['id']}/review", who, {"decision": decision}, fail=False)
        if status != 200:
            row["errors"].append(f"{s['kind']} {s['ref']}: {r.get('code') if isinstance(r, dict) else status}")
            return None
        return r

    mine = set()
    # 1. A restated claim that is already in this debate: reuse it (only matches from this debate).
    best = {}
    for s in by_kind.get("DUPLICATE", []):
        p = s["payload"]
        # The analysis module gives a verdict instead of a score, and beats lexical similarity.
        score = p.get("score", 3 if p.get("verdict") == "same" else 2)
        if p.get("candidate_statement_id") in existing and score > best.get(p["span_ref"], (0, None))[0]:
            best[p["span_ref"]] = (score, s)
    for span_ref, (score, s) in best.items():
        r = review(s)
        if r and r.get("created_id"):
            row["reused"] += 1
            mine.add(r["created_id"])
    # 2. The remaining claims, 3. the reasoning, 4. the objections and custom questions.
    now = {x["id"]: x for x in call("GET", f"/contributions/{acc['contribution_id']}/suggestions", who, expect=200)}
    for s in by_kind.get("SPAN", []):
        current = now.get(s["id"], s)  # spans resolved through a duplicate are already ACCEPTED
        if current["status"] in ("PENDING", "DEFERRED"):
            r = review(s)
            if r and r.get("created_id"):
                row["spans"] += 1
                mine.add(r["created_id"])
        elif current.get("result_id"):
            mine.add(current["result_id"])
    for s in by_kind.get("INFERENCE", []):
        r = review(s)
        if r and r.get("created_id"):
            row["inferences"] += 1
            to_validate.append((k, "inference", r["created_id"], who))
            if k == 6:
                asthma_inference = r["created_id"]
    for s in by_kind.get("RELATION", []):
        r = review(s)
        if r and r.get("created_id"):
            row["relations"] += 1
            if s["payload"].get("kind") in ("REBUT", "UNDERMINE", "UNDERCUT"):
                to_validate.append((k, "conflict", r["created_id"], who))
    for s in by_kind.get("CRITICAL_QUESTION", []):
        review(s)
    made_by_post.append(mine)

    # Did the reply reach the claim it answers?
    if post["reply"]:
        how, to = post["reply"]
        target = made_by_post[to]
        g = call("GET", f"/debates/{D}/graph", "paul", expect=200)
        concl = {e["source"]: e["target"] for e in g["edges"] if e["type"] == "HAS_CONCLUSION"}
        uses = {}  # inference -> premises
        for e in g["edges"]:
            if e["type"] == "HAS_PREMISE":
                uses.setdefault(e["target"], set()).add(e["source"])
        def about(node, claims):  # a statement in claims, or an argument concluding from / to one
            return node in claims or concl.get(node) in claims or bool(uses.get(node, set()) & claims)
        if how == "object":
            # An objection from this post (or from an argument it made) onto the answered claim
            # or onto the reasoning around it.
            row["link"] = any(e["type"] in ("REBUT", "UNDERCUT", "UNDERMINE") and about(e["source"], mine)
                              and about(e["target"], target) for e in g["edges"])
            row["why"] = "claim quoted but no objection proposed" if mine & target else "answered claim not matched"
        else:
            row["link"] = bool(mine & target)
            row["why"] = "supported claim not matched"
    line = f"     {row['spans']} new claim(s), {row['reused']} reused, {row['inferences']} argument(s), {row['relations']} relation(s)"
    if row["link"] is not None:
        how, to = post["reply"]
        label = L("objects to", "objection à") if how == "object" else L("supports", "appuie")
        line += f" · {label} #{to + 1}: " + ("✓" if row["link"] else f"✗ ({row['why']})")
    print(line + f" · {took:.0f}s" + (f" · {len(row['errors'])} review error(s)" if row["errors"] else ""))

    # A typed answer to a critical question, once the health argument exists.
    if k == 6 and asthma_inference:
        qs = call("GET", f"/debates/{D}/critical-questions", "dubois", expect=200)
        q = next((x for x in qs if x.get("inference_id") == asthma_inference and x.get("catalog_id") == "cr_alternatives"), None)
        if q:
            call("POST", f"/critical-questions/{q['id']}/answers", "dubois", {"mode": "ANSWER", "answer": {
                "text": L("Indoor smoking bans came in over the same period and also reduce asthma.",
                          "Les interdictions de fumer en intérieur sont arrivées à la même période et réduisent aussi l’asthme."),
                "kind": "FACT", "language": LANG}}, expect=200)
            call("POST", f"/critical-questions/{q['id']}/assessments", "amina", {"verdict": "DOES_NOT_SETTLE"}, expect=200)
            call("POST", f"/critical-questions/{q['id']}/assessments", "paul", {"verdict": "PARTLY"}, expect=200)
            print("     dubois answered a critical question in text; amina and paul assessed the answer")

# ---- peers validate what was proposed (the "To review" tab) ------------------------------------
last_kept = len(POSTS) - args.leave_last
validated = left = failed = 0
for i, (k, kind, obj_id, author) in enumerate(to_validate):
    if k >= last_kept:
        left += 1
        continue
    reviewer = next(p for p in PEOPLE[i % len(PEOPLE):] + PEOPLE if p != author)
    path = f"/inferences/{obj_id}/review" if kind == "inference" else f"/conflicts/{obj_id}/review"
    status, _ = call("POST", path, reviewer, {"decision": "VALIDATE"}, fail=False)
    if status == 200:
        validated += 1
    else:
        failed += 1
print(f"\npeer review: {validated} validated, {left} left awaiting review" + (f", {failed} failed" if failed else ""))

# ---- report -------------------------------------------------------------------------------------
replies = [r for r in report if r["link"] is not None]
print(f"\nextraction model: {model}")
print(f"posts extracted: {sum(1 for r in report if r['spans'] or r['reused'])}/{len(report)}"
      f" · claims: {sum(r['spans'] for r in report)} new + {sum(r['reused'] for r in report)} reused"
      f" · arguments: {sum(r['inferences'] for r in report)} · relations: {sum(r['relations'] for r in report)}"
      f" · replies that reached their target: {sum(1 for r in replies if r['link'])}/{len(replies)}")
for r in report:
    if r["errors"]:
        print(f"  #{r['n']} {r['who']}: " + "; ".join(r["errors"][:4]))
missed = [r["n"] for r in replies if not r["link"]]
if missed:
    print("  replies not connected: " + ", ".join(f"#{n}" for n in missed) +
          " — they can be linked by hand (right-click in the graph).")

acc = call("POST", "/evaluations", "paul", {"debate_id": D, "semantics": "GROUNDED"}, expect=202)
job, _ = wait_job(acc["job_id"], "paul")
summary = call("GET", f"/debates/{D}/summary", "paul", expect=200)
print("\n" + "".join(s["text"] for s in summary["headline"]))
print(f"\nOpen it: http://localhost:5173/debates/{D}  ·  graph: http://localhost:5173/debates/{D}/graph")
print(L("Figures are made-up test inputs, not facts.", "Les chiffres sont des données de test inventées, pas des faits."))
