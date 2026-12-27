#!/usr/bin/env python3
"""Reads the text of a PDF that somebody else wrote, with nothing to install.

    python scripts/pdf_text.py file.pdf

Prints a JSON list with the text of each page, "" for one that has none, as when it was scanned. It is for the agent that checks
facts online (scripts/agents.py), which runs it apart and stops it if it takes too long. Nothing in the file is run or
followed: only the operators that place text are read, and what is unpacked is limited. An encrypted file is not read.
"""
import base64
import html.entities
import json
import re
import sys
import zlib

SIZE = 20_000_000  # bytes of a file
UNPACKED = 200_000_000  # bytes of all that a file holds, once unpacked
STREAM = 20_000_000  # bytes of one part of it
PAGES = 500
TEXT = 5_000_000  # characters in all

SPACE = b"\0\t\n\f\r "
TOKEN = re.compile(rb"[\0\t\n\f\r ]*(?:%[^\r\n]*[\0\t\n\f\r ]*)*(<<|>>|[\[\]{}]|/[^\0\t\n\f\r ()<>\[\]{}/%]*|\(|<[0-9A-Fa-f\0\t\n\f\r ]*>|[^\0\t\n\f\r ()<>\[\]{}/%]+|.)", re.S)
REF = re.compile(rb"[\0\t\n\f\r ]+(\d+)[\0\t\n\f\r ]+R(?![A-Za-z0-9])")
OBJ = re.compile(rb"(?<![0-9])(\d{1,8})[\0\t\n\f\r ]+(\d{1,5})[\0\t\n\f\r ]+obj")
ESCAPES = {ord("n"): 10, ord("r"): 13, ord("t"): 9, ord("b"): 8, ord("f"): 12}

# The names of the glyphs that a font can give and that HTML does not know by the same name.
GLYPHS = dict(zip("space exclam quotedbl numbersign dollar percent ampersand quotesingle parenleft parenright asterisk plus comma hyphen period slash "
                  "zero one two three four five six seven eight nine colon semicolon less equal greater question at".split(), map(chr, range(32, 65))),
              bracketleft="[", backslash="\\", bracketright="]", underscore="_", braceleft="{", bar="|", braceright="}", quoteright="’", quoteleft="‘",
              quotedblleft="“", quotedblright="”", quotedblbase="„", quotesinglbase="‚", guillemotleft="«", guillemotright="»", guilsinglleft="‹", guilsinglright="›",
              endash="–", emdash="—", bullet="•", ellipsis="…", fi="fi", fl="fl", ff="ff", ffi="ffi", ffl="ffl", degree="°", Euro="€", dotlessi="ı", minus="−",
              periodcentered="·", nbspace=" ", sfthyphen="-", germandbls="ß")


class Unreadable(Exception):
    pass


class Name(str):
    """/Like: a word that the format uses, unlike a text."""


class Ref(int):
    """The number of another object."""


class Word(bytes):
    """An operator of a page, or a word like true."""


class Reader:
    """Reads values one after the other."""

    def __init__(self, data, at=0):
        self.data, self.at = data, at

    def value(self, depth=0, refs=True):
        """The next value. None at the end."""
        m = TOKEN.match(self.data, self.at)
        if not m:
            return None
        self.at, t = m.end(), m[1]
        if t in (b"[", b"<<"):
            if depth > 50:
                raise Unreadable("too deep")
            found, end = [], b"]" if t == b"[" else b">>"
            while (v := self.value(depth + 1, refs)) is not None and not (isinstance(v, Word) and v == end):
                found.append(v)
            return found if t == b"[" else {k: v for k, v in zip(found[::2], found[1::2]) if isinstance(k, Name)}
        if t[:1] == b"/":
            return Name(re.sub(rb"#([0-9A-Fa-f]{2})", lambda m: bytes([int(m[1], 16)]), t[1:]).decode("latin-1"))
        if t == b"(":
            return self.text()
        if t[:1] == b"<" and len(t) > 1:
            digits = t[1:-1].translate(None, SPACE)
            return bytes.fromhex((digits + b"0" * (len(digits) % 2)).decode())
        if refs and t.isdigit() and (m := REF.match(self.data, self.at)):
            self.at = m.end()
            return Ref(t[:9])
        try:
            return float(t) if re.fullmatch(rb"[+-]?[\d.]+", t) and len(t) < 40 else Word(t)
        except ValueError:
            return Word(t)

    def text(self):
        out, depth, data, at = bytearray(), 1, self.data, self.at
        while at < len(data):
            c = data[at]
            at += 1
            if c == 92 and at < len(data):  # \
                c = data[at]
                at += 1
                if 48 <= c < 56:
                    m = re.compile(rb"[0-7]{1,3}").match(data, at - 1)
                    at = m.end()
                    out.append(int(m[0], 8) & 255)
                elif c == 13:
                    at += data[at:at + 1] == b"\n"
                elif c != 10:
                    out.append(ESCAPES.get(c, c))
                continue
            depth += (c == 40) - (c == 41)
            if not depth:
                break
            out.append(c)
        self.at = at
        return bytes(out)


class File:
    def __init__(self, data):
        if len(data) > SIZE or b"%PDF-" not in data[:1024]:
            raise Unreadable("not a PDF, or too large")
        self.left, self.objects, self.streams = UNPACKED, {}, {}
        # Without its table, which may be wrong: objects are found where they are, and the last of the same number counts.
        at, packed, trailers = 0, [], []
        while m := OBJ.search(data, at):
            r, n = Reader(data, m.end()), int(m[1])
            try:
                v = r.value()
            except Unreadable:
                at = m.end()
                continue
            at = max(r.at, m.end())
            s = re.compile(rb"[\0\t\n\f\r ]*stream\r?\n?").match(data, r.at)
            if isinstance(v, dict) and s:
                size = v.get("Length")
                end = s.end() + int(size) if type(size) is float and 0 <= size <= len(data) else -1
                if end < 0 or not re.compile(rb"[\0\t\n\f\r ]*endstream").match(data, end):
                    end = data.find(b"endstream", s.end())
                    end = len(data) if end < 0 else end
                self.streams[n], at = data[s.end():end], end
                if v.get("Type") == "ObjStm":
                    packed.append((n, v))
                elif v.get("Type") == "XRef":
                    trailers.append(v)
            else:
                self.streams.pop(n, None)
            self.objects[n] = v
        for m in re.finditer(rb"trailer", data):
            v = Reader(data, m.end()).value()
            trailers += [v] if isinstance(v, dict) else []
        if any("Encrypt" in t for t in trailers):
            raise Unreadable("encrypted")
        for n, v in packed:
            inside = Reader(self.unpack(n, v))
            count, first = self.get(v.get("N")), self.get(v.get("First"))
            if type(count) is not float or type(first) is not float:
                continue
            heads = [inside.value(refs=False) for _ in range(2 * min(int(count), 100_000))]
            for number, where in zip(heads[::2], heads[1::2]):
                if type(number) is float and type(where) is float and int(number) not in self.streams:
                    self.objects[int(number)] = Reader(inside.data, int(first + where)).value()
        self.root = next((r for t in reversed(trailers) if isinstance(r := self.get(t.get("Root")), dict)), None) or next(
            (o for o in self.objects.values() if isinstance(o, dict) and o.get("Type") == "Catalog"), {})

    def get(self, v):
        for _ in range(10):
            if not isinstance(v, Ref):
                return v
            v = self.objects.get(int(v))
        return None

    def dict(self, v):
        v = self.get(v)
        return v if isinstance(v, dict) else {}

    def list(self, v):
        v = self.get(v)
        return v if isinstance(v, list) else []

    def unpack(self, n, v):
        """What a stream holds. Nothing when it is packed in a way that text is not."""
        data, filters = self.streams.get(int(n), b""), self.get(v.get("Filter"))
        for f in filters if isinstance(filters, list) else [filters] if filters else []:
            f = self.get(f)
            try:
                if f in ("FlateDecode", "Fl"):
                    most = min(STREAM, self.left)
                    data = zlib.decompressobj().decompress(data, most) if most > 0 else b""
                elif f in ("ASCII85Decode", "A85"):
                    data = base64.a85decode(data.split(b"~>")[0].translate(None, SPACE))
                elif f in ("ASCIIHexDecode", "AHx"):
                    digits = data.split(b">")[0].translate(None, SPACE)
                    data = bytes.fromhex((digits + b"0" * (len(digits) % 2)).decode("latin-1"))
                else:
                    return b""
            except (ValueError, zlib.error):
                return b""
            self.left -= len(data)
            if self.left <= 0:
                raise Unreadable("too much inside")
        return data

    def pages(self):
        """Its pages, each with what it takes from the parts above it."""
        found, seen, waiting = [], set(), [(self.root.get("Pages"), None)]
        while waiting and len(found) < PAGES:
            ref, resources = waiting.pop()
            page = self.dict(ref)
            if isinstance(ref, Ref) and ref in seen:
                continue
            seen.add(ref if isinstance(ref, Ref) else None)
            resources = page.get("Resources", resources)
            if "Kids" in page:
                waiting += [(k, resources) for k in reversed(self.list(page["Kids"]))]
            elif page:
                found.append((page, self.dict(resources)))
        return found


def unhex(b):
    return b.decode("utf-16-be", "ignore")


class Font:
    """How the bytes of a font become characters, and how wide they are."""

    def __init__(self, file, font):
        self.two, self.names, self.widths = font.get("Subtype") == "Type0", {}, {}
        below = file.dict((file.list(font.get("DescendantFonts")) or [None])[0]) if self.two else font
        self.usual = 1000.0 if self.two else 500.0
        if self.two:
            usual = file.get(below.get("DW"))
            self.usual = usual if type(usual) is float else self.usual
            w, at = [file.get(x) for x in file.list(below.get("W"))], 0
            while at + 1 < len(w) and type(w[at]) is float:
                first = int(w[at])
                if isinstance(w[at + 1], list):
                    self.widths |= {first + n: file.get(x) for n, x in enumerate(w[at + 1])}
                    at += 2
                elif at + 2 < len(w) and type(w[at + 1]) is float:
                    self.widths |= dict.fromkeys(range(first, min(int(w[at + 1]), 65535) + 1), w[at + 2])
                    at += 3
                else:
                    break
        else:
            first = file.get(font.get("FirstChar"))
            self.widths = {int(first) + n: file.get(x) for n, x in enumerate(file.list(font.get("Widths")))} if type(first) is float else {}
            encoding = file.get(font.get("Encoding"))
            base = encoding if isinstance(encoding, str) else file.dict(encoding).get("BaseEncoding")
            table = "mac_roman" if base == "MacRomanEncoding" else "cp1252"
            self.names = {n: bytes([n]).decode(table, "ignore") for n in range(32, 256)}
            code = 0
            for x in file.list(file.dict(encoding).get("Differences")):
                if type(x) is float:
                    code = int(x)
                elif isinstance(x, Name):
                    self.names[code] = self.glyph(x)
                    code += 1
        if font.get("Subtype") == "Type3":  # its widths have a scale of its own
            matrix = file.list(font.get("FontMatrix"))
            scale = matrix[0] * 1000 if matrix and type(matrix[0]) is float else 1
            self.widths = {k: w * scale for k, w in self.widths.items() if type(w) is float}
        self.width = {k: w for k, w in self.widths.items() if type(w) is float}
        ref = font.get("ToUnicode")
        if isinstance(ref, Ref) and isinstance(file.get(ref), dict):
            self.read(file.unpack(ref, file.get(ref)))

    @staticmethod
    def glyph(name):
        name = name.split(".")[0]
        if name in GLYPHS or len(name) == 1:
            return GLYPHS.get(name, name)
        if m := re.fullmatch(r"uni([0-9A-F]{4})|u([0-9A-F]{4,5})", name):
            return chr(int(m[1] or m[2], 16))
        code = html.entities.name2codepoint.get(name) or html.entities.name2codepoint.get(name[:1] + name[1:].lower())
        return chr(code) if code else ""

    def read(self, table):
        """What the file says of its own characters."""
        r, held = Reader(table), []
        while (v := r.value(refs=False)) is not None:
            if not isinstance(v, Word):
                held.append(v)
                continue
            if v == b"endbfchar":
                for a, b in zip(held[::2], held[1::2]):
                    if isinstance(a, bytes) and isinstance(b, bytes):
                        self.names[int.from_bytes(a, "big")] = unhex(b)
            elif v == b"endbfrange":
                for a, b, to in zip(held[::3], held[1::3], held[2::3]):
                    if not (isinstance(a, bytes) and isinstance(b, bytes)):
                        continue
                    first, last = int.from_bytes(a, "big"), min(int.from_bytes(b, "big"), 65535)
                    if isinstance(to, list):
                        self.names |= {first + n: unhex(x) for n, x in enumerate(to) if isinstance(x, bytes)}
                    elif isinstance(to, bytes) and to:
                        start = int.from_bytes(to[-2:], "big")
                        self.names |= {c: unhex(to[:-2] + ((start + c - first) & 65535).to_bytes(2, "big")) for c in range(first, last + 1)}
            held = []

    def show(self, text):
        """The characters of a text, and how far it goes, in thousandths of its size."""
        codes = [int.from_bytes(text[n:n + 2], "big") for n in range(0, len(text), 2)] if self.two else list(text)
        return "".join(self.names.get(c, "") for c in codes), codes


def times(a, b):
    return (a[0] * b[0] + a[1] * b[2], a[0] * b[1] + a[1] * b[3], a[2] * b[0] + a[3] * b[2], a[2] * b[1] + a[3] * b[3],
            a[4] * b[0] + a[5] * b[2] + b[4], a[4] * b[1] + a[5] * b[3] + b[5])


class Page:
    """Puts the texts of a page one after the other, in the order in which the file has them, with a space or a new line
    where there is one to see."""

    def __init__(self, file, fonts):
        self.file, self.fonts, self.out, self.size = file, fonts, [], 0
        self.end = None  # where the last text stopped: x, y, and its height

    def draw(self, data, resources, matrix=(1, 0, 0, 1, 0, 0), depth=0):
        r, held, kept = Reader(data), [], []
        font, size, char, word, wide, lead, rise = None, 1.0, 0.0, 0.0, 1.0, 0.0, 0.0
        line = here = (1, 0, 0, 1, 0, 0)
        fonts, forms = self.file.dict(resources.get("Font")), self.file.dict(resources.get("XObject"))

        def show(text):
            nonlocal here
            if font is None or not isinstance(text, bytes):
                return
            said, codes = font.show(text)
            along = sum((font.width.get(c, font.usual) / 1000 * size + char + (word if c == 32 and not font.two else 0)) * wide for c in codes)
            start = times((1, 0, 0, 1, 0, rise), times(here, matrix))
            here = times((1, 0, 0, 1, along, 0), here)
            stop = times((1, 0, 0, 1, 0, rise), times(here, matrix))
            self.place(said, start, stop, abs(size) * (start[2] ** 2 + start[3] ** 2) ** 0.5)

        while (v := r.value(refs=False)) is not None and self.size < TEXT:
            if not isinstance(v, Word):
                held = held[-200:] + [v]
                continue
            n = [x for x in held if type(x) is float]
            if v == b"q":
                kept = kept[-100:] + [(matrix, font, size, char, word, wide, lead, rise)]
            elif v == b"Q" and kept:
                matrix, font, size, char, word, wide, lead, rise = kept.pop()
            elif v == b"cm" and len(n) >= 6:
                matrix = times(tuple(n[-6:]), matrix)
            elif v == b"BT":
                line = here = (1, 0, 0, 1, 0, 0)
            elif v == b"Tf" and len(held) > 1 and isinstance(held[-2], Name) and n:
                font, size = self.font(fonts.get(held[-2])), n[-1]
            elif v in (b"Td", b"TD") and len(n) > 1:
                lead = -n[-1] if v == b"TD" else lead
                line = here = times((1, 0, 0, 1, n[-2], n[-1]), line)
            elif v == b"Tm" and len(n) >= 6:
                line = here = tuple(n[-6:])
            elif v in (b"T*", b"'", b'"'):
                if v == b'"' and len(n) > 1:
                    word, char = n[-2:]
                line = here = times((1, 0, 0, 1, 0, -lead), line)
                if v != b"T*" and held:
                    show(held[-1])
            elif v == b"Tj" and held:
                show(held[-1])
            elif v == b"TJ" and held and isinstance(held[-1], list):
                for x in held[-1]:
                    if type(x) is float:
                        here = times((1, 0, 0, 1, -x / 1000 * size * wide, 0), here)
                    else:
                        show(x)
            elif v in (b"Tc", b"Tw", b"Tz", b"TL", b"Ts") and n:
                x = n[-1]
                char, word, wide, lead, rise = (x if v == b"Tc" else char, x if v == b"Tw" else word, x / 100 if v == b"Tz" else wide,
                                                x if v == b"TL" else lead, x if v == b"Ts" else rise)
            elif v == b"Do" and held and depth < 5:
                ref = forms.get(held[-1]) if isinstance(held[-1], Name) else None
                form = self.file.dict(ref)
                if isinstance(ref, Ref) and form.get("Subtype") == "Form":
                    m = [x for x in map(self.file.get, self.file.list(form.get("Matrix"))) if type(x) is float]
                    self.draw(self.file.unpack(ref, form), self.file.dict(form.get("Resources")) or resources, times(m, matrix) if len(m) == 6 else matrix, depth + 1)
            elif v == b"BI":  # a picture inside the page
                m = re.compile(rb"[\0\t\n\f\r ]EI(?=[\0\t\n\f\r ])").search(data, r.at)
                r.at = m.end() if m else len(data)
            held = []

    def font(self, ref):
        key = int(ref) if isinstance(ref, Ref) else id(ref)
        if key not in self.fonts:
            self.fonts[key] = Font(self.file, self.file.dict(ref)) if ref is not None else None
        return self.fonts[key]

    def place(self, said, start, stop, height):
        if not said:
            return
        if self.end:
            x, y, tall = self.end
            tall = max(min(tall, height), 0.1)
            dx, dy = start[4] - x, start[5] - y
            length = (start[0] ** 2 + start[1] ** 2) ** 0.5 or 1
            along, across = (dx * start[0] + dy * start[1]) / length, abs(dy * start[0] - dx * start[1]) / length
            if across > tall * 0.7 or along < -tall * 2:
                self.out.append("\n" if across < tall * 2.2 else "\n\n")
            elif along > tall * 0.17:
                self.out.append(" ")
        self.out.append(said)
        self.size += len(said)
        self.end = stop[4], stop[5], height

    def text(self):
        text = "".join(c for c in "".join(self.out) if c >= " " or c == "\n")
        text = re.sub(r"[^\S\n]+", " ", text.replace("ﬁ", "fi").replace("ﬂ", "fl").replace("\u00ad", "-"))
        return re.sub(r"\n{3,}", "\n\n", re.sub(r" ?\n ?", "\n", text)).strip()


def read(data):
    """The text of each page of a PDF."""
    file, fonts, out = File(data), {}, []
    for page, resources in file.pages():
        sheet, parts = Page(file, fonts), file.get(page.get("Contents"))
        try:
            sheet.draw(b"\n".join(file.unpack(c, file.dict(c)) for c in (parts if isinstance(parts, list) else [page.get("Contents")]) if isinstance(c, Ref)), resources)
        except (ArithmeticError, TypeError, ValueError, IndexError):  # what was read of it is kept
            pass
        out.append(sheet.text())
        if sum(map(len, out)) > TEXT:
            break
    return out


if __name__ == "__main__":
    try:
        with open(sys.argv[1], "rb") as f:
            print(json.dumps(read(f.read(SIZE + 1))))
    except Unreadable as e:
        sys.exit(str(e))
