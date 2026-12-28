"""Models other than Claude Code for the agents: those of an API that is paid by use, or that run on this computer.

Whoever owns the connector adds them here, with `connector.py --models`. They are kept with their keys in
`logs/models.json`, on this computer: Elenchi only gets their names, whether they cost something and what they cannot do.

Four ways to speak to them, since they are not the same everywhere: the Messages API of Anthropic, the Responses API of OpenAI (its
older one has no tools for its recent models), the Chat Completions that most others took over, and the API of Ollama, the
only one where the length that a model reads can be asked for: it otherwise cuts a long text without a word. Only the first one
gives the pages that it opens, which is what Elenchi asks of a fact: the others look nothing up online. Standard library only.
"""
import base64
import getpass
import json
import os
import re
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request

from agents import CHECKER, DOCUMENT, LOG, LOOKS, OPENINGS, STEPS, SYSTEM, Agent, Desk, Halted, Stop, local, read_json, same_page, say

FOLDER = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "logs")
KEPT, SPENT = os.path.join(FOLDER, "models.json"), os.path.join(FOLDER, "spent.json")
LIMIT = 1_500_000  # tokens of an exchange, unless its owner says otherwise: a whole debate took about a million
CONTEXT = 32_768  # tokens that a model of Ollama is asked to read at once
WAITS = (3, 10, 30, 60)  # seconds before each new try, when a service is busy
ANSWER = 16_000  # tokens of an answer, for an API that wants a number
PAGE = 30_000  # tokens of a page that is opened, at most
MOST = 60  # characters of a name, as Elenchi takes them


class Stay(urllib.request.HTTPRedirectHandler):
    """Follows no redirection: a key is for one address."""

    def redirect_request(self, *_):
        return None


def send(url, headers, body=None, timeout=600):
    """The JSON that a service answers. Tries again when it is busy."""
    opener = urllib.request.build_opener(Stay, *[urllib.request.ProxyHandler({})] * local(url))
    data = None if body is None else json.dumps(body).encode()
    for wait in (*WAITS, None):
        try:
            with opener.open(urllib.request.Request(url, data, {"Content-Type": "application/json", "User-Agent": "elenchi-connector", **headers}), timeout=timeout) as r:
                out = json.load(r)
            if not isinstance(out, dict):
                raise Halted("réponse incompréhensible")
            return out
        except urllib.error.HTTPError as e:
            raw, after = e.read(100_000), e.headers.get("Retry-After") or ""
            said, busy = told(raw), e.code in (408, 429, 500, 502, 503, 504, 529) and b"insufficient_quota" not in raw
            if not busy or wait is None:
                raise Halted(f"erreur {e.code}{', ' + said if said else ''}") from None
            time.sleep(min(int(after), 120) if after.isdigit() else wait)
        except TimeoutError:  # not again: it may have been paid
            raise Halted(f"pas de réponse en {timeout // 60} minutes") from None
        except ValueError:
            raise Halted("réponse incompréhensible") from None
        except OSError as e:
            if isinstance(getattr(e, "reason", None), TimeoutError) or wait is None or wait > WAITS[1]:
                raise Halted(f"{urllib.parse.urlsplit(url).netloc} ne répond pas ({getattr(e, 'reason', e)})") from None
            time.sleep(wait)


def told(raw):
    """What an error says, wherever a service puts it."""
    try:
        out = json.loads(raw)
    except ValueError:
        return ""
    out = out[0] if isinstance(out, list) and out else out
    error = out.get("error", out) if isinstance(out, dict) else out
    text = error.get("message") or error.get("detail") if isinstance(error, dict) else error
    return re.sub(r"\s+", " ", str(text or ""))[:300]


def whole(n):
    return n if isinstance(n, int) else 0


def arguments(given):
    """What a model gives to a tool, as text or not."""
    try:
        given = json.loads(given) if isinstance(given, str) else given
    except ValueError:
        return {}
    return given if isinstance(given, dict) else {}


class Chat:
    """A conversation, in the words of Chat Completions. The others change what differs."""
    path, listing, timeout = "/chat/completions", "/models", 600

    def __init__(self, model, system="", prompt="", tools=()):
        self.model, self.system, self.tools = model, system, tools
        self.messages, self.length = self.first(prompt), len(system) + len(prompt)

    def first(self, prompt):
        return [{"role": "system", "content": self.system}, {"role": "user", "content": prompt}]

    @staticmethod
    def headers(key):
        return {"Authorization": f"Bearer {key}"} if key else {}

    @staticmethod
    def names(out):
        """The models that a service lists."""
        return [str(m["id"]).removeprefix("models/") for m in out.get("data") or []]

    def functions(self):
        return [{"type": "function", "function": {"name": t["name"], "description": t["description"], "parameters": t["inputSchema"]}} for t in self.tools]

    def body(self):
        return {"model": self.model["id"], "messages": self.messages} | ({"tools": self.functions()} if self.tools else {})

    def read(self, out):
        """What an answer says, the tools that it calls, each with its id, and why it was cut, if it was. It stays in the conversation as it came:
        some services want back what they put there."""
        choice = out["choices"][0]
        message = {k: v for k, v in choice["message"].items() if v is not None}
        self.messages.append(message)
        said = message.get("content") or ""
        if isinstance(said, list):
            said = "".join(str(part.get("text", "")) for part in said if part.get("type") == "text")
        calls = [(c.get("id"), c["function"]["name"], arguments(c["function"].get("arguments"))) for c in message.get("tool_calls") or []]
        return said or message.get("refusal") or "", calls, {"length": "trop longue", "content_filter": "refusée par le service"}.get(choice.get("finish_reason"))

    def give(self, results):
        """What the tools gave: id, name and text of each."""
        self.messages += [{"role": "tool", "tool_call_id": id, "content": text} for id, _, text in results]

    def used(self, out):
        """Tokens read, read again from what the service kept, and written."""
        u = out.get("usage") or {}
        again = whole((u.get("prompt_tokens_details") or {}).get("cached_tokens"))
        return whole(u.get("prompt_tokens")) - again, again, whole(u.get("completion_tokens"))


class Responses(Chat):
    path = "/responses"

    def first(self, prompt):
        return [{"role": "user", "content": prompt}]

    def body(self):
        tools = [{"type": "function", "name": t["name"], "description": t["description"], "parameters": t["inputSchema"], "strict": False} for t in self.tools]
        return {"model": self.model["id"], "instructions": self.system, "input": self.messages, "store": False} | ({"tools": tools} if tools else {})

    def read(self, out):
        if out.get("status") == "failed":
            raise Halted(str((out.get("error") or {}).get("message") or "échec"))
        self.messages += out["output"]
        said = "".join(str(part.get("text") or part.get("refusal") or "") for item in out["output"] if item.get("type") == "message" for part in item.get("content") or [])
        calls = [(i["call_id"], i["name"], arguments(i.get("arguments"))) for i in out["output"] if i.get("type") == "function_call"]
        why = (out.get("incomplete_details") or {}).get("reason") if out.get("status") == "incomplete" else None
        return said, calls, {"max_output_tokens": "trop longue", "content_filter": "refusée par le service"}.get(why, why)

    def give(self, results):
        self.messages += [{"type": "function_call_output", "call_id": id, "output": text} for id, _, text in results]

    def used(self, out):
        u = out.get("usage") or {}
        again = whole((u.get("input_tokens_details") or {}).get("cached_tokens"))
        return whole(u.get("input_tokens")) - again, again, whole(u.get("output_tokens"))


class Messages(Chat):
    path, listing = "/messages", "/models?limit=1000"
    web = 0  # searches, and pages, that it can ask for

    def first(self, prompt):
        return [{"role": "user", "content": prompt}]

    @staticmethod
    def headers(key):
        return {"x-api-key": key, "anthropic-version": "2026-10-21"}

    def body(self):
        tools = [{"name": t["name"], "description": t["description"], "input_schema": t["inputSchema"]} for t in self.tools]
        if self.web:  # these versions give whole pages, and work with every model
            tools += [{"type": "web_search_20250305", "name": "web_search", "max_uses": self.web},
                      {"type": "web_fetch_20250910", "name": "web_fetch", "max_uses": self.web, "max_content_tokens": PAGE}]
        out = {"model": self.model["id"], "max_tokens": ANSWER, "system": self.system, "messages": self.messages}
        return out | ({"tools": tools, "cache_control": {"type": "ephemeral"}} if tools else {})  # it is read again after each tool

    def read(self, out):
        self.messages.append({"role": "assistant", "content": out["content"]})
        said = "".join(b["text"] for b in out["content"] if b["type"] == "text")
        why = out.get("stop_reason")
        calls = [(b["id"], b["name"], arguments(b["input"])) for b in out["content"] if b["type"] == "tool_use"] if why == "tool_use" else []
        return said, calls, {"max_tokens": "trop longue", "model_context_window_exceeded": "trop longue", "refusal": "refusée par le modèle"}.get(why)

    def give(self, results):
        self.messages.append({"role": "user", "content": [{"type": "tool_result", "tool_use_id": id, "content": text} for id, _, text in results]})

    def used(self, out):
        u = out.get("usage") or {}
        return whole(u.get("input_tokens")) + whole(u.get("cache_creation_input_tokens")), whole(u.get("cache_read_input_tokens")), whole(u.get("output_tokens"))


class Ollama(Chat):
    path, listing, timeout = "/api/chat", "/api/tags", 1800

    @staticmethod
    def names(out):
        return [str(m["name"]) for m in out.get("models") or []]

    def body(self):
        size = self.model.get("context") or CONTEXT
        if sum(len(m.get("content") or "") for m in self.messages) > 4 * (size - 2000):  # it would read only a part of it
            raise Halted(f"le texte ne tient pas dans les {size} jetons que ce modèle lit à la fois")
        return super().body() | {"stream": False, "options": {"num_ctx": size}}

    def read(self, out):
        message = out["message"]
        self.messages.append(message)
        calls = [(None, c["function"]["name"], arguments(c["function"].get("arguments"))) for c in message.get("tool_calls") or []]
        full = sum(self.used(out)) >= (self.model.get("context") or CONTEXT) - 1
        return message.get("content") or "", calls, "trop longue" if full or out.get("done_reason") == "length" else None

    def give(self, results):
        self.messages += [{"role": "tool", "tool_name": name, "content": text} for _, name, text in results]

    def used(self, out):
        return whole(out.get("prompt_eval_count")), 0, whole(out.get("eval_count"))


WAYS = {"messages": Messages, "responses": Responses, "chat": Chat, "ollama": Ollama}
SERVICES = [  # name, way, address, where a key is made
    ("Anthropic", "messages", "https://api.anthropic.com/v1", "https://platform.claude.com/keys/api-keys"),
    ("OpenAI", "responses", "https://api.openai.com/v1", "https://platform.openai.com/api-keys"),
    ("Google Gemini", "chat", "https://generativelanguage.googleapis.com/v1beta/openai", "https://aistudio.google.com/apikey"),
    ("Mistral", "chat", "https://api.mistral.ai/v1", "https://console.mistral.ai/api-keys"),
    ("OpenRouter, qui donne accès à beaucoup de modèles", "chat", "https://openrouter.ai/api/v1", "https://openrouter.ai/settings/keys"),
    ("Ollama, sur cet ordinateur", "ollama", "http://localhost:11434", ""),
    ("Un autre service compatible avec OpenAI (LM Studio, llama.cpp, DeepSeek, Groq…)", "chat", "", ""),
]


class Api(Agent):
    """An agent that speaks through an API."""

    def __init__(self, model):
        self.given_model, self.model, self.way = model, model["name"], WAYS[model["way"]]
        self.system, self.searches = SYSTEM, model["way"] == "messages"
        self.exchange, self.spent, self.over = None, 0, None
        self.begin()

    def runs(self, what):
        """What an exchange took so far counts, however many times this program was started for it."""
        self.exchange, self.spent = what, whole(kept(SPENT).get(what))
        if self.given_model.get("key"):  # the log was just opened, with its own keys only
            LOG.keys.append(self.given_model["key"])

    def ended(self):
        self.note(0)

    def note(self, spent):
        self.spent = spent
        if self.exchange:
            keep(SPENT, {k: v for k, v in kept(SPENT).items() if k != self.exchange} | ({self.exchange: spent} if spent else {}))

    def post(self, talk):
        """One answer of the model, once it is counted."""
        limit = self.given_model.get("limit")
        if limit and self.spent >= limit and not self.over:
            self.note(0)  # whoever asks for the rest allows as much again
            self.over = (f"La limite de {limit:,} jetons que vous avez fixée est atteinte. Reprendre en autorise autant.".replace(",", " "))
        if self.over:  # some go on without what they asked for, then ask something else
            raise Halted(self.over)
        body = talk.body()
        try:
            out = send(self.given_model["url"] + talk.path, talk.headers(self.given_model.get("key")), body, talk.timeout)
            new, again, written = talk.used(out)
            self.new, self.again, self.written = self.new + new, self.again + again, self.written + written
            self.note(self.spent + new + again + written)
            LOG.write(f"Jetons : {new} lus, {again} relus en mémoire, {written} écrits.")
            read = talk.read(out)
        except Halted as e:
            key = self.given_model.get("key")
            raise Halted(f"{self.model} s’est arrêté : {str(e).replace(key, '(clé)') if key else e}") from None
        except (KeyError, TypeError, IndexError, AttributeError):
            raise Halted(f"{self.model} s’est arrêté : réponse incompréhensible") from None
        if 0 < new + again < talk.length / 7:  # a token is about four characters
            raise Halted(f"{self.model} s’est arrêté : il n’a lu que {new + again} jetons du débat. Augmentez la longueur de contexte du service qui le fait tourner.")
        return out, *read

    def ask(self, prompt, reading, system=None, whole_debate=False):
        LOG.quote("Reçu", prompt)
        desk = Desk(json.loads(json.dumps(self.seen(reading, whole_debate)))) if reading else None
        talk, looks = self.way(self.given_model, system or self.system, prompt, desk.tools if desk else ()), []
        for _ in range(LOOKS + OPENINGS + 3):
            _, said, calls, cut = self.post(talk)
            if cut or not calls or not desk:
                break
            results = []
            for id, name, args in calls:
                if name in [t["name"] for t in desk.tools]:
                    text, about = desk.call(name, args)
                    looks.append((name, args, text, about))
                else:
                    text = "There is no such tool."
                results.append((id, name, text))
            talk.give(results)
        if looks:
            self.looked(reading, looks)
        if cut:
            say(f"   (réponse {cut})")
        LOG.quote("Répondu", said)
        return said

    def look_up(self, prompt, steps=STEPS):
        if not self.searches:
            raise Stop("ce modèle ne cherche pas en ligne")
        LOG.quote("Reçu", prompt)
        talk = Messages(self.given_model, CHECKER, prompt)
        talk.web = steps
        asked, opened, documents = {}, {}, {}
        for _ in range(6):  # a long search comes in several parts
            out, said, _, _ = self.post(talk)
            for b in out["content"]:
                if b["type"] == "server_tool_use":
                    asked[b["id"]] = b.get("input") or {}
                elif b["type"] in ("web_search_tool_result", "web_fetch_tool_result"):
                    self.found(b, asked.get(b.get("tool_use_id"), {}), opened, documents)
            if out.get("stop_reason") != "pause_turn":
                break
        else:
            raise Stop("trop de recherches sans réponse")
        LOG.quote("Répondu", said)
        return read_json(said) or {}, opened, documents

    def found(self, block, asked, opened, documents):
        """Keeps what a page gave, from the tool that opened it and not from what the model says."""
        page, name = block["content"], block["type"].removesuffix("_tool_result")
        done = not (isinstance(page, dict) and "error_code" in page)
        LOG.write(f"{'A lu' if done else 'N’a pas pu lire'} : {name} {json.dumps(asked, ensure_ascii=False)}")
        if name != "web_fetch" or not done:
            return
        source, urls = page["content"]["source"], [str(u) for u in (asked.get("url"), page.get("url")) if u]
        if source["type"] == "text":
            for u in dict.fromkeys(map(same_page, urls)):  # the same page can be asked for twice
                opened[u] = f"{opened.get(u, '')}\n{source['data']}"
            return
        data = base64.b64decode(source["data"])
        if text := self.pages(data) if len(data) <= DOCUMENT and data.startswith(b"%PDF-") else []:
            documents[urls[0]] = text
            opened.update({same_page(u): "\n".join(text) for u in urls})
        say(f"   {f'PDF lu, {len(text)} pages' if text else 'PDF illisible'} : {urls[0]}")


def kept(path):
    try:
        with open(path, encoding="utf-8") as f:
            out = json.load(f)
    except (OSError, ValueError):
        return {}
    return out if isinstance(out, dict) else {}


def keep(path, what):
    """Writes a file that only its owner reads, all at once."""
    os.makedirs(os.path.dirname(path), exist_ok=True)
    fd, new = tempfile.mkstemp(dir=os.path.dirname(path))  # readable by its owner only
    with open(fd, "w", encoding="utf-8") as f:
        json.dump(what, f, ensure_ascii=False, indent=1)
    os.replace(new, path)


def added():
    """The models that were added on this computer, by name."""
    return {m["name"]: m for m in kept(KEPT).get("models") or [] if m.get("way") in WAYS}


def agent(name):
    if not (model := added().get(name)):
        raise Stop(f"Le modèle « {name} » n’est pas sur cet ordinateur. Ajoutez-le avec « connector.py --models ».")
    return Api(model)


def shown():
    """What the site is told of them."""
    return [{"name": m["name"], "paid": bool(m.get("key")), "searches": m["way"] == "messages"} | ({"limit": m["limit"]} if m.get("limit") else {}) for m in added().values()]


def choose(names):
    """One model of a list, by its number, its name or a part of it. "" for none."""
    listed = names
    while True:
        for n, name in enumerate(listed[:40], 1):
            print(f"  {n}. {name}")
        if len(listed) > 40:
            print(f"  … et {len(listed) - 40} autres : tapez une partie du nom.")
        said = input("Modèle (numéro ou nom, vide pour annuler) : ").strip()
        if not said or said in names:
            return said
        if said.isdigit() and 0 < int(said) <= min(40, len(listed)):
            return listed[int(said) - 1]
        listed = [n for n in names if said.lower() in n.lower()]
        if not listed:
            print("Aucun modèle de ce nom.")
            listed = names


def number(said, otherwise):
    digits = re.sub(r"\D", "", said)
    return int(digits) if digits else otherwise


def add():
    """Asks for one more model, and checks its key by listing the models, which costs nothing."""
    for n, (name, *_) in enumerate(SERVICES, 1):
        print(f"  {n}. {name}")
    said = input("Service (numéro, vide pour annuler) : ").strip()
    if not said.isdigit() or not 0 < int(said) <= len(SERVICES):
        return
    name, way, url, keys = SERVICES[int(said) - 1]
    if not url:
        url = input("Adresse de l’API (par exemple http://localhost:1234/v1) : ").strip().rstrip("/")
        if not re.match("https?://", url):
            return print("Cette adresse ne commence pas par http.")
    key = ""
    if way != "ollama":
        if keys:
            print(f"Une clé se crée ici : {keys}")
        key = getpass.getpass("Clé (rien ne s’affiche ; vide s’il n’en faut pas) : ").strip()
        if key and not (key.isascii() and key.isprintable()):
            return print("Cette clé a des caractères inattendus.")
        if key and not (local(url) or url.startswith("https://")):
            return print("Avec une clé, l’adresse doit commencer par https.")
    try:
        names = sorted(WAYS[way].names(send(url + WAYS[way].listing, WAYS[way].headers(key), timeout=30)))
    except (Halted, KeyError, TypeError, AttributeError) as e:
        return print(f"Impossible de lire la liste des modèles : {e}")
    if not names:
        return print("Ce service ne donne aucun modèle." + (" Installez-en un avec « ollama pull »." if way == "ollama" else ""))
    if not (id := choose(names)):
        return
    model = {"name": id[:MOST], "way": way, "url": url, "id": id} | ({"key": key} if key else {})
    if key:
        print("Ce service facture à l’usage. Nos débats d’essai, avec Claude, ont pris de 100 000 jetons à plus d’un million.")
        model["limit"] = number(input(f"Jetons au plus pour un débat (vide pour {LIMIT}) : "), LIMIT) or LIMIT
    if way == "ollama":
        print("Plus un modèle lit de texte à la fois, plus il lui faut de mémoire. Un long débat demande au moins 32 000 jetons.")
        model["context"] = max(4096, number(input(f"Jetons lus à la fois (vide pour {CONTEXT}) : "), CONTEXT))
    keep(KEPT, {"models": [m for m in added().values() if m["name"] != model["name"]] + [model]})
    print(f"« {model['name']} » est ajouté. Le site le proposera tant que le connecteur est ouvert."
          + ("" if way == "messages" else " Il ne cherche pas en ligne : ses débats n’auront ni état des faits ni vérification."))


def manage():
    """The models of this computer, in a terminal: adding one, or taking one out."""
    while True:
        names = list(added())
        print("\nModèles ajoutés sur cet ordinateur, en plus de Claude Code :" if names else "\nAucun modèle ajouté en plus de Claude Code.")
        for n, name in enumerate(names, 1):
            limit = added()[name].get("limit")
            print(f"  {n}. {name}" + (f" ({limit} jetons au plus par débat)" if limit else ""))
        said = input("a pour ajouter, le numéro d’un modèle pour le retirer, vide pour finir : ").strip().lower()
        if not said:
            return
        if said == "a":
            add()
        elif said.isdigit() and 0 < int(said) <= len(names):
            keep(KEPT, {"models": [m for m in added().values() if m["name"] != names[int(said) - 1]]})
