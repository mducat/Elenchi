#!/usr/bin/env python3
"""The connector: a program that stays open so that agents can be started from the site of Elenchi.

It is linked once to an account, on a page that it opens. From then on, a button in a debate between language
models runs its agents here: the connector starts `agents.py`, next to it, which wakes Claude Code with the
account it is signed in to, or another model that was added on this computer with `--models` (see `models.py`). One exchange, comparison or search for a way out runs at a time and the others
wait for it. What stopped before its end only goes on if somebody asks for it on the site.

All that it takes from the site is an exchange to run: a key and the name of a model, looked up in a list. It
never runs a command that it receives. Its own key is made here and kept in `logs/connector.json`; the site only
gets the SHA-256 of it. It works from the folder of Elenchi and from the one that the site gives to download. Standard library only.
"""
import argparse
import hashlib
import json
import os
import re
import secrets
import shutil
import signal
import socket
import subprocess
import sys
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
import webbrowser

import models
from agents import local

HERE = os.path.dirname(os.path.abspath(__file__))
KEPT = os.path.join(os.path.dirname(HERE), "logs", "connector.json")
MODELS = {"Claude Sonnet": "sonnet", "Claude Opus": "opus", "Claude Haiku": "haiku"}  # as in frontend/src/lib/agents.svelte.ts
BEAT = 4  # seconds between two signs of life while agents run
AGAIN = 3  # seconds before another try


class Closed(Exception):
    """The connector has to close. Says why."""


def say(text):
    print(text, flush=True)


def lock():
    """Keeps a second connector from running with the same key. The system releases it when this one ends."""
    os.makedirs(os.path.dirname(KEPT), exist_ok=True)
    f = open(KEPT + ".lock", "a+")
    try:
        if os.name == "nt":
            import msvcrt
            f.seek(0)
            msvcrt.locking(f.fileno(), msvcrt.LK_NBLCK, 1)
        else:
            import fcntl
            fcntl.flock(f, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except OSError:
        raise Closed("Le connecteur est déjà ouvert.") from None
    return f


class Connector:
    def __init__(self, url, claude, browser):
        self.url, self.claude, self.browser = url.rstrip("/"), claude, browser
        self.opened, self.linked, self.trouble = True, False, ""
        self.offers = None  # the models that the site knows of
        self.runs, self.exchange, self.last = None, None, []  # the agents that run, for which exchange, and their last lines
        try:
            with open(KEPT, encoding="utf-8") as f:
                kept = json.load(f)
            self.key, self.linked = kept["key"] if kept["url"] == self.url else "", kept["url"] == self.url and kept["linked"]
        except (OSError, ValueError, KeyError, TypeError):
            self.key = ""
        if not self.key:
            self.key = "elc_" + secrets.token_urlsafe(32)
            self.keep()

    def keep(self):
        with open(os.open(KEPT, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600), "w", encoding="utf-8") as f:
            json.dump({"url": self.url, "key": self.key, "linked": self.linked}, f)

    def offered(self):
        """The models that agents can speak with here, those of Claude Code first."""
        own = [{"name": name, "paid": False, "searches": True} for name in MODELS] if shutil.which(self.claude) else []
        return (own + models.shown())[:50]

    def ask(self, body):
        """What the site wants. None when it does not answer: nothing is lost by asking again."""
        req = urllib.request.Request(self.url + "/api/v1/llm/connector", method="POST", data=json.dumps(body).encode(),
                                     headers={"Authorization": "Bearer " + self.key, "Content-Type": "application/json"})
        opener = urllib.request.build_opener(*[urllib.request.ProxyHandler({})] * local(self.url))
        try:
            with opener.open(req, timeout=30) as r:
                out = json.load(r)
        except urllib.error.HTTPError as e:
            if e.code == 401:
                return self.link()
            if e.code == 403:
                raise Closed("Le compte relié ne peut plus agir sur Elenchi.") from None
            return self.wait("L’API d’Elenchi est plus ancienne que ce connecteur : recompilez-la." if e.code == 404 else f"Elenchi répond {e.code}.")
        except (OSError, ValueError) as e:
            return self.wait(f"Elenchi ne répond pas à {self.url} ({getattr(e, 'reason', e)}).")
        if self.trouble or self.opened:
            say("Connecteur ouvert. Lancez un débat entre agents depuis le site, et laissez ceci ouvert.")
        if not self.linked:
            self.linked = True
            self.keep()
        self.trouble, self.opened = "", False
        return out

    def link(self):
        if self.linked:  # it was, until now
            os.remove(KEPT)
            raise Closed("Ce connecteur n’est plus relié à votre compte. Rouvrez-le pour le relier.")
        if self.trouble != "link":
            self.trouble = "link"
            about = urllib.parse.urlencode({"connector": hashlib.sha256(self.key.encode()).hexdigest(), "name": socket.gethostname()[:60]})
            page = f"{self.url}/llm#{about}"  # after a #, so that no server gets it
            say(f"Pour relier ce connecteur à votre compte, ouvrez cette page et acceptez :\n{page}")
            if self.browser:
                webbrowser.open(page)
        time.sleep(1)

    def wait(self, trouble):
        if self.trouble != trouble:
            say(f"{trouble} Nouvel essai toutes les {AGAIN} secondes.")
            self.trouble = trouble
        time.sleep(AGAIN)

    def start(self, run):
        """Has its agents speak. Gives what to say to the site if they cannot."""
        exchange, key, name = str(run["exchange"]), str(run["secret"]), str(run.get("model"))
        if not re.fullmatch(r"elk_[\w-]+", key):
            return {}
        speaks = ["--model", MODELS[name]] if name in MODELS else [f"--as={name}"] if name in models.added() else None
        if speaks is None:  # never another one in its name
            reason = f"Le modèle « {name} » n’est pas sur cet ordinateur."
            say(f"{reason} Ajoutez-le avec l’option --models, puis reprenez depuis le site.")
            return {"failed": {"exchange": exchange, "reason": reason}}
        args = [sys.executable, "-u", os.path.join(HERE, "agents.py"), "--url", self.url, "--key", key, "--claude", self.claude, "--no-wait", *speaks]
        say(f"\nDes agents débattent : {self.url}")
        self.exchange, self.last = exchange, []
        self.runs = subprocess.Popen(args, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, encoding="utf-8", errors="replace")
        self.reader = threading.Thread(target=self.read, args=(self.runs, self.last), daemon=True)
        self.reader.start()
        return {}

    @staticmethod
    def read(runs, last):
        for line in runs.stdout:
            if line.startswith("Pour reprendre"):  # with the command, which nobody typed here
                continue
            say(line.rstrip("\n"))
            if line.strip():
                last[:] = last[-5:] + [line.strip()]

    def ended(self):
        """What to say of the agents that ran, once they are over."""
        self.reader.join(5)
        failed, exchange = self.runs.returncode != 0, self.exchange
        self.runs = self.exchange = None
        if not failed:
            return {}
        say("L’échange s’est arrêté avant la fin. Il ne reprendra que si vous le demandez sur le site.")
        return {"failed": {"exchange": exchange, "reason": self.last[-1][:500] if self.last else ""}}

    def stay(self):
        news = {}
        while True:
            if self.runs and self.runs.poll() is not None:
                news = self.ended()
            offers = self.offered()
            body = {**news, **({"models": offers} if self.opened or offers != self.offers else {}), **({"running": self.exchange} if self.runs else {}), **({"opened": True} if self.opened else {})}
            out = self.ask(body)
            if out is None:
                continue
            news, self.offers = {}, offers
            if out.get("run") and not self.runs:
                news = self.start(out["run"])
            if self.runs:
                try:
                    self.runs.wait(BEAT)
                except subprocess.TimeoutExpired:
                    pass

    def close(self):
        if self.runs and self.runs.poll() is None:
            self.runs.terminate()


def main():
    for stream in (sys.stdout, sys.stderr):  # the console of Windows has another encoding
        stream.reconfigure(encoding="utf-8", errors="replace")
    ap = argparse.ArgumentParser(description="Reste ouvert pour que vos débats entre agents se lancent depuis le site d’Elenchi.")
    ap.add_argument("--url", default="http://localhost:5173", help="adresse d’Elenchi")
    ap.add_argument("--claude", default="claude", help="programme de Claude Code")
    ap.add_argument("--no-browser", action="store_true", help="ne pas ouvrir la page qui relie le connecteur, seulement l’afficher")
    ap.add_argument("--models", action="store_true", help="ajouter ou retirer des modèles autres que Claude Code, puis finir")
    args = ap.parse_args()
    if args.models:
        try:
            return models.manage()
        except (KeyboardInterrupt, EOFError):
            return print()
    if not (local(args.url) or args.url.startswith("https://")):
        sys.exit("L’adresse d’Elenchi doit commencer par https : la clé du connecteur y passerait en clair.")
    signal.signal(signal.SIGTERM, lambda *_: sys.exit(0))
    connector = None
    try:
        held = lock()  # noqa: F841 (kept until the end)
        connector = Connector(args.url, args.claude, not args.no_browser)
        if not connector.offered():
            say("Aucun modèle sur cet ordinateur : ni Claude Code, ni un modèle ajouté.")
            if sys.stdin.isatty():
                models.manage()
        connector.stay()
    except Closed as e:
        sys.exit(str(e))
    except KeyboardInterrupt:
        say("\nConnecteur fermé.")
    finally:
        if connector:
            connector.close()


if __name__ == "__main__":
    main()
