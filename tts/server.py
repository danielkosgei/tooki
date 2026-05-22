"""
Lightweight Flask wrapper around Piper TTS.

Routes
------
GET  /health  →  JSON status + loaded voices
POST /tts     →  JSON { "text": "...", "voice": "en_US-ryan-high" }
              ←  audio/wav
"""

import io
import logging
import os
import wave

from flask import Flask, jsonify, request, send_file
from piper.voice import PiperVoice

# ── Logging ───────────────────────────────────────────────────────────────────

logging.basicConfig(
    level=logging.INFO,
    format="%(asctime)s [tts] %(levelname)s  %(message)s",
    datefmt="%H:%M:%S",
)
log = logging.getLogger(__name__)

# ── Config ────────────────────────────────────────────────────────────────────

MODELS_DIR = os.environ.get("MODELS_DIR", "/models")
DEFAULT_VOICE = os.environ.get("DEFAULT_VOICE", "en_US-ryan-high")

# ── Voice cache ───────────────────────────────────────────────────────────────

_voices: dict[str, PiperVoice] = {}


def get_voice(name: str) -> PiperVoice:
    """Return a cached PiperVoice, loading from disk on first use."""
    if name not in _voices:
        path = os.path.join(MODELS_DIR, f"{name}.onnx")
        if not os.path.exists(path):
            raise FileNotFoundError(f"Model not found: {path}")
        log.info("Loading voice model: %s", name)
        _voices[name] = PiperVoice.load(path)
        log.info("Voice ready: %s", name)
    return _voices[name]


# ── Flask app ─────────────────────────────────────────────────────────────────

app = Flask(__name__)


@app.get("/health")
def health():
    return jsonify({"status": "ok", "loaded_voices": list(_voices.keys())})


@app.post("/tts")
def tts():
    data = request.get_json(force=True, silent=True) or {}

    text: str = (data.get("text") or "").strip()
    if not text:
        return jsonify({"error": "Missing or empty 'text'"}), 400

    voice_name: str = data.get("voice") or DEFAULT_VOICE

    # Load voice (cached after first call)
    try:
        voice = get_voice(voice_name)
    except FileNotFoundError as exc:
        return jsonify({"error": str(exc)}), 404
    except Exception as exc:
        log.exception("Failed to load voice %s", voice_name)
        return jsonify({"error": f"Voice load error: {exc}"}), 500

    # Synthesise to an in-memory WAV buffer (piper-tts 1.4+ API).
    try:
        buf = io.BytesIO()
        with wave.open(buf, "wb") as wav:
            voice.synthesize_wav(text, wav)
        buf.seek(0)
    except Exception as exc:
        log.exception("Synthesis failed")
        return jsonify({"error": f"Synthesis error: {exc}"}), 500

    log.info("Synthesised %d chars with voice '%s'", len(text), voice_name)
    return send_file(buf, mimetype="audio/wav", as_attachment=False)


# ── Startup ───────────────────────────────────────────────────────────────────

if __name__ == "__main__":
    # Pre-load the default voice so the first bot message has no warm-up delay
    try:
        get_voice(DEFAULT_VOICE)
    except Exception as exc:
        log.warning("Could not pre-load default voice '%s': %s", DEFAULT_VOICE, exc)

    app.run(host="0.0.0.0", port=8000, threaded=True)
