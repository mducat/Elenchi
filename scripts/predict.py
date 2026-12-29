"""What the agents of a debate predict, within the turns that they have anyway: `agents.py` adds to what it asks of them.

The moderator names one figure that a page will give later and on which the sides expect different things, if there is one. Each side
then says in its next turn what it expects of it. No call to the model is added, and nothing is looked up: the page is one that was found
during the debate, or a person gives it afterwards. A person reads all of it before it is sealed. Standard library only.
"""
import datetime
import math

from agents import say
from agents import whole as cut
from calculate import figure, known, shown

FURTHEST = 10  # years from now, for a date

NAME = """
In "prediction", you can name one figure that will tell later which side saw right. Give one only if all of this is true, and null otherwise,
which is the most common answer:
- The sides expect different things of it, from what they wrote. Being apart on what is right, or on what matters most, is not enough: two sides
  that would give the same figure are not opposed on it.
- An institution publishes it already, at regular intervals, whatever is decided about the question. It is no opinion and no goal.
- It will be known within {furthest} years, and today is {today}.
Write for a reader who did not follow the debate: short sentences, one idea in each, everyday words, in the language of the debate.
"measure" says what is counted, where and over which period. "due" is the day when it will be published for that period, not the end of the
period. "start" is where the figure stands, only if one of the facts found on a page gives it. "fact" is the id of the fact whose page will publish
the new figure too, or null: a press article does not. "margin" is the gap that is too small to tell anything. "void_if" says what would make the comparison
pointless, such as another way of counting.
"""
NAME_FIELD = '''"prediction": {"measure": "<what is counted>", "unit": "<unit>", "start": "<figure and its year>" or null, "due": "YYYY-MM-DD", "fact": "<id, like s1>" or null, "margin": 0, "void_if": "<sentence>"} or null, '''
EXPECT = """
One figure will show later who saw right: “{measure}”{unit}, read on {due}.{start} Say in "forecast" what your side expects of it: "low" if it will be
at least that, "high" if it will be at most that, or both. Numbers only, in that unit, and in full. Give the figure that you truly expect, with what is
decided today, not what you wish for, nor what would be true if your answer were adopted. Another side may expect the same: do not look for
a gap that is not there. "why" says in one or two short, simple sentences which reason of yours leads to this figure. null if nothing that you defend says anything about it.
"""
EXPECT_FIELD = '"forecast": {"low": <number> or null, "high": <number> or null, "why": "<sentences>"} or null, '
REFUSED = ("text_required", "threshold_required", "wrong_date", "not_a_page", "invalid_request")  # the turn goes without


def asked(exchange, text):
    """What is asked of an agent in its turn, with what it can predict."""
    if exchange.get("may_predict"):
        note, field = NAME.format(furthest=FURTHEST, today=datetime.date.today().isoformat()), NAME_FIELD
    elif p := exchange.get("prediction"):
        note, field = EXPECT.format(measure=p["measure"], unit=f" ({p['unit']})" if p["unit"] else "", due=p["due"], start=f" Today: {p['start']}." if p.get("start") else ""), EXPECT_FIELD
    else:
        return text
    start = text.rfind("\nAnswer with this JSON only")
    if start < 0:
        return text
    first = text.index("{", start) + 1
    return text[:start] + note + text[start:first] + field + text[first:]


def number(value):
    value = figure(value)
    return value if value is not None and math.isfinite(value) else None


def named(p, exchange):
    """The figure that the moderator names, as Elenchi takes it, or nothing."""
    try:
        due = datetime.date.fromisoformat(str(p.get("due")))
    except ValueError:
        return None
    today = datetime.date.today()
    measure, void_if = cut(p.get("measure"), 450), cut(p.get("void_if"), 450)
    if not today < due <= today + datetime.timedelta(days=366 * FURTHEST) or min(len(measure), len(void_if)) < 3:
        return None
    out = {"past": False, "measure": measure, "unit": cut(p.get("unit"), 35), "margin": max(0.0, number(p.get("margin")) or 0.0), "due": due.isoformat(), "void_if": void_if}
    if start := cut(p.get("start"), 250):
        out["start"] = start
    if fact := known(exchange).get(str(p.get("fact")).strip().lower()):
        out["url"] = fact["url"]
    return out


def said(exchange, out):
    """What an agent predicts at the end of its turn, for Elenchi: {} if nothing."""
    if exchange.get("may_predict") and isinstance(out.get("prediction"), dict) and (out.get("done") is not True or exchange.get("digging")):  # the sides have no turn left for it then
        if p := named(out["prediction"], exchange):
            say(f"   prédiction : {p['measure']}, le {p['due']}" + ("" if "url" in p else " (page à trouver)"))
            return {"prediction": p}
        say("   (prédiction écartée : sa date ou ses mots ne vont pas)")
    if exchange.get("prediction") and isinstance(out.get("forecast"), dict):
        f = out["forecast"]
        low, high, why = number(f.get("low")), number(f.get("high")), cut(f.get("why"), 900)
        if (low is None and high is None) or (low is not None and high is not None and low > high) or len(why) < 3:
            return {}
        unit = exchange["prediction"]["unit"]
        span = [f"{word} {shown(v)}" for word, v in (("au moins", low), ("au plus", high)) if v is not None]
        say(f"   s’attend à {', '.join(span)} {unit} : {why}")
        return {"forecast": {k: v for k, v in (("low", low), ("high", high), ("why", why)) if v is not None}}
    return {}
