#!/usr/bin/env python3
"""Rebuilds and restarts the API, the worker or the connector through the launcher that is open on this machine.

    python scripts/rebuild.py api worker connector

The same as `launcher_ctl.py rebuild`. The connector is only restarted. Exit code 0 once the new version runs.
"""
import argparse

import launcher_ctl

if __name__ == "__main__":
    launcher_ctl.utf8()
    ap = argparse.ArgumentParser(description="Recompile et relance l'API ou le worker, ou relance le connecteur, par le lanceur ouvert sur ce PC.")
    ap.add_argument("parts", nargs="+", choices=["api", "worker", "connector"])
    launcher_ctl.run("rebuild", ap.parse_args().parts)
