"""
Turn a Discord message into speakable, language-tagged sentences.

Pipeline (see prepare()):
  1. Swap things that are not plain words for placeholders: code blocks,
     spoilers, links and GIFs, timestamps, custom and normal emoji,
     @everyone/@here. Each placeholder knows how to say itself in English and
     in Swahili, so it is rendered after the sentence's language is known.
  2. Strip markdown, squash repeated letters and laughter, expand slang
     from the lexicon ("words").
  3. Split into sentences and tag each as Swahili or English from common
     words. Sentences that are only emoji or links take a neighbour's language.
  4. Render placeholders and the per-language lexicon in each sentence.
  5. Add who is speaking ("Danny said," / "Danny amesema,"), replies and
     attachments ("sent a GIF of a cat dancing").
"""

import json
import logging
import os
import re
from dataclasses import dataclass, field
from datetime import datetime, timedelta, timezone
from urllib.parse import unquote, urlparse

import emoji as emoji_lib

log = logging.getLogger(__name__)

SW = "sw"
EN = "en"
LANGS = (SW, EN)

# ── Language detection ────────────────────────────────────────────────────────

# Very frequent function words and chat words. Words that are common in both
# languages are left out on purpose.
_SW_WORDS = set(
    """
    na ni ya wa la za kwa katika kwenye hii hiyo huyu huo hao hizi hizo ile
    yule wale kama lakini au pia sana tu bado tena sasa leo kesho jana
    mimi wewe yeye sisi nyinyi wao yangu yako yake yetu yenu yao
    wangu wako wake wetu wenu changu chako chake
    nini nani wapi lini vipi gani mbona je
    ndio ndiyo hapana sawa poa safi fiti freshi mambo habari hujambo sijambo
    asante asanteni karibu tafadhali samahani pole haya basi labda kweli
    niko uko yuko tuko mko nina una ana tuna mna wana sina huna hana
    naenda unaenda anaenda tunaenda nataka unataka anataka sitaki hutaki
    nimefika umefika nimesema umesema nimeona umeona nakupenda nakuja
    kuna hakuna iko haiko ilikuwa itakuwa kitu vitu mtu watu siku saa
    rafiki msee wasee buda maze manze kabisa kidogo kubwa ndogo mzuri
    mbaya nzuri vizuri juu chini ndani nje hapa pale huko kule
    niaje aje vile ivo ivi hivyo hivi hapo hata
    """.split()
)

_EN_WORDS = set(
    """
    the a an and or but if then so because of to in on at for from with by
    about into over after before is are was were be been being am do does did
    have has had will would can could should shall may might must not
    i you he she it we they me him her us them my your his its our their
    this that these those there here what who where when why how which
    yes yeah yep nope okay please thanks thank sorry hello hey hi bye
    just like really very good bad great nice cool all some any every
    get got go going went come coming know think want need see look make
    guys man dude what's it's i'm don't can't won't
    """.split()
)

_WORD_RE = re.compile(r"[^\W\d_]+(?:'[^\W\d_]+)?", re.UNICODE)


def _letters(text: str) -> list[str]:
    return [w.lower() for w in _WORD_RE.findall(_strip_placeholders(text))]


def detect(text: str, default: str = SW) -> str | None:
    """Return 'sw' or 'en' for a short piece of text, None if it has no words."""
    words = _letters(text)
    if not words:
        return None

    sw = sum(w in _SW_WORDS for w in words)
    en = sum(w in _EN_WORDS for w in words)
    if sw != en:
        return SW if sw > en else EN

    # No decisive common words: Swahili words almost always end in a vowel.
    ratio = sum(w[-1] in "aeiou" for w in words) / len(words)
    if ratio >= 0.8:
        return SW
    if ratio <= 0.45:
        return EN
    return default


@dataclass
class Segment:
    text: str
    lang: str


def merge(segments: list[Segment]) -> list[Segment]:
    """Join neighbouring segments of the same language (fewer voice switches)."""
    out: list[Segment] = []
    for seg in segments:
        if out and out[-1].lang == seg.lang:
            out[-1] = Segment(out[-1].text + " " + seg.text, seg.lang)
        else:
            out.append(Segment(seg.text, seg.lang))
    return out


# ── Lexicon ───────────────────────────────────────────────────────────────────


class Lexicon:
    """lexicon.json, reloaded automatically when the file changes."""

    def __init__(self, path: str) -> None:
        self.path = path
        self._mtime = None
        self.data: dict = {}
        self._patterns: dict = {}
        self.reload_if_changed()

    def reload_if_changed(self) -> None:
        try:
            mtime = os.path.getmtime(self.path)
        except OSError:
            if self._mtime is not None:
                log.warning("Lexicon %s disappeared, keeping the last version", self.path)
            return
        if mtime == self._mtime:
            return
        try:
            with open(self.path, encoding="utf-8") as f:
                data = json.load(f)
        except (OSError, ValueError) as exc:
            log.warning("Could not load lexicon %s (%s), keeping the last version", self.path, exc)
            return
        self.data = {k: {kk.lower(): vv for kk, vv in v.items()} if isinstance(v, dict) else v
                     for k, v in data.items()}
        # Emoji keys are case-free symbols, keep them exactly as written.
        self.data["emoji"] = data.get("emoji", {})
        self._patterns = {}
        self._mtime = mtime
        log.info("Lexicon loaded: %s", self.path)

    def section(self, name: str) -> dict:
        value = self.data.get(name, {})
        return value if isinstance(value, dict) else {}

    def apply(self, name: str, text: str) -> str:
        """Replace whole words from one section (case-insensitive)."""
        table = self.section(name)
        if not table:
            return text
        pattern = self._patterns.get(name)
        if pattern is None:
            keys = sorted(table, key=len, reverse=True)
            pattern = re.compile(
                r"(?<![\w'])(" + "|".join(map(re.escape, keys)) + r")(?![\w'])", re.IGNORECASE
            )
            self._patterns[name] = pattern
        return pattern.sub(lambda m: str(table[m.group(1).lower()]), text)


_DEFAULT_LEXICON_PATH = os.path.join(os.path.dirname(os.path.abspath(__file__)), "lexicon.json")
LEXICON = Lexicon(os.environ.get("LEXICON_PATH", _DEFAULT_LEXICON_PATH))


# ── Placeholders ──────────────────────────────────────────────────────────────

_PH_RE = re.compile("(\\d+)")


@dataclass
class _Thing:
    en: str
    sw: str
    sendable: bool = False  # a GIF or link: "Danny sent a GIF" when it is the whole message

    def say(self, lang: str) -> str:
        return self.sw if lang == SW else self.en


@dataclass
class _Doc:
    things: list[_Thing] = field(default_factory=list)

    def add(self, en: str, sw: str | None = None, sendable: bool = False) -> str:
        self.things.append(_Thing(en, sw if sw is not None else en, sendable))
        return f" {len(self.things) - 1} "

    def render(self, text: str, lang: str) -> str:
        return _PH_RE.sub(lambda m: self.things[int(m.group(1))].say(lang), text)


def _strip_placeholders(text: str) -> str:
    return _PH_RE.sub(" ", text)


# ── Links and GIFs ────────────────────────────────────────────────────────────

_URL_RE = re.compile(r"<?(https?://[^\s<>]+)>?", re.IGNORECASE)
_MASKED_LINK_RE = re.compile(r"\[([^\]]+)\]\((https?://[^)\s]+)\)")

_SITES = {
    "youtube.com": "YouTube", "youtu.be": "YouTube", "twitter.com": "X", "x.com": "X",
    "instagram.com": "Instagram", "tiktok.com": "TikTok", "spotify.com": "Spotify",
    "twitch.tv": "Twitch", "reddit.com": "Reddit", "github.com": "GitHub",
    "facebook.com": "Facebook", "whatsapp.com": "WhatsApp", "steamcommunity.com": "Steam",
    "store.steampowered.com": "Steam", "discord.gg": "Discord invite",
    "discord.com": "Discord", "netflix.com": "Netflix", "google.com": "Google",
}


def _gif_words(url: str) -> str | None:
    """Words describing a Tenor/Giphy/.gif link, '' if it is a GIF with no words, None if not a GIF."""
    parsed = urlparse(url)
    host = parsed.netloc.lower().removeprefix("www.").removeprefix("media.")
    path = unquote(parsed.path)
    is_gif = (
        host.endswith("tenor.com")
        or host.endswith("giphy.com")
        or path.lower().endswith(".gif")
    )
    if not is_gif:
        return None

    last = [p for p in path.split("/") if p]
    if host.endswith("tenor.com") and len(last) >= 2 and last[0] == "view":
        slug = last[1]                     # cat-dancing-gif-123456
    elif host.endswith("giphy.com") and len(last) >= 2 and last[0] in ("gifs", "stickers"):
        slug = last[1]                     # funny-cat-abc123XYZ
    else:
        return ""
    words = [w for w in re.split(r"[-_]+", slug) if w]
    while words and (words[-1].lower() in ("gif", "gifs", "sticker") or any(c.isdigit() for c in words[-1])):
        words.pop()                        # drop "gif" and trailing ids
    if host.endswith("giphy.com") and words and re.fullmatch(r"[A-Za-z0-9]{10,}", words[-1]):
        words.pop()
    words = [w for w in words if w.lower() not in ("gif", "gifs")]
    return " ".join(words[:8])


def _link_thing(doc: _Doc, url: str) -> str:
    gif = _gif_words(url)
    if gif is not None:
        if gif:
            return doc.add(f"a GIF of {gif}", f"GIF ya {gif}", sendable=True)
        return doc.add("a GIF", "GIF", sendable=True)

    host = urlparse(url).netloc.lower().removeprefix("www.").removeprefix("m.")
    site = next((name for domain, name in _SITES.items()
                 if host == domain or host.endswith("." + domain)), None)
    if site:
        return doc.add(f"a {site} link", f"link ya {site}", sendable=True)
    return doc.add("a link", "link", sendable=True)


# ── Emoji ─────────────────────────────────────────────────────────────────────

_CUSTOM_EMOJI_RE = re.compile(r"<a?:(\w+):\d+>")
_SKIN_TONE_RE = re.compile(r"_(?:light|medium-light|medium|medium-dark|dark)_skin_tone")
_MAX_EMOJI_WORDS = 3


def _split_name(name: str) -> str:
    """'pepe_Laugh2' -> 'pepe Laugh'."""
    name = re.sub(r"([a-z])([A-Z])", r"\1 \2", name)
    name = re.sub(r"[_\-.]+", " ", name)
    name = re.sub(r"\d+", " ", name)
    return " ".join(name.split())


def _emote_words(name: str) -> str:
    return str(LEXICON.section("emotes").get(name.lower()) or _split_name(name) or "emoji")


def _emoji_words(char: str) -> tuple[str, str]:
    table = LEXICON.section("emoji")
    value = table.get(char) or table.get(char.replace("️", ""))
    if isinstance(value, dict):
        return value.get("en", ""), value.get("sw", value.get("en", ""))
    if isinstance(value, str):
        return value, value
    data = emoji_lib.EMOJI_DATA.get(char) or emoji_lib.EMOJI_DATA.get(char.replace("️", ""))
    if not data:
        return "", ""
    words = _SKIN_TONE_RE.sub("", data["en"].strip(":")).replace("_", " ")
    return words, words


def _replace_emoji(doc: _Doc, text: str) -> str:
    """Each run of emoji becomes one placeholder; repeats are said once."""
    found = emoji_lib.emoji_list(text)
    if not found:
        return text

    out, pos, i = [], 0, 0
    while i < len(found):
        start, chars, end = found[i]["match_start"], [found[i]["emoji"]], found[i]["match_end"]
        while i + 1 < len(found) and not text[end:found[i + 1]["match_start"]].strip():
            i += 1
            chars.append(found[i]["emoji"])
            end = found[i]["match_end"]
        i += 1

        en_words, sw_words = [], []
        for ch in chars:
            en, sw = _emoji_words(ch)
            if en and en not in en_words and len(en_words) < _MAX_EMOJI_WORDS:
                en_words.append(en)
                sw_words.append(sw)
        out.append(text[pos:start])
        if en_words:
            out.append(doc.add(", ".join(en_words), ", ".join(sw_words)))
        pos = end
    out.append(text[pos:])
    return "".join(out)


# ── Other Discord syntax ──────────────────────────────────────────────────────

_CODE_BLOCK_RE = re.compile(r"```.*?```", re.DOTALL)
_INLINE_CODE_RE = re.compile(r"`([^`]+)`")
_SPOILER_RE = re.compile(r"\|\|.+?\|\|", re.DOTALL)
_TIMESTAMP_RE = re.compile(r"<t:(-?\d+)(?::[tTdDfFR])?>")
_RAW_MENTION_RE = re.compile(r"<(?:@[!&]?|#)\d+>")
_EVERYONE_RE = re.compile(r"@(everyone|here)\b")
_HEADER_RE = re.compile(r"^\s*(?:#{1,3}|-#|>>>|>)\s*", re.MULTILINE)
_EMPHASIS_RE = re.compile(r"(?<![\w*_~])(\*{1,3}|_{1,3}|~~)(?=\S)(.+?)(?<=\S)\1(?![\w*_~])")
_REPEAT_RE = re.compile(r"([^\W\d_])\1{2,}")
_PUNCT_REPEAT_RE = re.compile(r"([!?.])\1+")
_LAUGH_RE = re.compile(
    r"\b(?:[ah]*ha(?:ha)+h?|he(?:he)+|hi(?:hi)+|lo+l+|lmf?a+o+|rofl|x+d+|ja(?:ja)+)\b", re.IGNORECASE
)
_SPACE_RE = re.compile(r"\s+")
_SENTENCE_RE = re.compile(r"[^.!?\n]+[.!?]*")

_EAT = timezone(timedelta(hours=3))  # Nairobi
_MONTHS_EN = ["January", "February", "March", "April", "May", "June", "July",
              "August", "September", "October", "November", "December"]
_MONTHS_SW = ["Januari", "Februari", "Machi", "Aprili", "Mei", "Juni", "Julai",
              "Agosti", "Septemba", "Oktoba", "Novemba", "Desemba"]


def _timestamp(doc: _Doc, m: re.Match) -> str:
    try:
        when = datetime.fromtimestamp(int(m.group(1)), _EAT)
    except (OverflowError, OSError, ValueError):
        return " "
    return doc.add(f"{_MONTHS_EN[when.month - 1]} {when.day}",
                   f"tarehe {when.day} {_MONTHS_SW[when.month - 1]}")


def _extract(doc: _Doc, text: str) -> str:
    """Step 1 and 2: placeholders, markdown, repeats, laughter, slang."""
    text = _CODE_BLOCK_RE.sub(lambda m: doc.add("a code block", "code"), text)
    text = _INLINE_CODE_RE.sub(r"\1", text)
    text = _SPOILER_RE.sub(lambda m: doc.add("a spoiler", "siri"), text)
    text = _MASKED_LINK_RE.sub(r"\1", text)
    text = _URL_RE.sub(lambda m: _link_thing(doc, m.group(1)), text)
    text = _TIMESTAMP_RE.sub(lambda m: _timestamp(doc, m), text)
    text = _CUSTOM_EMOJI_RE.sub(lambda m: doc.add(_emote_words(m.group(1))), text)
    text = _EVERYONE_RE.sub(
        lambda m: doc.add("everyone", "kila mtu") if m.group(1) == "everyone"
        else doc.add("everyone here", "wote hapa"),
        text,
    )
    text = _RAW_MENTION_RE.sub(" ", text)
    text = _replace_emoji(doc, text)

    text = _HEADER_RE.sub("", text)
    for _ in range(2):  # nested **_like this_**
        text = _EMPHASIS_RE.sub(r"\2", text)
    text = _REPEAT_RE.sub(r"\1\1", text)           # "nooooo" -> "noo"
    text = _PUNCT_REPEAT_RE.sub(r"\1", text)       # "!!!" -> "!"
    text = _LAUGH_RE.sub("haha", text)
    text = LEXICON.apply("words", text)
    return text


# ── Names ─────────────────────────────────────────────────────────────────────


def speakable_name(name: str) -> str:
    """'xX_Danny254_Xx 🔥' -> 'Danny'. Uses the lexicon's names first."""
    name = (name or "").strip()
    names = LEXICON.section("names")
    if name.lower() in names:
        return str(names[name.lower()])

    cleaned = emoji_lib.replace_emoji(name, replace=" ").strip()
    cleaned = re.sub(r"^[xX]{1,2}(?=[_\-.\sA-Z])|(?<=[_\-.\sa-z])[xX]{1,2}$", "", cleaned)
    cleaned = _split_name(cleaned)
    cleaned = re.sub(r"[^\w\s'-]", " ", cleaned)
    cleaned = " ".join(cleaned.split())
    if cleaned.lower() in names:
        return str(names[cleaned.lower()])
    return LEXICON.apply("names", cleaned)


# ── Speaker phrases and attachments ───────────────────────────────────────────

_PHRASES = {
    "said":         {EN: "{name} said,",                       SW: "{name} amesema,"},
    "replied":      {EN: "{name} replied to {to},",            SW: "{name} amemjibu {to},"},
    "sent":         {EN: "{name} sent {things}.",              SW: "{name} ametuma {things}."},
    "replied_sent": {EN: "{name} replied to {to} with {things}.", SW: "{name} amemjibu {to} kwa {things}."},
    "sent_bare":    {EN: "Sent {things}.",                     SW: "Ametuma {things}."},
    "and_sent":     {EN: "And sent {things}.",                 SW: "Na ametuma {things}."},
}

_NOUNS = {
    #  kind:   (en one,             en many,             sw one,            sw many)
    "image":   ("an image",          "{n} images",        "picha",           "picha {n}"),
    "gif":     ("a GIF",             "{n} GIFs",          "GIF",             "GIF {n}"),
    "video":   ("a video",           "{n} videos",        "video",           "video {n}"),
    "audio":   ("an audio clip",     "{n} audio clips",   "sauti",           "sauti {n}"),
    "voice":   ("a voice message",   "{n} voice messages", "ujumbe wa sauti", "jumbe {n} za sauti"),
    "file":    ("a file",            "{n} files",         "faili",           "faili {n}"),
    "sticker": ("a sticker",         "{n} stickers",      "stika",           "stika {n}"),
}


def _join(items: list[str], lang: str) -> str:
    if len(items) <= 1:
        return "".join(items)
    return ", ".join(items[:-1]) + (" na " if lang == SW else " and ") + items[-1]


def _describe_attachments(attachments: list[dict], lang: str) -> list[str]:
    """[{'kind': 'image'}, {'kind': 'sticker', 'name': 'wave'}] -> ['an image', 'a wave sticker']."""
    counts: dict[str, int] = {}
    named: list[str] = []
    for a in attachments:
        kind = a.get("kind", "file")
        kind = kind if kind in _NOUNS else "file"
        name = _split_name(str(a.get("name") or ""))
        if kind == "sticker" and name:
            named.append(f"stika ya {name}" if lang == SW else f"a {name} sticker")
        else:
            counts[kind] = counts.get(kind, 0) + 1

    out = []
    for kind, n in counts.items():
        en_one, en_many, sw_one, sw_many = _NOUNS[kind]
        if lang == SW:
            out.append(sw_one if n == 1 else sw_many.format(n=n))
        else:
            out.append(en_one if n == 1 else en_many.format(n=n))
    return out + named


def _phrase(key: str, lang: str, **kw) -> str:
    return _PHRASES[key][lang].format(**kw)


# ── Main entry point ──────────────────────────────────────────────────────────


def prepare(
    text: str,
    *,
    lang: str = "auto",
    default: str = SW,
    speaker: str = "",
    reply_to: str = "",
    attachments: list[dict] | None = None,
) -> list[Segment]:
    """Turn a message into language-tagged segments ready for an engine."""
    LEXICON.reload_if_changed()
    attachments = list(attachments or [])
    forced = lang if lang in LANGS else None

    doc = _Doc()
    body = _extract(doc, text or "")

    # A message that is only GIFs/links reads as "sent a GIF of ...".
    sent_things: list[int] = []
    if not _letters(body):
        ids = [int(i) for i in _PH_RE.findall(body)]
        if ids and all(doc.things[i].sendable for i in ids):
            sent_things = ids
            body = ""

    # Sentences, each with a language.
    sentences = [s.strip() for s in _SENTENCE_RE.findall(body)]
    sentences = [s for s in sentences if s and (_letters(s) or _PH_RE.search(s))]
    langs = [forced or detect(s, default) for s in sentences]
    for i, value in enumerate(langs):  # emoji-only sentences borrow a neighbour's language
        if value is None:
            langs[i] = next((x for x in langs[i - 1::-1] if x) if i else iter(()), None) \
                or next((x for x in langs[i + 1:] if x), None) or default

    segments = []
    for s, sl in zip(sentences, langs):
        s = doc.render(s, sl)
        s = LEXICON.apply(sl, s)
        s = LEXICON.apply("names", s)
        s = _SPACE_RE.sub(" ", s).strip()
        s = re.sub(r"\s+([,.!?])", r"\1", s)
        if s:
            segments.append(Segment(s, sl))

    # Who said it, replies and attachments.
    first = segments[0].lang if segments else (forced or default)
    last = segments[-1].lang if segments else first

    def things_in(l: str) -> list[str]:
        return [doc.things[i].say(l) for i in sent_things] + _describe_attachments(attachments, l)

    name = speakable_name(speaker) if speaker else ""
    to = speakable_name(reply_to) if reply_to else ""
    if speaker and not name:
        name = "Mtu" if first == SW else "Someone"

    if segments:
        if name and to:
            segments.insert(0, Segment(_phrase("replied", first, name=name, to=to), first))
        elif name:
            segments.insert(0, Segment(_phrase("said", first, name=name), first))
        extra = things_in(last)
        if extra:
            segments.append(Segment(_phrase("and_sent", last, things=_join(extra, last)), last))
    else:
        items = things_in(first)
        if not items:
            return []
        joined = _join(items, first)
        if name and to:
            segments = [Segment(_phrase("replied_sent", first, name=name, to=to, things=joined), first)]
        elif name:
            segments = [Segment(_phrase("sent", first, name=name, things=joined), first)]
        else:
            segments = [Segment(_phrase("sent_bare", first, things=joined), first)]

    return segments
