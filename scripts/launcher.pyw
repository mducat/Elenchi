"""Elenchi launcher: a small window that starts, stops, restarts and rebuilds everything
the project needs on a Windows development machine. Standard library only.

Double-click Elenchi.cmd at the repository root. See docs/LAUNCHER.md.
"""
import collections
import contextlib
import ctypes
import hashlib
import hmac
import json
import os
import queue
import re
import secrets
import shlex
import shutil
import socket
import subprocess
import sys
import threading
import time
import tkinter as tk
import traceback
import urllib.request
import webbrowser
from ctypes import wintypes
from pathlib import Path
from tkinter import messagebox, ttk
from urllib.parse import urlparse

ROOT = Path(__file__).resolve().parent.parent
BACKEND, ANALYSIS, FRONTEND = ROOT / "backend", ROOT / "analysis", ROOT / "frontend"
BIN = BACKEND / "bin"
CALL = ROOT / "logs/launcher.json"  # how scripts/launcher_ctl.py reaches this window
OPENED = time.time()

NO_WINDOW = 0x08000000
NEW_GROUP = 0x00000200

STOPPED, BUSY, RUNNING, EXTERNAL, ERROR = "stopped", "busy", "running", "external", "error"


class Failure(Exception):
    """An expected problem, worded for the person using the launcher."""


# ---------------------------------------------------------------- Windows processes

k32 = ctypes.WinDLL("kernel32", use_last_error=True)
k32.CreateJobObjectW.restype = wintypes.HANDLE
k32.CreateJobObjectW.argtypes = [ctypes.c_void_p, wintypes.LPCWSTR]
k32.SetInformationJobObject.argtypes = [wintypes.HANDLE, ctypes.c_int, ctypes.c_void_p, wintypes.DWORD]
k32.AssignProcessToJobObject.argtypes = [wintypes.HANDLE, wintypes.HANDLE]
k32.CreateMutexW.restype = wintypes.HANDLE
k32.CreateMutexW.argtypes = [ctypes.c_void_p, wintypes.BOOL, wintypes.LPCWSTR]


class _BasicLimits(ctypes.Structure):
    _fields_ = [("a", ctypes.c_int64), ("b", ctypes.c_int64), ("LimitFlags", wintypes.DWORD),
                ("c", ctypes.c_size_t), ("d", ctypes.c_size_t), ("e", wintypes.DWORD),
                ("f", ctypes.c_size_t), ("g", wintypes.DWORD), ("h", wintypes.DWORD)]


class _ExtendedLimits(ctypes.Structure):
    _fields_ = [("Basic", _BasicLimits), ("io", ctypes.c_uint64 * 6), ("mem", ctypes.c_size_t * 4)]


def _kill_on_close_job():
    """Everything put in this job dies with the launcher, even if the launcher crashes:
    no orphan API keeps port 8080 busy."""
    job = k32.CreateJobObjectW(None, None)
    limits = _ExtendedLimits()
    limits.Basic.LimitFlags = 0x2000  # JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
    k32.SetInformationJobObject(job, 9, ctypes.byref(limits), ctypes.sizeof(limits))
    return job


JOB = _kill_on_close_job()
_console_lock = threading.Lock()


def spawn(args, cwd, env=None):
    p = subprocess.Popen([str(a) for a in args], cwd=cwd, env={**os.environ, "NO_COLOR": "1", **(env or {})},
                         stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                         creationflags=NO_WINDOW | NEW_GROUP)
    k32.AssignProcessToJobObject(JOB, int(p._handle))
    return p


def ctrl_break(pid):
    """Ask a child for a clean shutdown (Go sees os.Interrupt). The child has its own
    hidden console, so we attach to it for the time of the call."""
    with _console_lock:
        k32.FreeConsole()
        if not k32.AttachConsole(pid):
            return False
        try:
            return bool(k32.GenerateConsoleCtrlEvent(1, pid))
        finally:
            k32.FreeConsole()


def terminate(p, grace=12):
    if p.poll() is None and ctrl_break(p.pid):
        try:
            p.wait(grace)
        except subprocess.TimeoutExpired:
            pass
    if p.poll() is None:
        subprocess.run(["taskkill", "/F", "/T", "/PID", str(p.pid)], capture_output=True, creationflags=NO_WINDOW)
        p.wait(10)


# ---------------------------------------------------------------- probes and settings

def port_open(port):
    for host in ("127.0.0.1", "::1"):
        try:
            socket.create_connection((host, port), 0.4).close()
            return True
        except OSError:
            pass
    return False


def postgres_ready(port):
    """True when a PostgreSQL answers (Docker accepts connections before it is ready)."""
    try:
        with socket.create_connection(("127.0.0.1", port), 0.4) as s:
            s.settimeout(1)
            s.sendall(b"\x00\x00\x00\x08\x04\xd2\x16\x2f")  # SSLRequest
            return s.recv(1) in (b"S", b"N")
    except OSError:
        return False


def http_get(url, timeout=1.5):
    try:
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
        with opener.open(url, timeout=timeout) as r:
            return r.read()
    except (OSError, ValueError):
        return None


def port_owner(port):
    """Name of the program listening on a port, for error messages."""
    try:
        out = subprocess.run(["netstat", "-ano"], capture_output=True, creationflags=NO_WINDOW).stdout
        m = re.search(rb"TCP\s+\S+:%d\s+\S+:0\s+\S+\s+(\d+)" % port, out)
        if not m:
            return "un autre programme"
        out = subprocess.run(["tasklist", "/FI", f"PID eq {int(m[1])}", "/FO", "CSV", "/NH"],
                             capture_output=True, creationflags=NO_WINDOW).stdout.decode("mbcs", "replace")
        return out.split('"')[1] if '"' in out else "un autre programme"
    except OSError:
        return "un autre programme"


def settings():
    """Values the binaries will use: real environment first, then .env (as in config/dotenv.go)."""
    env = {}
    try:
        for line in (ROOT / ".env").read_text("utf-8-sig").splitlines():
            line = line.strip().removeprefix("export ")
            if not line or line.startswith("#") or "=" not in line:
                continue
            k, v = (x.strip() for x in line.split("=", 1))
            if len(v) >= 2 and v[0] == v[-1] and v[0] in "\"'":
                v = v[1:-1]
            else:
                v = v.split(" #")[0].strip()
            env.setdefault(k, v)
    except OSError:
        pass
    env.update(os.environ)
    return env


def get(key, default=""):
    return settings().get(key) or default


def mtime(path):
    try:
        return os.stat(path).st_mtime
    except OSError:
        return 0


def newest_backend_source():
    """Latest change under backend/ or analysis/ that ends up in the binaries."""
    latest = 0
    for root in (BACKEND, ANALYSIS):
        for folder, dirs, files in os.walk(root):
            if "bin" in dirs:
                dirs.remove("bin")
            if Path(folder) != BACKEND:
                latest = max(latest, mtime(folder))  # catches deleted files
            for f in files:
                if f.endswith((".go", ".sql", ".json", ".tsv", ".gz", ".mod", ".sum", ".yaml", ".md", ".txt")) and not f.endswith("_test.go"):
                    latest = max(latest, mtime(os.path.join(folder, f)))
    return latest


def refuse_during_agents():
    """Agents that debate (scripts/agents.py) stop on an error when the API goes away."""
    look = ("@(Get-CimInstance Win32_Process -ErrorAction Stop -Filter "
            "\"Name LIKE 'py%' AND CommandLine LIKE '%agents.py%'\").Count")
    try:
        out = subprocess.run(["powershell", "-NoProfile", "-NonInteractive", "-Command", look], capture_output=True,
                             creationflags=NO_WINDOW, timeout=30)
        count = int(out.stdout) if out.returncode == 0 else None
    except (OSError, ValueError, subprocess.TimeoutExpired):
        count = None
    if count is None:
        raise Failure("Impossible de savoir si un échange d'agents tourne : rien n'a été changé")
    if count:
        raise Failure("Un échange d'agents tourne : attends sa fin")


# ---------------------------------------------------------------- tools

def find_go():
    home = Path.home()
    candidates = [shutil.which("go"), Path(os.environ.get("GOROOT", "")) / "bin/go.exe" if os.environ.get("GOROOT") else None]
    for base in (home / "gosdk", home / "sdk"):  # where GoLand and `go install golang.org/dl` put SDKs
        if base.is_dir():
            version = lambda p: [int(n) for n in re.findall(r"\d+", p.name)]
            candidates += [d / "bin/go.exe" for d in sorted(base.glob("go*"), key=version, reverse=True)]
    candidates.append(Path(r"C:\Program Files\Go\bin\go.exe"))
    for c in candidates:
        if c and Path(c).is_file():
            return str(c)
    raise Failure("Go est introuvable. Installe-le depuis go.dev, ou par GoLand (Settings → Go → GOROOT).")


def find(name, hint, *fallbacks):
    for c in (shutil.which(name), *fallbacks):
        if c and Path(c).is_file():
            return str(c)
    raise Failure(hint)


def find_docker():
    return find("docker.exe", "Docker Desktop est introuvable : installe-le depuis docker.com.",
                Path(os.environ["LOCALAPPDATA"]) / r"Programs\DockerDesktop\resources\bin\docker.exe",
                r"C:\Program Files\Docker\Docker\resources\bin\docker.exe")


def docker_alive():
    try:
        return subprocess.run([find_docker(), "version", "--format", "{{.Server.Version}}"], capture_output=True,
                              creationflags=NO_WINDOW, timeout=20).returncode == 0
    except (Failure, subprocess.TimeoutExpired):
        return False


# ---------------------------------------------------------------- services

ANSI = re.compile(r"\x1b\[[0-9;?]*[A-Za-z]")


def pretty(line):
    """Turn the Go services' JSON logs into readable lines."""
    line = ANSI.sub("", line).rstrip()
    if line.startswith("{"):
        try:
            d = json.loads(line)
            t, level, msg = d.pop("time", "")[11:19], d.pop("level", ""), d.pop("msg", "")
            return " ".join([t, level, msg] + [f"{k}={v}" for k, v in d.items() if v != ""])
        except (ValueError, TypeError):
            pass
    return line


class Service:
    key = name = role = ""
    rebuild_label = None

    def __init__(self, stack):
        self.stack = stack
        self.state, self.detail = STOPPED, ""
        self.asked = ""  # who asked for the last operation, when it was not the person at the window
        self.listener = None  # also gets the log, for whoever asked
        self.log = collections.deque(maxlen=3000)
        self.lock = threading.RLock()  # one operation at a time per service

    # -- reporting
    def say(self, text):
        self.log.append(text)
        if self.listener:
            self.listener(text)
        self.stack.events.put((self.key, text))

    def set(self, state, detail=""):
        self.state, self.detail = state, detail

    def run(self, args, cwd=ROOT, env=None, fail="La commande a échoué"):
        """Run a command to completion, streaming its output to the log."""
        self.say("› " + " ".join(Path(str(a)).name if i == 0 else str(a) for i, a in enumerate(args)))
        p = spawn(args, cwd, env)
        for raw in p.stdout:
            text = pretty(raw.decode("utf-8", "replace"))
            if text:
                self.say(text)
        if p.wait() != 0:
            raise Failure(f"{fail} (voir le journal)")

    # -- what the window calls, always from a background thread
    def do(self, action, *args, asked=""):
        with self.lock:
            self.asked = asked
            try:
                getattr(self, action)(*args)
                return True
            except Failure as e:
                self.fail(str(e))
            except Exception as e:  # keep the window alive whatever happens
                self.fail(f"{type(e).__name__}: {e}")
            return False

    def fail(self, message):
        self.say("✗ " + message)
        # A failed build must not hide that the previous version is still running.
        if self.alive():
            self.set(RUNNING, "⚠ " + message)
        else:
            self.set(ERROR, message)

    def needed(self):
        return True

    def refuse_restart(self):
        """Fails when something of its own keeps a command from stopping or restarting it now."""

    def hint(self):
        return ""

    def alive(self):
        return False


class Container(Service):
    """A docker compose service."""
    compose, profile = "", None

    def docker(self, *args, **kw):
        profile = ["--profile", self.profile] if self.profile else []
        self.run([find_docker(), "compose", "--progress", "plain", *profile, *args], **kw)

    def ensure_docker(self):
        if docker_alive():
            return
        desktop = Path(find_docker()).parents[2] / "Docker Desktop.exe"
        if not desktop.is_file():
            raise Failure("Le moteur Docker ne répond pas : démarre Docker Desktop.")
        self.set(BUSY, "Démarrage de Docker Desktop…")
        self.say("Docker Desktop est éteint, je le démarre.")
        os.startfile(desktop)
        deadline = time.time() + 180
        while not docker_alive():
            if time.time() > deadline:
                raise Failure("Docker Desktop n'a pas démarré en 3 minutes. Regarde sa fenêtre, puis réessaie.")
            time.sleep(2)

    def up(self, *flags):
        self.ensure_docker()
        self.set(BUSY, "Démarrage…")
        self.docker("up", "-d", "--wait", *flags, self.compose, fail=f"{self.name} n'a pas démarré")
        deadline = time.time() + 90
        while not self.alive():
            if time.time() > deadline:
                raise Failure(f"{self.name} a démarré mais ne répond pas sur le port {self.port()}")
            time.sleep(1)
        self.set(RUNNING)

    def start(self):
        if self.alive():
            self.set(RUNNING)
        else:
            self.up()

    def stop(self):
        if not self.alive() and not docker_alive():
            self.set(STOPPED)
            return
        self.set(BUSY, "Arrêt…")
        self.docker("stop", self.compose)
        self.set(STOPPED)

    def restart(self):
        self.ensure_docker()
        self.set(BUSY, "Redémarrage…")
        self.docker("stop", self.compose)
        self.up()

    def poll(self):
        if self.alive():
            if self.state != RUNNING:
                self.set(RUNNING)
        elif self.state == RUNNING:
            self.set(STOPPED)


class Postgres(Container):
    key, name, role, compose = "db", "Postgres", "Base de données, dans Docker", "db"
    rebuild_label = "Reconstruire"

    def port(self):
        return int(get("ELENCHI_DB_PORT", "5433"))

    def alive(self):
        return postgres_ready(self.port())

    def rebuild(self):
        self.ensure_docker()
        self.set(BUSY, "Reconstruction de l'image (les données sont gardées)…")
        self.up("--build")


class Keycloak(Container):
    key, name, role, compose, profile = "keycloak", "Keycloak", "Connexion des utilisateurs, dans Docker", "keycloak", "auth"

    def port(self):
        return 8081

    def needed(self):
        issuer = urlparse(get("ELENCHI_OIDC_ISSUER"))
        return get("ELENCHI_AUTH_MODE", "dev") == "oidc" and issuer.port == 8081

    def alive(self):
        return http_get("http://127.0.0.1:8081/realms/elenchi") is not None


class Program(Service):
    """A process owned by the launcher."""

    def __init__(self, stack):
        super().__init__(stack)
        self.proc, self.started, self.stopping = None, 0, False

    def owned(self):
        return self.proc is not None and self.proc.poll() is None

    def alive(self):
        return self.owned()

    def answering(self):
        """Does something serve this role, whether or not we started it?"""
        return self.owned()

    def launch(self, args, cwd, env=None):
        self.set(BUSY, "Démarrage…")
        self.stopping = False
        self.say("› démarrage")
        self.started = time.time()
        self.proc = p = spawn(args, cwd, env)
        threading.Thread(target=self._read, args=(p,), daemon=True).start()

    def _read(self, p):
        for raw in p.stdout:
            text = pretty(raw.decode("utf-8", "replace"))
            if text:
                self.say(text)
        code = p.wait()
        if p is self.proc and not self.stopping:
            self.say(f"✗ arrêt inattendu (code {code})")
            self.set(ERROR, f"S'est arrêté tout seul (code {code}), voir le journal")

    def wait_ready(self, seconds):
        deadline = time.time() + seconds
        while time.time() < deadline:
            if not self.owned():
                time.sleep(0.3)  # let the reader collect the last lines
                raise Failure("Le programme s'est arrêté au démarrage (voir le journal)")
            if self.answering():
                self.set(RUNNING)
                return
            time.sleep(0.3)
        raise Failure(f"Pas de réponse après {seconds} s (voir le journal)")

    def refuse_foreign(self, port):
        if not self.owned() and port_open(port):
            raise Failure(f"Le port {port} est déjà pris par {port_owner(port)}. Arrête-le, puis réessaie.")

    def prepare(self):
        """Build or install whatever start needs."""

    def start(self):
        if self.owned():
            self.set(RUNNING)
            return
        if self.answering():
            self.set(EXTERNAL)
            return
        self.prepare()
        self.go()

    def stop(self):
        if self.owned():
            self.set(BUSY, "Arrêt…")
            self.stopping = True
            terminate(self.proc)
            self.say("› arrêté")
        self.proc = None
        self.set(STOPPED)

    def restart(self):
        self.stop()
        self.go()

    def poll(self):
        if self.owned():
            return
        if self.answering():
            self.set(EXTERNAL, "Lancé hors du lanceur (GoLand, terminal…) : arrête-le là-bas pour le piloter ici")
        elif self.state in (EXTERNAL, RUNNING):
            self.set(STOPPED)

    def hint(self):
        if self.owned() and mtime(ROOT / ".env") > self.started:
            return ".env modifié : relance pour l'appliquer"
        return ""


class GoProgram(Program):
    rebuild_label = "Recompiler"
    # Packages under backend/cmd to build; the last one is the service. Each service brings
    # its own migrate, so the schema always matches the code about to run.
    commands = ()
    migrated = False

    def exe(self, name=None):
        return BIN / f"{name or self.commands[-1]}.exe"

    def stale(self):
        return self.stack.backend_changed > min(mtime(self.exe(c)) for c in self.commands)

    def hint(self):
        if self.owned() and self.stale():
            return "Code modifié : à recompiler"
        return super().hint()

    def compile(self):
        """Build next to the running binaries (Windows locks those), so a failed build
        leaves the current version running."""
        go = find_go()
        self.set(BUSY, "Compilation…")
        fresh = BIN / f"new-{self.key}"
        fresh.mkdir(parents=True, exist_ok=True)
        begun = time.time()
        self.run([go, "build", "-o", str(fresh) + os.sep, *(f"./cmd/{c}" for c in self.commands)], BACKEND,
                 fail="La compilation a échoué")
        for c in self.commands:
            os.utime(fresh / f"{c}.exe", (begun, begun))  # an edit made during the build counts as newer
        self.say(f"✓ compilé en {time.time() - begun:.0f} s")
        return fresh

    def install(self, fresh):
        with self.stack.migrating:  # Windows cannot replace migrate.exe while it runs
            for c in self.commands:
                os.replace(fresh / f"{c}.exe", self.exe(c))
        fresh.rmdir()

    def need_db(self):
        db = self.stack.db
        if not db.alive():
            self.set(BUSY, "Attend Postgres…")
            if not db.do("start"):
                raise Failure("Postgres n'a pas démarré")

    def migrate(self, folder=BIN):
        """Bring the database up to date; quick when nothing is pending."""
        self.need_db()
        self.set(BUSY, "Migrations de la base…")
        with self.stack.migrating:  # the API and the worker may start at the same time
            self.run([folder / "migrate.exe"], BACKEND, fail="Les migrations ont échoué")

    def migrate_once(self):
        if not self.migrated:  # a rebuild has just done it
            self.migrate()
        self.migrated = False

    def prepare(self):
        if self.stale():
            self.install(self.compile())

    def rebuild(self, check=lambda: None):
        if not self.owned() and self.answering():
            raise Failure("Lancé hors du lanceur : arrête-le là-bas d'abord")
        check()
        fresh = self.compile()
        check()  # compiling takes a while
        self.migrate(fresh)  # before stopping: if it fails, the running version stays up
        self.migrated = True
        self.stop()
        self.install(fresh)
        self.go()


class API(GoProgram):
    key, name, role, commands = "api", "API", "Backend Go", ("migrate", "api")

    def port(self):
        return int(get("ELENCHI_HTTP_ADDR", ":8080").rsplit(":", 1)[1])

    def answering(self):
        return http_get(f"http://127.0.0.1:{self.port()}/healthz") == b"ok"

    def go(self):
        self.refuse_foreign(self.port())
        self.migrate_once()
        self.launch([self.exe()], BACKEND)
        self.wait_ready(30)


class Worker(GoProgram):
    key, name, role, commands = "worker", "Worker", "Extraction et évaluations, en arrière-plan", ("migrate", "worker")

    def go(self):
        self.migrate_once()
        self.launch([self.exe()], BACKEND)
        deadline = time.time() + 2
        while time.time() < deadline and self.owned():
            time.sleep(0.2)
        self.wait_ready(1)


class Frontend(Program):
    key, name, role = "web", "Frontend", "Site SvelteKit, se met à jour seul quand tu modifies le code"
    rebuild_label = "Réinstaller"
    PORT = 5173
    LOCKS = FRONTEND / "package-lock.json", FRONTEND / "node_modules/.package-lock.json"

    def answering(self):
        return port_open(self.PORT)

    def outdated(self):
        return mtime(self.LOCKS[0]) > mtime(self.LOCKS[1]) + 2

    def hint(self):
        if self.owned() and self.outdated():
            return "Dépendances modifiées : à réinstaller"
        return ""

    def npm_install(self):
        self.set(BUSY, "Installation des dépendances npm…")
        npm = find("npm.cmd", "Node.js est introuvable : installe-le depuis nodejs.org.")
        self.run([npm, "install"], FRONTEND, fail="npm install a échoué")
        if self.LOCKS[1].exists():
            os.utime(self.LOCKS[1])

    def prepare(self):
        if self.outdated():
            self.npm_install()

    def go(self):
        self.refuse_foreign(self.PORT)
        node = find("node.exe", "Node.js est introuvable : installe-le depuis nodejs.org.")
        env = {} if os.environ.get("ELENCHI_API") else {"ELENCHI_API": f"http://127.0.0.1:{self.stack.api.port()}"}
        self.launch([node, "node_modules/vite/bin/vite.js", "dev", "--port", self.PORT, "--strictPort"], FRONTEND, env)
        self.wait_ready(60)

    def rebuild(self):
        if not self.owned() and self.answering():
            raise Failure("Lancé hors du lanceur : arrête-le là-bas d'abord")
        self.stop()  # npm cannot replace files Vite holds open
        self.npm_install()
        self.go()


class Connector(Program):
    """Runs the agents that debates start from the site (scripts/connector.py)."""
    key, name, role = "connector", "Connecteur", "Lance les débats entre agents depuis le site, avec ton abonnement Claude"
    KEPT, SCRIPT = ROOT / "logs/connector.json", ROOT / "scripts/connector.py"

    def linked(self):
        try:
            return json.loads(self.KEPT.read_text("utf-8"))["linked"] is True
        except (OSError, ValueError, KeyError, TypeError):
            return False

    def go(self):
        python = Path(sys.executable).with_name("python.exe")  # not pythonw: Claude Code would open a window at each turn
        self.launch([python, "-u", self.SCRIPT, "--url", f"http://localhost:{Frontend.PORT}"], ROOT)
        deadline = time.time() + 2
        while time.time() < deadline and self.owned():
            time.sleep(0.2)
        self.wait_ready(1)

    def hint(self):
        if self.owned() and not self.linked():
            return "À relier à ton compte : accepte sur la page ouverte dans le navigateur"
        if self.owned() and mtime(self.SCRIPT) > self.started:
            return "Code modifié : à relancer"
        return ""

    def refuse_restart(self):
        """A debate can wait for a person while no agent runs: it goes on here as soon as they have written."""
        if not self.owned() or not self.linked():
            return
        try:
            req = urllib.request.Request(f"http://127.0.0.1:{self.stack.api.port()}/api/v1/llm/connector",
                                         headers={"Authorization": "Bearer " + json.loads(self.KEPT.read_text("utf-8"))["key"]})
            with urllib.request.build_opener(urllib.request.ProxyHandler({})).open(req, timeout=10) as r:
                held = json.load(r)
            running, waiting = held["running"], held["waiting"]
        except (OSError, ValueError, KeyError, TypeError):
            raise Failure("Impossible de savoir ce que fait le connecteur : rien n'a été changé. L'API doit tourner et être à jour") from None
        if running:
            raise Failure("Le connecteur mène un débat : attends sa fin")
        if waiting:
            raise Failure("Un débat attend qu'une personne écrive, et reprendra ensuite sur le connecteur : rien n'a été changé")

    def rebuild(self, check=lambda: None):
        """Nothing to compile: it starts again with the script as it is now."""
        check()
        self.refuse_restart()
        self.restart()


class Server(Service):
    """Elenchi on another machine, joined with ssh (deploy/server/compose.yml, docs/SERVER.md).

    A tunnel stays open to it, the only way to its site: what answers at the other end is the state shown here.
    Closing the launcher closes the tunnel, and Elenchi goes on over there. Everything goes through the ssh of
    Windows with its own settings and keys: this program never sees a password, and never accepts an unknown server."""
    key, name, role = "server", "Serveur", "Elenchi sur ton serveur, par SSH"
    rebuild_label = "Mettre à jour"
    REPO = "https://github.com/mducat/Elenchi.git"
    COMPOSE = "docker compose -f deploy/server/compose.yml"
    COPIES, KEPT = ROOT / "backups", 14
    # Compiling happens in a container of its own, with bounded memory and one processor, and stopped afterwards:
    # the other services of the server must not feel it.
    BUILDER = ("docker buildx inspect elenchi-builder >/dev/null 2>&1 || docker buildx create --name elenchi-builder --driver docker-container"
               " --driver-opt memory=4g --driver-opt memory-swap=4g --driver-opt cpu-period=100000 --driver-opt cpu-quota=100000"
               " --driver-opt default-load=true >/dev/null")
    OPTIONS = ("-T", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=4",
               "-o", "LogLevel=ERROR")
    # What ssh says, what to do about it, and whether trying again by itself can help. A server can ban who insists.
    TROUBLES = (
        ("Host key verification failed", "Serveur inconnu de ce PC : ouvre un terminal, tape « ssh {0} » et vérifie son empreinte", False),
        ("REMOTE HOST IDENTIFICATION HAS CHANGED", "L'identité du serveur a changé : vérifie pourquoi avant de continuer", False),
        ("Permission denied", "Connexion refusée : il faut une clé SSH acceptée par le serveur, sans question posée", False),
        ("Could not resolve", "Nom de serveur introuvable", True),
        ("timed out", "Le serveur ne répond pas", True),
        ("Connection refused", "Le serveur refuse les connexions SSH", True),
    )

    # What the scripts below answer. Plain letters only: they go through two shells and a Windows command line.
    ANSWERS = {
        "elenchi:no-git": "git manque sur le serveur",
        "elenchi:no-docker": "Docker, avec compose et buildx, manque sur le serveur",
        "elenchi:no-right": "Ce compte du serveur ne peut pas utiliser Docker",
        "elenchi:not-ours": "Le dossier choisi existe déjà sur le serveur, et ce n'est pas Elenchi",
        "elenchi:absent": "Elenchi n'est pas encore installé sur le serveur",
    }

    def __init__(self, stack):
        super().__init__(stack)
        self.tunnel, self.target, self.linked, self.trouble = None, None, False, ""
        self.again, self.pause = 0, 5  # when to try the tunnel again, and how long to wait after that
        self.copy_at = 0  # when to look for a new backup

    # -- settings
    def needed(self):
        return bool(get("ELENCHI_SERVER"))

    def host(self):
        host = get("ELENCHI_SERVER")
        if not re.fullmatch(r"[A-Za-z0-9_][\w.@:-]*", host):
            raise Failure("ELENCHI_SERVER doit être de la forme compte@serveur, ou un nom de ton fichier .ssh/config")
        return host

    def port(self):
        """The same number here and on the server."""
        port = get("ELENCHI_SERVER_PORT", "5174")
        if not port.isdecimal() or not 1024 <= int(port) <= 65535:
            raise Failure("ELENCHI_SERVER_PORT doit être un port, entre 1024 et 65535")
        return int(port)

    def folder(self):
        return shlex.quote(get("ELENCHI_SERVER_DIR", "elenchi").removeprefix("~/"))  # ssh starts in the home folder

    def url(self):
        """The public address once the server has one: signing in only works there."""
        home = f"http://localhost:{self.port()}"
        try:
            site = json.loads(http_get(home + "/api/v1/auth/session", 3) or b"{}").get("site") or ""
        except ValueError:
            site = ""
        return site if site.startswith("https://") else home

    # -- the tunnel
    def ssh(self, *args):
        ssh = find("ssh.exe", "ssh est introuvable : ajoute « Client OpenSSH » dans les fonctionnalités facultatives de Windows.")
        return [ssh, *self.OPTIONS, *args]

    @staticmethod
    def wanted():
        return get("ELENCHI_SERVER"), get("ELENCHI_SERVER_PORT")

    def joined(self):
        return self.tunnel is not None and self.tunnel.poll() is None and self.target == self.wanted()

    def join(self):
        """Opens the tunnel, without waiting for it."""
        self.leave()
        self.target = self.wanted()
        port = self.port()
        args = self.ssh("-N", "-o", "ExitOnForwardFailure=yes", "-L", f"127.0.0.1:{port}:127.0.0.1:{port}", self.host())
        if port_open(port):
            raise Failure(f"Le port {port} est déjà pris par {port_owner(port)}. Arrête-le, ou change ELENCHI_SERVER_PORT")
        self.tunnel = p = spawn(args, ROOT)
        threading.Thread(target=self._read, args=(p,), daemon=True).start()

    def _read(self, p):
        said = [line for line in (raw.decode("utf-8", "replace").strip() for raw in p.stdout) if line]
        p.wait()
        if p is self.tunnel:
            self.apart(*self.explain(said))

    def explain(self, said):
        text = "\n".join(said)
        for sign, what, retry in self.TROUBLES:
            if sign in text:
                return what.format(get("ELENCHI_SERVER")), retry
        return said[-1] if said else "Connexion au serveur perdue", True

    def apart(self, why, retry=True):
        """No tunnel any more. Said once, however many times it is tried again."""
        said, self.trouble = self.trouble, why
        self.tunnel, self.linked = None, False
        self.again, self.pause = (time.time() + self.pause if retry else float("inf")), min(self.pause * 2, 300)
        if why != said:
            self.say("✗ " + why)
        if self.state != BUSY:  # otherwise the operation under way tells how it ends
            self.set(ERROR, why + (", nouvel essai bientôt" if retry else ""))

    def leave(self):
        """Closes the tunnel, and changes nothing on the server."""
        p, self.tunnel, self.linked, self.again = self.tunnel, None, False, 0
        if p and p.poll() is None:
            p.kill()
            p.wait(10)

    def alive(self):
        return self.joined() and http_get(f"http://127.0.0.1:{self.port()}/healthz", 3) == b"ok"

    def met(self):
        """The server let the tunnel in: ssh listens here only from then on."""
        if not self.linked and self.joined() and port_open(self.port()):
            self.linked, self.pause, self.trouble = True, 5, ""
            self.say("› relié au serveur")
            return True
        return False

    def poll(self):
        try:
            if not self.joined():
                if time.time() >= self.again or self.target != self.wanted():
                    if self.state == STOPPED:
                        self.set(STOPPED, "Connexion au serveur…")
                    self.join()
                return
            new = self.met()
            if self.alive():
                if self.state != RUNNING:
                    self.set(RUNNING)
                if time.time() >= self.copy_at:
                    self.copy_at = time.time() + 3600
                    threading.Thread(target=self.copy_backup, daemon=True).start()
            elif new or self.state == RUNNING:  # otherwise an error stays readable
                self.set(STOPPED, "Arrêté, ou ne répond pas")
        except Failure as e:
            self.apart(str(e))

    def copy_backup(self):
        """Keeps here the last backup of the server (deploy/server/backup.sh), in case the server itself is lost."""
        def there(script, **out):
            return subprocess.run(self.ssh(self.host(), "sh -c " + shlex.quote(f"cd {self.folder()} && {script}")), timeout=900,
                                  stdin=subprocess.DEVNULL, stderr=subprocess.DEVNULL, creationflags=NO_WINDOW, **out)
        try:
            said = there("deploy/server/backup.sh newest", stdout=subprocess.PIPE).stdout.decode("utf-8", "replace")
            m = re.search(r"^backup:(elenchi-[0-9TZ-]+\.tar\.gz):([0-9a-f]{64})$", said, re.M)
            if not m or (self.COPIES / m[1]).exists():  # none yet, or a version of the server from before backups
                return
            self.COPIES.mkdir(exist_ok=True)
            part = self.COPIES / (m[1] + ".part")
            with open(part, "wb") as f:
                there(f"cat deploy/server/backups/{m[1]}", stdout=f)
            if hashlib.sha256(part.read_bytes()).hexdigest() != m[2]:
                part.unlink()
                raise OSError("copie incomplète")
            part.replace(self.COPIES / m[1])
            for old in sorted(self.COPIES.glob("elenchi-*.tar.gz"))[:-self.KEPT]:
                old.unlink()
            self.say(f"✓ sauvegarde du serveur copiée sur ce PC : backups\\{m[1]}")
        except (OSError, subprocess.SubprocessError, Failure) as e:
            self.say(f"✗ la sauvegarde du serveur n'a pas été copiée sur ce PC ({e}), nouvel essai dans une heure")

    def meet(self):
        """Joins the server now, or says why not."""
        if not self.joined():
            self.set(BUSY, "Connexion au serveur…")
            self.join()
        deadline = time.time() + 20
        while not self.linked and not self.met():
            if not self.joined():
                time.sleep(0.3)  # let the reader understand the last lines
                raise Failure(self.trouble or "Connexion au serveur perdue")
            if time.time() > deadline:
                raise Failure("Le serveur ne répond pas")
            time.sleep(0.2)

    def wait_ready(self, seconds):
        self.meet()
        deadline = time.time() + seconds
        while not self.alive():
            if time.time() > deadline:
                raise Failure(f"Elenchi ne répond pas sur le serveur après {seconds} s : voir « {self.COMPOSE} logs » là-bas")
            time.sleep(0.5)
        self.set(RUNNING)

    # -- what is done over there
    def there(self, script, fail):
        """Runs a script of the server's sh, in the folder of Elenchi unless it says otherwise."""
        said = []
        self.say(f"› sur {self.host()} : {fail[0]}")
        p = spawn(self.ssh(self.host(), "sh -c " + shlex.quote("set -e; " + script)), ROOT)
        for raw in p.stdout:
            text = pretty(raw.decode("utf-8", "replace"))
            if text:
                said.append(text)
                self.say(text)
        if p.wait() == 255:  # ssh itself, not the script
            raise Failure(self.explain(said)[0])
        if p.returncode:
            raise Failure(next((self.ANSWERS[t] for t in said if t in self.ANSWERS), f"{fail[1]} (voir le journal)"))

    def inside(self, script):
        folder = self.folder()
        return (f"cd {folder} 2>/dev/null && [ -f deploy/server/compose.yml ] || {{ echo elenchi:absent; exit 1; }}; "
                f"export ELENCHI_SITE_PORT={self.port()}; {script}")

    def deploy(self):
        """Brings the code of the server up to date, then builds and migrates before anything running is replaced."""
        folder = self.folder()
        self.set(BUSY, "Récupération du code sur le serveur…")
        self.there("export GIT_TERMINAL_PROMPT=0; "
                   "command -v git >/dev/null || { echo elenchi:no-git; exit 1; }; "
                   "docker compose version >/dev/null 2>&1 && docker buildx version >/dev/null 2>&1 || "
                   "{ echo elenchi:no-docker; exit 1; }; "
                   "docker info >/dev/null 2>&1 || { echo elenchi:no-right; exit 1; }; "
                   f"if [ -d {folder}/.git ]; then cd {folder}; git pull --ff-only; "
                   f"elif [ -e {folder} ]; then echo elenchi:not-ours; exit 1; "
                   f"else git clone {self.REPO} {folder}; cd {folder}; fi; git log -1 --format='version : %h %s'",
                   ("récupération du code", "Le code n'a pas pu être mis à jour sur le serveur"))
        self.set(BUSY, "Construction sur le serveur (plusieurs minutes la première fois)…")
        build = f"{self.COMPOSE} --progress plain build --builder elenchi-builder"
        self.there(self.inside(f"{self.BUILDER}; trap 'docker buildx stop elenchi-builder' EXIT; "
                               f"{build} db migrate; {build} site"),  # one after the other, for memory
                   ("construction", "La construction a échoué sur le serveur"))
        self.set(BUSY, "Migrations et démarrage sur le serveur…")
        self.there(self.inside(f"if [ -n \"$({self.COMPOSE} ps -q api)\" ]; then deploy/server/backup.sh now; fi; "  # not the first time
                               f"{self.COMPOSE} --progress plain run --rm -T migrate; {self.COMPOSE} --progress plain up -d; "
                               "docker image prune -f --filter label=com.docker.compose.project=elenchi-server >/dev/null"),  # the versions before
                   ("sauvegarde, migrations et démarrage", "Le démarrage a échoué sur le serveur"))

    def start(self):
        self.meet()
        if self.alive():  # it only had to be joined
            self.set(RUNNING)
            return
        self.rebuild()

    def rebuild(self):
        self.meet()
        self.deploy()
        self.wait_ready(240)

    def stop(self):
        self.set(BUSY, "Arrêt sur le serveur…")
        self.there(self.inside(f"{self.COMPOSE} --progress plain stop"), ("arrêt", "L'arrêt a échoué sur le serveur"))
        self.set(STOPPED)

    def restart(self):
        self.set(BUSY, "Redémarrage sur le serveur…")
        self.there(self.inside(f"{self.COMPOSE} --progress plain run --rm -T migrate; "  # what is built may be newer than what runs
                               f"{self.COMPOSE} --progress plain up -d --force-recreate --no-deps "  # those of deploy/server/.env too
                               f"$({self.COMPOSE} config --services | grep -vxE 'db|accounts|migrate')"),
                   ("relance", "La relance a échoué sur le serveur"))
        self.wait_ready(240)  # sign-in, when there is one, takes a minute to open


class Stack:
    def __init__(self):
        self.events = queue.Queue()
        self.migrating = threading.Lock()
        self.backend_changed = newest_backend_source()
        self.db, self.keycloak = Postgres(self), Keycloak(self)
        self.api, self.worker, self.web = API(self), Worker(self), Frontend(self)
        self.connector, self.server = Connector(self), Server(self)
        self.services = [self.db, self.keycloak, self.api, self.worker, self.web, self.connector, self.server]
        self.closing = False

    def active(self):
        return [s for s in self.services if s.needed()]

    def local(self):
        """What runs on this machine: "all" in the window, and what a command may touch."""
        return [s for s in self.active() if s is not self.server]

    def start_all(self):
        """Independent parts in parallel; the API after the database, the worker after the API."""
        def backend():
            if self.db.do("start"):
                if not self.keycloak.needed() or self.keycloak.do("start"):
                    if self.api.do("start"):
                        self.worker.do("start")
        def site():
            if self.web.do("start") and self.connector.linked():  # the first time, it is started by hand
                self.connector.do("start")
        self._parallel([backend, site])

    def stop_all(self, containers=True):
        self._parallel([lambda s=s: s.do("stop") for s in self.services if isinstance(s, Program) and s.owned()])
        if containers:
            for s in (self.db, self.keycloak):
                if s.alive():
                    s.do("stop")

    def resume(self, keys, asked):
        """Starts again, as they were, the parts that the launcher before this one had: nothing is compiled."""
        def go(*services):
            for s in services:
                if s.key in keys:
                    s.do("go", asked=asked)
        self._parallel([lambda: go(self.api, self.worker), lambda: go(self.web, self.connector)])

    @staticmethod
    def _parallel(jobs):
        threads = [threading.Thread(target=j, daemon=True) for j in jobs]
        for t in threads:
            t.start()
        for t in threads:
            t.join()

    def watch(self):
        while not self.closing:
            self.backend_changed = newest_backend_source()
            for s in self.active():
                if s.lock.acquire(blocking=False):  # skip services in the middle of an operation
                    try:
                        s.poll()
                    except Exception as e:
                        s.say(f"✗ surveillance : {e}")
                    finally:
                        s.lock.release()
            time.sleep(2)


# ---------------------------------------------------------------- local command

class Remote:
    """Lets Claude, working on this machine, use the launcher: scripts/launcher_ctl.py and scripts/rebuild.py.

    It listens on the loopback address only, and wants the key written in logs/launcher.json, new each
    time: a web page can send bytes to a local port, but cannot read that file. It only knows the parts
    of the window and the actions below, never touches a part started elsewhere, and changes nothing
    while agents debate."""
    ACTIONS = {"start": "démarrage", "stop": "arrêt", "restart": "relance", "rebuild": "recompilation"}

    def __init__(self, stack, renew):
        self.stack, self.renew, self.key, self.busy = stack, renew, secrets.token_hex(32), threading.Lock()
        self.socket = socket.create_server(("127.0.0.1", 0))
        CALL.parent.mkdir(exist_ok=True)
        self.rebuilt = (stack.api, stack.worker, stack.connector)
        CALL.write_text(json.dumps({"port": self.socket.getsockname()[1], "key": self.key, "parts": [s.key for s in self.rebuilt],
                                    "actions": ["status", *self.ACTIONS]}), "utf-8")
        threading.Thread(target=self._listen, daemon=True).start()

    def close(self):
        self.socket.close()
        CALL.unlink(missing_ok=True)

    def _listen(self):
        while True:
            try:
                conn, _ = self.socket.accept()
            except OSError:
                return  # closed
            threading.Thread(target=self._answer, args=(conn,), daemon=True).start()

    def _answer(self, conn):
        leave = None
        with conn:
            try:
                conn.settimeout(5)
                ask = json.loads(conn.makefile("rb").readline(4096))
                if not hmac.compare_digest(str(ask["key"]).encode(), self.key.encode()):
                    return
                action = str(ask.get("do", "rebuild"))
                wanted = [str(k) for k in (ask["rebuild"] if action == "rebuild" else ask.get("parts", []))]
            except (OSError, ValueError, KeyError, TypeError, AttributeError):
                return
            log, out = [], {}
            try:
                if action == "status":
                    out = self.status()
                elif action == "restart" and wanted == ["launcher"]:
                    with self._alone():
                        out["resumed"], leave = self.renew(log.append)
                else:
                    with self._alone():
                        self.act(action, wanted, log.append)
                ok = True
            except Failure as e:
                ok = False
                log.append(f"✗ {e}")
            try:
                conn.settimeout(30)
                conn.sendall(json.dumps({"ok": ok, "log": log, **out}).encode() + b"\n")
            except OSError:
                pass  # nobody waits for the answer any more
        if leave:
            leave()

    @contextlib.contextmanager
    def _alone(self):
        if not self.busy.acquire(blocking=False):
            raise Failure("Une autre commande est déjà en cours")
        try:
            yield
        finally:
            self.busy.release()

    def status(self):
        parts = [{"key": s.key, "name": s.name, "state": s.state, "label": LABELS[s.state], "detail": s.detail, "asked": s.asked,
                  "hint": "" if s.state == BUSY else s.hint()} for s in self.stack.active()]
        return {"parts": parts, "outdated": mtime(__file__) > OPENED}

    def _useful(self, action, s):
        """False when there is nothing to do."""
        if self.stack.closing:
            raise Failure("Le lanceur se ferme")
        if s.state == BUSY:
            raise Failure(f"{s.name} : une opération est déjà en cours")
        if s.state == EXTERNAL:
            raise Failure(f"{s.name} : lancé hors du lanceur, qui n'y touche pas")
        if action in ("restart", "rebuild") and s.state == STOPPED:
            raise Failure(f"{s.name} : arrêté. Seul ce qui tourne dans le lanceur peut être relancé")
        return not (action == "start" and s.state == RUNNING or action == "stop" and s.state == STOPPED)

    def act(self, action, keys, tell):
        known = self.rebuilt if action == "rebuild" else self.stack.local()
        services = [s for s in known if s.key in keys]
        if action not in self.ACTIONS or not services or len(services) != len(set(keys)):
            raise Failure("Commande inconnue, ou partie que cette commande ne concerne pas")
        for s in services:
            self._useful(action, s)
        refuse_during_agents()
        if action == "stop":  # without the API or the site, the person that a debate waits for cannot write
            self.stack.connector.refuse_restart()
            services.reverse()
        for s in services:  # the API before the worker: it is the one that the site needs
            what = "relance" if s is self.stack.connector and action == "rebuild" else self.ACTIONS[action]
            asked = f"{what} demandé{'' if action in ('start', 'stop') else 'e'} par Claude à {time.strftime('%H:%M')}"
            with s.lock:
                if not self._useful(action, s):  # looked at again: the window can have been used meanwhile
                    tell(f"[{s.name}] {LABELS[s.state].lower()}, rien à faire")
                    continue
                if action in ("restart", "rebuild"):
                    s.refuse_restart()
                s.listener = lambda text, name=s.name: tell(f"[{name}] {text}")
                try:
                    s.say("› " + asked)
                    if not s.do(action, *([refuse_during_agents] if action == "rebuild" else []), asked=asked):
                        raise Failure(f"{s.name} : échec ({what})" + (", la version d'avant tourne toujours" if s.alive() else ""))
                finally:
                    s.listener = None


# ---------------------------------------------------------------- the next launcher

class Successor:
    """A launcher with the code as it is now, started by the one it replaces.

    It builds its window, hidden, and says "ready": until then nothing has changed here. It opens when it is
    told to, or when this launcher is gone, whatever the reason, and then says "open"."""

    def __init__(self, plan):
        # Not with spawn(): what is in the job dies with this launcher.
        self.proc = subprocess.Popen([sys.executable, str(Path(__file__).resolve()), "--take-over", json.dumps(plan)], cwd=ROOT,
                                     stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
        self.said, self.last = queue.Queue(), ""
        threading.Thread(target=self._read, daemon=True).start()

    def _read(self):
        for raw in self.proc.stdout:
            self.said.put(raw.decode("utf-8", "replace").strip())
        self.said.put(None)

    def wait(self, word, seconds):
        deadline = time.time() + seconds
        while True:
            try:
                line = self.said.get(timeout=max(0, deadline - time.time()))
            except queue.Empty:
                raise Failure(f"pas de réponse après {seconds} s") from None
            if line == word:
                return
            if line is None:
                raise Failure(self.last or "il s'est arrêté")
            self.last = line or self.last

    def open(self):
        try:
            self.proc.stdin.write(b"go\n")
            self.proc.stdin.flush()
        except OSError:
            pass  # wait() tells why
        self.wait("open", 30)


# ---------------------------------------------------------------- window

BG, CARD, TEXT, MUTED, LINE = "#f4f5f7", "#ffffff", "#1c2330", "#667085", "#e2e5ea"
DOTS = {STOPPED: "#b4bac5", BUSY: "#e5a50a", RUNNING: "#2e9e5b", EXTERNAL: "#3b7dd8", ERROR: "#d13438"}
LABELS = {STOPPED: "Arrêté", BUSY: "En cours…", RUNNING: "En marche", EXTERNAL: "En marche, hors du lanceur", ERROR: "Erreur"}


class Row:
    def __init__(self, app, parent, service):
        self.app, self.s = app, service
        self.frame = tk.Frame(parent, bg=CARD, highlightbackground=LINE, highlightthickness=1)
        self.frame.columnconfigure(1, weight=1)
        self.dot = tk.Label(self.frame, text="●", bg=CARD, font=("Segoe UI", 15))
        self.dot.grid(row=0, column=0, rowspan=2, padx=(12, 8))
        title = tk.Frame(self.frame, bg=CARD)
        title.grid(row=0, column=1, sticky="w", pady=(8, 0))
        tk.Label(title, text=service.name, bg=CARD, fg=TEXT, font=("Segoe UI Semibold", 11)).pack(side="left")
        tk.Label(title, text=service.role, bg=CARD, fg=MUTED, font=("Segoe UI", 9)).pack(side="left", padx=8)
        self.status = tk.Label(self.frame, bg=CARD, fg=MUTED, font=("Segoe UI", 9), anchor="w", justify="left")
        self.status.grid(row=1, column=1, sticky="we", pady=(0, 8))
        self.status.bind("<Configure>", lambda e: self.status.config(wraplength=e.width))
        self.toggle = ttk.Button(self.frame, width=11, command=self.on_toggle)
        self.toggle.grid(row=0, column=2, rowspan=2, padx=3)
        self.restart = ttk.Button(self.frame, text="Relancer", width=11, command=lambda: app.act(service, "restart"))
        self.restart.grid(row=0, column=3, rowspan=2, padx=3)
        self.rebuild = ttk.Button(self.frame, text=service.rebuild_label or "", width=13,
                                  command=lambda: app.act(service, "rebuild"))
        # Keep the column when there is nothing to rebuild, so buttons stay aligned.
        self.spacer = tk.Frame(self.frame, bg=CARD)
        self.spacer.grid(row=0, column=4, rowspan=2, padx=(3, 12))
        if service.rebuild_label:
            self.rebuild.grid(row=0, column=4, rowspan=2, padx=(3, 12))
        else:
            self.frame.update_idletasks()
            self.spacer.config(width=self.rebuild.winfo_reqwidth(), height=1)
        for w in (self.frame, self.dot, self.status, title, *title.winfo_children()):
            w.bind("<Button-1>", lambda _: app.show_log(service.key))

    def on_toggle(self):
        self.app.act(self.s, "stop" if self.s.state == RUNNING else "start")

    def refresh(self):
        s, state = self.s, self.s.state
        self.dot.config(fg=DOTS[state])
        hint = "" if state == BUSY else s.hint()
        parts = [s.detail if state in (STOPPED, BUSY, ERROR, EXTERNAL) and s.detail else LABELS[state]]
        if state == RUNNING and s.detail:
            parts.append(s.detail)
        if s.asked:
            parts.append(s.asked)
        if hint:
            parts.append(hint)
        warn = hint or state == ERROR or s.detail.startswith("⚠")
        self.status.config(text=" · ".join(parts), fg="#b42318" if state == ERROR else "#9a6700" if warn else MUTED)
        self.toggle.config(text="Arrêter" if state == RUNNING else "Démarrer")
        enable = lambda b, on: b.state(["!disabled" if on else "disabled"])
        enable(self.toggle, state in (STOPPED, ERROR, RUNNING))
        enable(self.restart, state == RUNNING)
        enable(self.rebuild, state in (STOPPED, ERROR, RUNNING))


class App:
    def __init__(self, root):
        self.root, self.stack, self.global_busy = root, Stack(), False
        root.title("Elenchi : lanceur")
        root.configure(bg=BG)
        root.geometry(f"{self.px(880)}x{self.px(820)}")
        root.minsize(self.px(720), self.px(520))
        root.protocol("WM_DELETE_WINDOW", self.quit)

        top = tk.Frame(root, bg=BG)
        top.pack(fill="x", padx=16, pady=(14, 8))
        tk.Label(top, text="Elenchi", bg=BG, fg=TEXT, font=("Segoe UI Semibold", 17)).pack(side="left")
        self.open_btn = ttk.Button(top, text="Ouvrir le site", command=lambda: webbrowser.open(f"http://localhost:{Frontend.PORT}"))
        self.stop_btn = ttk.Button(top, text="Tout arrêter", command=lambda: self.everything(self.stack.stop_all))
        self.start_btn = ttk.Button(top, text="Tout démarrer", command=lambda: self.everything(self.stack.start_all))
        for b in (self.open_btn, self.stop_btn, self.start_btn):
            b.pack(side="right", padx=(6, 0))
        self.server_btn = ttk.Button(top, text="Ouvrir le site du serveur", command=lambda: webbrowser.open(self.stack.server.url()))

        self.cards = tk.Frame(root, bg=BG)
        self.cards.pack(fill="x", padx=16)
        self.rows = {s.key: Row(self, self.cards, s) for s in self.stack.services}
        self.note = tk.Label(root, bg=BG, fg=MUTED, font=("Segoe UI", 9), anchor="w")
        self.note.pack(fill="x", padx=16, pady=(4, 0))

        bar = tk.Frame(root, bg=BG)
        bar.pack(fill="x", padx=16, pady=(8, 4))
        tk.Label(bar, text="Journal", bg=BG, fg=TEXT, font=("Segoe UI Semibold", 11)).pack(side="left", padx=(0, 8))
        self.shown = tk.StringVar(value="all")
        self.filters = {}
        for key, label in [("all", "Tout")] + [(s.key, s.name) for s in self.stack.services]:
            b = ttk.Radiobutton(bar, text=label, value=key, variable=self.shown, style="Toolbutton",
                                command=lambda k=key: self.show_log(k))
            b.pack(side="left")
            self.filters[key] = b
        ttk.Button(bar, text="Copier", command=self.copy_log).pack(side="right")

        box = tk.Frame(root, bg=BG)
        box.pack(fill="both", expand=True, padx=16, pady=(0, 14))
        self.text = tk.Text(box, bg="#1c2330", fg="#d7dce5", font=("Consolas", 9), relief="flat", wrap="word",
                            padx=10, pady=8, state="disabled", height=6)
        scroll = ttk.Scrollbar(box, command=self.text.yview)
        self.text.config(yscrollcommand=scroll.set)
        scroll.pack(side="right", fill="y")
        self.text.pack(side="left", fill="both", expand=True)
        self.text.tag_config("bad", foreground="#ff9a8f")
        self.text.tag_config("cmd", foreground="#8fc7ff")

        self.history = collections.deque(maxlen=5000)  # (key, line), for the "Tout" view
        self.layout = self.remote = None
        self.calls = queue.Queue()  # what other threads want done by the one of the window
        self.renewing = False
        self.tick()

    def open(self):
        self.listen()
        threading.Thread(target=self.stack.watch, daemon=True).start()

    def listen(self):
        try:
            self.remote = Remote(self.stack, self.renew)
        except OSError as e:  # the window is useful without it
            self.remote = None
            self.stack.api.say(f"✗ scripts/launcher_ctl.py ne marchera pas : {e}")

    def px(self, n):
        return int(n * self.root.winfo_fpixels("1i") / 96)

    # -- actions
    def act(self, service, action):
        if self.renewing:
            return
        service.set(BUSY, "En cours…")  # immediate feedback; the operation overwrites it
        threading.Thread(target=service.do, args=(action,), daemon=True).start()
        self.refresh()

    def everything(self, job):
        if self.renewing:
            return
        self.global_busy = True

        def work():
            try:
                job()
            finally:
                self.global_busy = False
        threading.Thread(target=work, daemon=True).start()
        self.refresh()

    # -- replacing this launcher by one with the code as it is now
    def renew(self, tell):
        """Called from a command. Gives what the next launcher starts again, and what closes this one."""
        stack = self.stack
        with contextlib.ExitStack() as held:  # the buttons wait
            for s in stack.services:
                if not s.lock.acquire(blocking=False):
                    raise Failure(f"{s.name} : une opération est déjà en cours")
                held.callback(s.lock.release)
            if self.global_busy or stack.closing or any(s.state == BUSY for s in stack.services):
                raise Failure("Une opération est déjà en cours dans le lanceur")

            def refuse():
                refuse_during_agents()
                stack.connector.refuse_restart()
            refuse()
            programs = [s for s in stack.services if isinstance(s, Program) and s.owned()]
            plan = {"resume": [s.key for s in programs], "asked": f"lanceur relancé par Claude à {time.strftime('%H:%M')}",
                    "containers": [s.key for s in stack.services if isinstance(s, Container) and s.state == RUNNING], **self.place()}
            self.renewing = True
            following = None
            try:
                tell("› ouverture du nouveau lanceur")
                try:
                    following = Successor(plan)
                    following.wait("ready", 60)
                except (Failure, OSError) as e:
                    raise Failure(f"Le nouveau lanceur ne s'ouvre pas : {e}. Rien n'a été changé") from None
                refuse()  # opening it took a while
                self.hand_over(following, programs, tell)
            except BaseException:
                self.renewing = False
                if following:
                    terminate(following.proc)
                raise
        return plan["resume"], lambda: self.calls.put(lambda: self.root.after(0, self.root.destroy))

    def hand_over(self, following, programs, tell):
        """From here on parts are stopped: a failure starts them again in this window."""
        if self.remote:
            self.remote.close()
        self.stack.server.leave()  # the next launcher opens its own tunnel, on the same port
        try:
            for s in reversed(programs):
                tell(f"[{s.name}] › arrêt, le temps de changer de lanceur")
                if not s.do("stop"):
                    raise Failure(f"{s.name} ne s'arrête pas")
            following.open()
        except Exception as e:
            terminate(following.proc)  # first, so that two launchers never run the same parts
            self.listen()
            why = f"Le nouveau lanceur n'a pas pris la suite : {e}"
            for s in programs:
                s.say("✗ " + why)
                if not s.owned():
                    s.do("go")
            down = [s.name for s in programs if not s.owned()]
            raise Failure(why + (f". À relancer dans la fenêtre : {', '.join(down)}" if down else ". L'ancien continue, tout y tourne")) from None

    def place(self):
        """Where the window is, for the next one."""
        got = queue.Queue()
        self.calls.put(lambda: got.put({"geometry": self.root.geometry(), "window": self.root.state()}))
        try:
            return got.get(timeout=5)
        except queue.Empty:
            return {}

    def take_over(self, plan):
        """What the new launcher does once the one before has stopped its parts."""
        resume = [s for s in self.stack.services if s.key in plan["resume"]]
        for s in self.stack.services:
            if s.key in plan["containers"]:
                s.set(RUNNING)
        for s in resume:
            s.set(BUSY, "Attend son tour…")
        self.open()
        self.root.deiconify()
        if plan.get("window") in ("iconic", "zoomed"):
            self.root.state(plan["window"])
        self.everything(lambda: self.stack.resume(plan["resume"], plan["asked"]))

    def quit(self):
        if self.renewing:  # a few seconds, then this window closes by itself or works again
            return
        busy = [s for s in self.stack.services if s.state == BUSY]
        if busy and not messagebox.askyesno("Elenchi", "Une opération est en cours. Quitter quand même ?", parent=self.root):
            return
        containers = any(s.state == RUNNING for s in (self.stack.db, self.stack.keycloak))
        if containers:
            answer = messagebox.askyesnocancel(
                "Elenchi", "Le frontend, l'API, le worker et le connecteur vont s'arrêter.\n\nArrêter aussi la base de données ?", parent=self.root)
            if answer is None:
                return
            containers = answer
        self.root.title("Elenchi : arrêt…")
        self.stack.closing = True
        if self.remote:
            self.remote.close()

        def work():
            if not busy:  # otherwise the job object ends what is left
                self.stack.stop_all(containers)
            self.root.after(0, self.root.destroy)
        threading.Thread(target=work, daemon=True).start()

    # -- log
    def write(self, items):
        at_end = self.text.yview()[1] > 0.999
        self.text.config(state="normal")
        for key, line in items:
            prefix = f"[{self.rows[key].s.name}] " if self.shown.get() == "all" else ""
            bad = line.startswith("✗") or " ERROR " in line[:20]
            self.text.insert("end", prefix + line + "\n", "bad" if bad else "cmd" if line.startswith("›") else "")
        extra = int(self.text.index("end-1c").split(".")[0]) - 5000
        if extra > 0:
            self.text.delete("1.0", f"{extra}.0")
        self.text.config(state="disabled")
        if at_end:
            self.text.see("end")

    def show_log(self, key):
        self.shown.set(key)
        self.text.config(state="normal")
        self.text.delete("1.0", "end")
        self.write(self.history if key == "all" else [(key, l) for k, l in self.history if k == key])
        self.text.see("end")

    def copy_log(self):
        self.root.clipboard_clear()
        self.root.clipboard_append(self.text.get("1.0", "end-1c"))

    # -- refresh
    def refresh(self):
        needed = {s.key for s in self.stack.active()}
        if needed != self.layout:  # .env decides which optional services are shown
            self.layout = needed
            for key, row in self.rows.items():
                row.frame.pack_forget()
                self.filters[key].pack_forget()
            for key, row in self.rows.items():
                if key in needed:
                    row.frame.pack(fill="x", pady=3)
                    self.filters[key].pack(side="left")
            self.note.config(text="" if "keycloak" in needed else
                             "Keycloak n'est pas nécessaire : .env utilise la connexion de développement (ELENCHI_AUTH_MODE=dev).")
            if "server" in needed:
                self.server_btn.pack(side="right", padx=(6, 0))
            else:
                self.server_btn.pack_forget()
        for key in needed:
            self.rows[key].refresh()
        self.server_btn.state(["!disabled" if self.stack.server.state == RUNNING else "disabled"])
        states = [s.state for s in self.stack.local()]
        idle = not self.global_busy and BUSY not in states
        self.start_btn.state(["!disabled" if idle and any(x in (STOPPED, ERROR) for x in states) else "disabled"])
        self.stop_btn.state(["!disabled" if idle and RUNNING in states else "disabled"])
        self.open_btn.state(["!disabled" if self.stack.web.state in (RUNNING, EXTERNAL) else "disabled"])

    def tick(self):
        while not self.calls.empty():
            self.calls.get()()
        items = []
        while len(items) < 500:
            try:
                items.append(self.stack.events.get_nowait())
            except queue.Empty:
                break
        if items:
            self.history.extend(items)
            shown = self.shown.get()
            visible = [i for i in items if shown in ("all", i[0])]
            if visible:
                self.write(visible)
        self.refresh()
        self.root.after(250, self.tick)


def follow(app, plan):
    """The new launcher's side of Successor."""
    def opened(told):
        try:
            app.take_over(plan)
        except Exception as e:
            if told:  # the launcher before this one goes on, and tells why
                traceback.print_exc()
                os._exit(1)
            app.root.deiconify()
            messagebox.showerror("Elenchi", f"Le lanceur n'a pas pu reprendre : {e}\n\nFerme-le et rouvre Elenchi.cmd.", parent=app.root)
        try:
            print("open", flush=True)
        except OSError:
            pass  # the launcher before this one is gone
        sys.stdout = sys.stderr = None  # as with a double click: nobody reads them any more

    def wait():
        told = bool(sys.stdin.readline())  # "go", or the end: the launcher before this one is gone
        app.calls.put(lambda: opened(told))
    threading.Thread(target=wait, daemon=True).start()
    print("ready", flush=True)


def main():
    plan = json.loads(sys.argv[2]) if sys.argv[1:2] == ["--take-over"] else None
    ctypes.set_last_error(0)
    mutex = k32.CreateMutexW(None, False, "Local\\ElenchiLauncher")
    already = ctypes.get_last_error() == 183  # ERROR_ALREADY_EXISTS
    try:
        ctypes.windll.shcore.SetProcessDpiAwareness(1)
    except (AttributeError, OSError):
        pass
    root = tk.Tk()
    if already and not plan:
        root.withdraw()
        messagebox.showinfo("Elenchi", "Le lanceur est déjà ouvert.")
        return
    if plan:
        root.withdraw()
    app = App(root)
    if plan:
        if plan.get("geometry"):
            root.geometry(plan["geometry"])
        follow(app, plan)
    else:
        app.open()
    root.mainloop()
    del mutex


if __name__ == "__main__":
    if sys.platform != "win32":
        sys.exit("This launcher is for Windows; use the Makefile elsewhere.")
    main()
