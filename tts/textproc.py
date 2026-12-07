"""
Text clean-up and Swahili/English language routing.

Discord messages are short, informal and often mix the two languages, so
generic language-ID libraries do badly on them. Instead each sentence is
scored against small lists of very common words in each language; whichever
side has more hits wins, and ties go to the default language.
"""

import re
from dataclasses import dataclass

SW = "sw"
EN = "en"
LANGS = (SW, EN)

# Very frequent function words and chat words. Words that are common in both
# languages (e.g. "na" is Swahili, "no" is both) are left out on purpose.
_SW_WORDS = set(
    """
    na ni ya wa la za kwa katika kwenye hii hiyo huyu huo hao hizi hizo ile
    yule wale kama lakini au pia sana tu bado tena sasa leo kesho jana
    mimi wewe yeye sisi nyinyi wao mimi yangu yako yake yetu yenu yao
    wangu wako wake wetu wenu wangu changu chako chake
    nini nani wapi lini vipi gani kwa nini mbona je
    ndio ndiyo hapana sawa poa safi fiti freshi mambo vipi habari hujambo sijambo
    asante asanteni karibu tafadhali samahani pole haya basi labda kweli
    niko uko yuko tuko mko wako nina una ana tuna mna wana sina huna hana
    naenda unaenda anaenda tunaenda nataka unataka anataka sitaki hutaki
    nimefika umefika nimesema umesema nimeona umeona nakupenda nakuja
    kuna hakuna iko haiko ilikuwa itakuwa kitu vitu mtu watu siku saa
    rafiki msee wasee buda maze manze sana kabisa kidogo kubwa ndogo mzuri
    mbaya nzuri vizuri mbona juu chini ndani nje hapa pale huko kule
    bro msee niaje uko aje sasa vile ivo ivi hivyo hivi hapo
    """.split()
)

_EN_WORDS = set(
    """
    the a an and or but if then so because of to in on at for from with by
    about into over after before is are was were be been being am do does did
    have has had will would can could should shall may might must not
    i you he she it we they me him her us them my your his its our their
    this that these those there here what who where when why how which
    yes yeah yep nope okay ok please thanks thank sorry hello hey hi bye
    just like really very good bad great nice cool all some any every
    get got go going went come coming know think want need see look make
    lol lmao bruh guys man dude what's it's i'm don't can't won't
    """.split()
)

_WORD_RE = re.compile(r"[a-zA-Z']+")
_SENTENCE_RE = re.compile(r"[^.!?\n]+[.!?]*", re.UNICODE)


def _vowel_ending_ratio(words: list[str]) -> float:
    """Share of words ending in a vowel: high for Swahili, lower for English."""
    if not words:
        return 0.0
    return sum(w[-1] in "aeiou" for w in words) / len(words)


def detect(text: str, default: str = SW) -> str:
    """Return 'sw' or 'en' for a short piece of text."""
    words = [w.lower() for w in _WORD_RE.findall(text)]
    if not words:
        return default

    sw = sum(w in _SW_WORDS for w in words)
    en = sum(w in _EN_WORDS for w in words)
    if sw != en:
        return SW if sw > en else EN

    # No decisive common words: Swahili words almost always end in a vowel.
    ratio = _vowel_ending_ratio(words)
    if ratio >= 0.8:
        return SW
    if ratio <= 0.45:
        return EN
    return default


@dataclass
class Segment:
    text: str
    lang: str


def segment(text: str, lang: str = "auto", default: str = SW) -> list[Segment]:
    """
    Split text into sentences, each tagged with a language.

    lang='auto' detects per sentence; 'sw' or 'en' forces one language for all.
    """
    sentences = [s.strip() for s in _SENTENCE_RE.findall(text)]
    sentences = [s for s in sentences if s and _WORD_RE.search(s)] or [text.strip()]

    if lang in LANGS:
        return [Segment(s, lang) for s in sentences]
    return [Segment(s, detect(s, default)) for s in sentences]


def merge(segments: list[Segment]) -> list[Segment]:
    """Join neighbouring segments of the same language (fewer voice switches)."""
    out: list[Segment] = []
    for seg in segments:
        if out and out[-1].lang == seg.lang:
            out[-1] = Segment(out[-1].text + " " + seg.text, seg.lang)
        else:
            out.append(Segment(seg.text, seg.lang))
    return out


# ── Clean-up ──────────────────────────────────────────────────────────────────

_URL_RE = re.compile(r"https?://\S+|www\.\S+", re.IGNORECASE)
_CUSTOM_EMOJI_RE = re.compile(r"<a?:(\w+):\d+>")
_MENTION_RE = re.compile(r"<[@#][!&]?\d+>")
_REPEAT_RE = re.compile(r"(.)\1{2,}")
_SPACE_RE = re.compile(r"\s+")
# Pictographic emoji and symbols (the voices read these as noise or skip them).
_EMOJI_RE = re.compile(
    "[\U0001F000-\U0001FAFF\U00002600-\U000027BF\U0001F1E6-\U0001F1FF️‍]+"
)

_SLANG = {
    "lol": "haha",
    "lmao": "haha",
    "brb": "be right back",
    "idk": "I don't know",
    "imo": "in my opinion",
    "btw": "by the way",
    "omg": "oh my god",
    "pls": "please",
    "plz": "please",
    "thx": "thanks",
    "u": "you",
    "ur": "your",
    "r": "are",
    "gg": "good game",
}
_SLANG_RE = re.compile(r"\b(" + "|".join(map(re.escape, _SLANG)) + r")\b", re.IGNORECASE)


def clean(text: str) -> str:
    """Make Discord-style text speakable."""
    text = _URL_RE.sub(" link ", text)
    text = _CUSTOM_EMOJI_RE.sub(lambda m: " " + m.group(1).replace("_", " ") + " ", text)
    text = _MENTION_RE.sub(" ", text)
    text = _EMOJI_RE.sub(" ", text)
    text = _REPEAT_RE.sub(r"\1\1", text)  # "nooooo" → "noo", "!!!!" → "!!"
    text = _SLANG_RE.sub(lambda m: _SLANG[m.group(1).lower()], text)
    return _SPACE_RE.sub(" ", text).strip()
