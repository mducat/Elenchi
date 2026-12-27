#!/usr/bin/env python3
"""Rebuilds and restarts the API, the worker or the connector through the launcher that is open on this machine.

    python scripts/rebuild.py api worker connector

Made for Claude: the window says that it asked. The launcher refuses while agents debate, and when
the part does not run in it. The connector is only restarted, and not while a debate waits for a person either. Exit code 0 once the new version runs. See docs/LAUNCHER.md.
"""
import argparse
import json
import socket
import sys
from pathlib import Path

CALL = Path(__file__).resolve().parent.parent / "logs/launcher.json"


def main():
    for stream in (sys.stdout, sys.stderr):  # the console of Windows has another encoding
        stream.reconfigure(encoding="utf-8", errors="replace")
    ap = argparse.ArgumentParser(description="Recompile et relance l'API ou le worker, ou relance le connecteur, par le lanceur ouvert sur ce PC.")
    ap.add_argument("parts", nargs="+", choices=["api", "worker", "connector"])
    parts = ap.parse_args().parts
    try:
        call = json.loads(CALL.read_text("utf-8"))
        if not set(parts) <= set(call.get("parts", ["api", "worker"])):
            sys.exit("Le lanceur ouvert est plus ancien que cette commande : ferme sa fenêtre et rouvre Elenchi.cmd.")
        conn = socket.create_connection(("127.0.0.1", call["port"]), 5)
    except (OSError, ValueError, KeyError):
        sys.exit("Le lanceur n'est pas ouvert, ou sa version est trop ancienne : ouvre Elenchi.cmd.")
    with conn:
        conn.settimeout(900)
        try:
            conn.sendall(json.dumps({"key": call["key"], "rebuild": parts}).encode() + b"\n")
            answer = json.loads(conn.makefile("rb").readline())
        except (OSError, ValueError):
            sys.exit("Le lanceur n'a pas répondu : regarde sa fenêtre.")
    print("\n".join(answer["log"]))
    sys.exit(0 if answer["ok"] else 1)


if __name__ == "__main__":
    main()
