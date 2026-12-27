#!/usr/bin/env python3
"""Uses the launcher that is open on this machine, as its buttons do.

    python scripts/launcher_ctl.py status
    python scripts/launcher_ctl.py start|stop|restart db keycloak api worker web connector
    python scripts/launcher_ctl.py rebuild api worker connector
    python scripts/launcher_ctl.py restart launcher

Made for Claude: the window says that it asked. The launcher refuses while agents debate. The last command
replaces the launcher by one with the code as it is now, which starts again what was running and leaves the
database alone. Exit code 0 once it is done. See docs/LAUNCHER.md.
"""
import argparse
import json
import socket
import sys
import time
from pathlib import Path

CALL = Path(__file__).resolve().parent.parent / "logs/launcher.json"
PARTS = ["db", "keycloak", "api", "worker", "web", "connector"]
OLD = "Le lanceur ouvert est plus ancien que cette commande : ferme sa fenêtre et rouvre Elenchi.cmd."


class NotOpen(Exception):
    pass


def ask(action, parts=()):
    """The answer of the launcher. Rebuilding is asked as it always was, so that an older launcher understands."""
    try:
        call = json.loads(CALL.read_text("utf-8"))
        if action == "rebuild":
            known = set(parts) <= set(call.get("parts", ["api", "worker"]))
        else:
            known = action in call.get("actions", [])
        if not known:
            sys.exit(OLD)
        conn = socket.create_connection(("127.0.0.1", call["port"]), 5)
    except (OSError, ValueError, KeyError):
        raise NotOpen("Le lanceur n'est pas ouvert, ou sa version est trop ancienne : ouvre Elenchi.cmd.") from None
    with conn:
        conn.settimeout(900)
        body = {"rebuild": parts} if action == "rebuild" else {"do": action, "parts": parts}
        try:
            conn.sendall(json.dumps({"key": call["key"], **body}).encode() + b"\n")
            return json.loads(conn.makefile("rb").readline())
        except (OSError, ValueError):
            raise NotOpen("Le lanceur n'a pas répondu : regarde sa fenêtre.") from None


def show(status):
    for p in status["parts"]:
        print(f"{p['key']:<10} {p['state']:<9} " + " · ".join(x for x in (p["label"], p["detail"], p["asked"], p["hint"]) if x))
    if status["outdated"]:
        print("Le code du lanceur a changé depuis son ouverture : restart launcher")


def settled(resumed):
    """Waits for the new launcher to have started again what was running."""
    deadline, status = time.time() + 300, None
    while time.time() < deadline:
        try:
            status = ask("status")
            if not any(p["state"] == "busy" for p in status["parts"]):
                break
        except NotOpen:
            status = None
        time.sleep(1)
    if not status:
        sys.exit("Le nouveau lanceur ne répond pas : regarde sa fenêtre.")
    show(status)
    states = {p["key"]: p["state"] for p in status["parts"]}
    return all(states.get(k) == "running" for k in resumed)


def run(action, parts=()):
    try:
        answer = ask(action, parts)
    except NotOpen as e:
        sys.exit(str(e))
    if answer["log"]:
        print("\n".join(answer["log"]), flush=True)
    ok = answer["ok"]
    if ok and action == "status":
        show(answer)
    if ok and "resumed" in answer:
        ok = settled(answer["resumed"])
    sys.exit(0 if ok else 1)


def utf8():
    for stream in (sys.stdout, sys.stderr):  # the console of Windows has another encoding
        stream.reconfigure(encoding="utf-8", errors="replace")


def main():
    utf8()
    ap = argparse.ArgumentParser(description="Pilote le lanceur ouvert sur ce PC : état, démarrage, arrêt et relance de ses lignes, ou de lui-même.")
    ap.add_argument("action", choices=["status", "start", "stop", "restart", "rebuild"])
    ap.add_argument("parts", nargs="*", metavar="partie", help=", ".join(PARTS) + ", ou launcher seul avec restart")
    args = ap.parse_args()
    allowed = {"status": [], "rebuild": ["api", "worker", "connector"]}.get(args.action, PARTS)
    if (args.action, args.parts) != ("restart", ["launcher"]) and (bool(args.parts) != bool(allowed) or not set(args.parts) <= set(allowed)):
        ap.error(f"{args.action} : " + (", ".join(allowed) or "sans partie") + (", ou launcher seul" if args.action == "restart" else ""))
    run(args.action, args.parts)


if __name__ == "__main__":
    main()
