#!/usr/bin/env python3
"""End-to-end demo of the architecture's running example (§1.2, §1.5, §7.7).

Martin posts the Swedish carbon-tax argument, reviews the machine proposals,
Dubois validates the inference and undercuts it, Leroy validates the undercut,
and a grounded evaluation is computed — before and after the undercut.

Stdlib only. Usage:  python3 scripts/demo_swedish.py [http://localhost:8080]
The figures are scenario inputs from the architecture document, NOT verified facts.
"""
import json
import sys
import time
import urllib.error
import urllib.request
import uuid

BASE = (sys.argv[1] if len(sys.argv) > 1 else "http://localhost:8080").rstrip("/") + "/api/v1"


def call(method, path, user=None, body=None, idem=True, expect=None):
    headers = {"Content-Type": "application/json"}
    if user:
        headers["X-Elenchi-User"] = user
    if idem and method == "POST":
        headers["Idempotency-Key"] = str(uuid.uuid4())
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(BASE + path, data=data, method=method, headers=headers)
    try:
        with urllib.request.urlopen(req) as r:
            status, payload = r.status, json.loads(r.read() or b"null")
    except urllib.error.HTTPError as e:
        status, payload = e.code, json.loads(e.read() or b"null")
    if expect and status != expect:
        raise SystemExit(f"{method} {path} -> {status} (expected {expect}): {payload}")
    return status, payload


def wait_job(job_id, user):
    for _ in range(60):
        _, j = call("GET", f"/jobs/{job_id}", user)
        if j["status"] in ("SUCCEEDED", "DEAD"):
            return j
        time.sleep(0.5)
    raise SystemExit("job did not finish")


def evaluate(debate_id, user, label):
    _, acc = call("POST", "/evaluations", user, {"debate_id": debate_id, "semantics": "GROUNDED"}, expect=202)
    wait_job(acc["job_id"], user)
    _, ev = call("GET", f"/evaluations/{acc['evaluation_id']}", user, expect=200)
    res = ev["result"]
    print(f"\n== Evaluation ({label}) — semantics={ev['semantics']} status={ev['status']} engine={ev['engine_version']}")
    for st in res["statements"]:
        print(f"   {st['dialectical_status']:<14} [{st['kind']}] editorial={st['editorial_status']:<10} {texts.get(st['statement_id'], st['statement_id'])}")
    print("   dimensions:", json.dumps(res["dimensions"]))
    for d in res["disagreements"]:
        print(f"   disagreement {d['type']}: {d['rationale']}")
    for p in res["pivots"]:
        print(f"   pivot: {p['change']} -> affects {len(p['affected_statements'])} statement(s)")
    return res


texts = {}

MARTIN = ("Sweden has taxed carbon since 1991, the rate is now around €120/t, its GDP has grown 90% "
          "and emissions have fallen by a third; this shows that a tax works.")

_, debate = call("POST", "/debates", "martin", {
    "title": "Carbon tax: the Swedish experience",
    "question": "Is a carbon tax a desirable and effective policy?",
    "kind": "DELIBERATION", "language": "en"}, expect=201)
D = debate["id"]
print("debate", D)

# 1-2. Martin posts; the surface text is kept and extraction is proposed (opt-in).
_, acc = call("POST", f"/debates/{D}/contributions", "martin",
              {"text": MARTIN, "language": "en", "extraction_consent": True}, expect=202)
job = wait_job(acc["job_id"], "martin")
print("extraction job:", job["status"], json.dumps(job.get("result", {}).get("extractor")))

# 3. Martin checks what was read in his post and publishes it, claims and argument together.
_, sugg = call("GET", f"/contributions/{acc['contribution_id']}/suggestions", "martin", expect=200)
spans = [s for s in sugg if s["kind"] == "SPAN"]
infs = [s for s in sugg if s["kind"] == "INFERENCE"]
print(f"{len(spans)} span proposals, {len(infs)} inference proposals "
      f"(by {spans[0]['provenance']['extractor']})")
read = infs[0]["payload"]
_, done = call("POST", f"/contributions/{acc['contribution_id']}/breakdown", "martin", {
    "claims": [{"ref": s["ref"]} for s in spans],
    "links": [{"side": "FOR", "from": read["premise_refs"], "to": read["conclusion_ref"]}]}, expect=200)
for s in spans:
    texts[done["claims"][s["ref"]]] = s["payload"]["canonical_text"]
INF = done["inferences"][0]

# Idempotency: replaying a review with the same key returns the stored response.
key = str(uuid.uuid4())
for attempt in range(2):
    req = urllib.request.Request(BASE + f"/debates/{D}/statements", method="POST",
                                 data=json.dumps({"text": "Swedish emissions are territorial emissions", "kind": "DEF", "language": "en"}).encode(),
                                 headers={"Content-Type": "application/json", "X-Elenchi-User": "martin", "Idempotency-Key": key})
    with urllib.request.urlopen(req) as resp:
        body = json.loads(resp.read())
        print(f"idempotent create attempt {attempt + 1}: {resp.status} id={body['id'][:8]} replayed={resp.headers.get('Idempotent-Replayed')}")
        texts[body["id"]] = body["text"]

# A self-review is refused: validation needs another participant.
status, err = call("POST", f"/inferences/{INF}/review", "martin", {"decision": "VALIDATE"})
print("self-validation:", status, err["code"])

# 4-5. Dubois validates that the inference is well-formed (not that it is true).
call("POST", f"/inferences/{INF}/review", "dubois", {"decision": "VALIDATE", "reason": "well-formed causal claim"}, expect=200)
_, cqs = call("GET", f"/debates/{D}/critical-questions", "dubois", expect=200)
print(f"{len(cqs)} open critical questions, e.g.: {cqs[0]['prompt']}")

before = evaluate(D, "dubois", "before the undercut")

# 6. Dubois undercuts the causal inference without denying S1-S4.
_, conf_st = call("POST", f"/debates/{D}/statements", "dubois", {
    "text": "Hydropower, nuclear power, structural change and other policies were not ruled out as causes of the emissions fall",
    "kind": "FACT", "language": "en"}, expect=201)
texts[conf_st["id"]] = conf_st["text"]
cq_alt = next(q for q in cqs if q.get("catalog_id") == "cr_alternatives")
status, err = call("POST", "/conflicts", "dubois", {"debate_id": D, "kind": "UNDERCUT", "source_statement_id": conf_st["id"],
                                                     "target_inference_id": INF, "rationale": "no"})
print("objection without rationale:", status, err["code"])
_, conflict = call("POST", "/conflicts", "dubois", {
    "debate_id": D, "kind": "UNDERCUT", "source_statement_id": conf_st["id"], "target_inference_id": INF,
    "rationale": "Correlation over time does not identify the tax's causal share.", "critical_question_id": cq_alt["id"]}, expect=201)
mid = evaluate(D, "dubois", "undercut PROPOSED (not yet validated: ignored by the computation)")

# 7. Leroy validates the undercut; a research task is opened on the counterfactual question.
call("POST", f"/conflicts/{conflict['id']}/review", "leroy", {"decision": "VALIDATE"}, expect=200)
cq_cf = next(q for q in cqs if q.get("catalog_id") == "cr_counterfactual")
call("POST", "/tasks", "leroy", {"debate_id": D, "title": "Find a counterfactual estimate for Swedish emissions",
                                 "closure_criteria": "A peer-reviewed synthetic-control or comparable estimate is attached as a source",
                                 "critical_question_id": cq_cf["id"]}, expect=201)
after = evaluate(D, "leroy", "after Leroy validates the undercut")

_, g = call("GET", f"/debates/{D}/graph", None, expect=200)
print(f"\ngraph: {len(g['nodes'])} nodes, {len(g['edges'])} edges")
print("Done. Statuses are model outputs for a snapshot — not verdicts on truth.")
