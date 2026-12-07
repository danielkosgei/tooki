"""
TTS engines. Each engine turns a list of language-tagged segments into one
audio clip and returns (bytes, mimetype). `voice` is "male" or "female". The bot pipes whatever it gets
through ffmpeg, so WAV and MP3 are both fine.

  edge   Microsoft Edge "Read Aloud" Kenyan voices  (free, unofficial, online)
  piper  local Piper voices, one per language       (free, offline)
"""

import asyncio
import io
import logging
import os
import wave

import numpy as np

from textproc import EN, SW, Segment, merge

MALE = "male"
FEMALE = "female"
VOICES = (MALE, FEMALE)

log = logging.getLogger(__name__)


class EngineError(Exception):
    """A problem the caller should see (bad config, upstream failure)."""


# ── WAV helpers ───────────────────────────────────────────────────────────────


def _read_wav(data: bytes) -> tuple[np.ndarray, int]:
    """Decode 16-bit WAV bytes into a mono int16 array and its sample rate."""
    with wave.open(io.BytesIO(data), "rb") as w:
        rate, channels = w.getframerate(), w.getnchannels()
        if w.getsampwidth() != 2:
            raise EngineError("expected 16-bit WAV")
        pcm = np.frombuffer(w.readframes(w.getnframes()), dtype=np.int16)
    if channels > 1:
        pcm = pcm.reshape(-1, channels).mean(axis=1).astype(np.int16)
    return pcm, rate


def _resample(pcm: np.ndarray, src: int, dst: int) -> np.ndarray:
    if src == dst or len(pcm) == 0:
        return pcm
    n = int(round(len(pcm) * dst / src))
    x = np.linspace(0, len(pcm) - 1, n)
    return np.interp(x, np.arange(len(pcm)), pcm).astype(np.int16)


def concat_wavs(clips: list[bytes], gap_ms: int = 120) -> bytes:
    """Join WAV clips (any rates) into one mono WAV with a short pause between."""
    decoded = [_read_wav(c) for c in clips]
    rate = max(r for _, r in decoded)
    gap = np.zeros(int(rate * gap_ms / 1000), dtype=np.int16)

    parts: list[np.ndarray] = []
    for i, (pcm, r) in enumerate(decoded):
        if i:
            parts.append(gap)
        parts.append(_resample(pcm, r, rate))

    buf = io.BytesIO()
    with wave.open(buf, "wb") as w:
        w.setnchannels(1)
        w.setsampwidth(2)
        w.setframerate(rate)
        w.writeframes(np.concatenate(parts).tobytes())
    return buf.getvalue()


# ── Piper ─────────────────────────────────────────────────────────────────────


class PiperEngine:
    name = "piper"

    def __init__(self) -> None:
        self.models_dir = os.environ.get("MODELS_DIR", "/models")
        self.voices = {
            SW: os.environ.get("PIPER_VOICE_SW", "sw_CD-lanfrica-medium"),
            EN: os.environ.get("PIPER_VOICE_EN", "en_US-ryan-high"),
        }
        self._loaded: dict = {}

    def available(self) -> tuple[bool, str]:
        missing = [v for v in self.voices.values() if not os.path.exists(self._path(v))]
        if missing:
            return False, "missing models: " + ", ".join(missing)
        return True, "sw=%s en=%s" % (self.voices[SW], self.voices[EN])

    def _path(self, name: str) -> str:
        return os.path.join(self.models_dir, f"{name}.onnx")

    def _voice(self, name: str):
        if name not in self._loaded:
            from piper.voice import PiperVoice

            if not os.path.exists(self._path(name)):
                raise EngineError(f"Piper model not found: {name}")
            log.info("Loading Piper voice %s", name)
            self._loaded[name] = PiperVoice.load(self._path(name))
        return self._loaded[name]

    def warm_up(self) -> None:
        for name in self.voices.values():
            try:
                self._voice(name)
            except Exception as exc:  # noqa: BLE001: warm-up is best effort
                log.warning("Could not pre-load Piper voice %s: %s", name, exc)

    def synthesize(self, segments: list[Segment], voice: str = "") -> tuple[bytes, str]:
        # Piper has one voice per language here, so `voice` is ignored.
        clips = []
        for seg in merge(segments):
            buf = io.BytesIO()
            with wave.open(buf, "wb") as w:
                self._voice(self.voices[seg.lang]).synthesize_wav(seg.text, w)
            clips.append(buf.getvalue())
        return concat_wavs(clips), "audio/wav"


# ── Edge (unofficial) ─────────────────────────────────────────────────────────


class EdgeEngine:
    """
    Uses the edge-tts library, which talks to the service behind Microsoft
    Edge's "Read Aloud" button. No key and no cost, but it is not an official
    API: Microsoft can rate-limit or block it at any time.
    """

    name = "edge"

    def __init__(self) -> None:
        self.voices = {
            MALE: {
                SW: os.environ.get("EDGE_VOICE_SW_MALE", "sw-KE-RafikiNeural"),
                EN: os.environ.get("EDGE_VOICE_EN_MALE", "en-KE-ChilembaNeural"),
            },
            FEMALE: {
                SW: os.environ.get("EDGE_VOICE_SW_FEMALE", "sw-KE-ZuriNeural"),
                EN: os.environ.get("EDGE_VOICE_EN_FEMALE", "en-KE-AsiliaNeural"),
            },
        }
        self.default_voice = os.environ.get("DEFAULT_VOICE", MALE)
        self.rate = os.environ.get("EDGE_RATE", "+0%")
        # Give up quickly so the Piper fallback kicks in instead of a long wait.
        self.timeout = float(os.environ.get("EDGE_TIMEOUT", "15"))

    def available(self) -> tuple[bool, str]:
        m, f = self.voices[MALE], self.voices[FEMALE]
        return True, "male %s / %s, female %s / %s" % (m[SW], m[EN], f[SW], f[EN])

    async def _one(self, text: str, voice: str) -> bytes:
        import edge_tts

        out = bytearray()
        async for chunk in edge_tts.Communicate(text, voice, rate=self.rate).stream():
            if chunk["type"] == "audio":
                out += chunk["data"]
        return bytes(out)

    async def _all(self, segments: list[Segment], voice: str) -> list[bytes]:
        voices = self.voices.get(voice) or self.voices.get(self.default_voice) or self.voices[MALE]
        jobs = asyncio.gather(*(self._one(s.text, voices[s.lang]) for s in segments))
        return await asyncio.wait_for(jobs, timeout=self.timeout)

    def synthesize(self, segments: list[Segment], voice: str = "") -> tuple[bytes, str]:
        try:
            clips = asyncio.run(self._all(merge(segments), voice))
        except TimeoutError as exc:
            raise EngineError(f"edge-tts timed out after {self.timeout:g}s") from exc
        except Exception as exc:  # noqa: BLE001: surface any upstream failure
            raise EngineError(f"edge-tts failed: {exc!r}") from exc
        if not all(clips):
            raise EngineError("edge-tts returned no audio")
        # MP3 frames can simply be appended; ffmpeg decodes the result as one stream.
        return b"".join(clips), "audio/mpeg"


ENGINES = {e.name: e for e in (EdgeEngine(), PiperEngine())}
