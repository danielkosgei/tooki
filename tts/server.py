"""
TTS gateway: turns a Discord message into Swahili/English sentences (see
textproc.py) and hands them to an engine (see engines.py). If edge fails,
Piper is used instead.

Routes
------
GET  /health  →  JSON status + engine availability
POST /tts     →  JSON {
                   "text": "...",                      message text, mentions already named
                   "engine": "edge|piper",
                   "lang": "auto|sw|en",
                   "voice": "male|female",            edge only
                   "speaker": "Danny",                optional: adds "Danny said,"
                   "reply_to": "Brian",               optional: "Danny replied to Brian,"
                   "attachments": [{"kind": "image|gif|video|audio|voice|file|sticker",
                                    "name": "..."}]
                 }
              ←  audio (audio/mpeg from edge, audio/wav from piper)
                 X-TTS-Engine: the engine that actually produced the audio
                 X-TTS-Fallback: the reason, when edge failed and piper was used
"""

import io
import logging
import os
import time

from flask import Flask, jsonify, request, send_file

import textproc
from engines import ENGINES, VOICES, EngineError

# ── Logging ───────────────────────────────────────────────────────────────────

logging.basicConfig(
    level=logging.INFO,
    format="%(asctime)s [tts] %(levelname)s  %(message)s",
    datefmt="%H:%M:%S",
)
log = logging.getLogger(__name__)

# ── Config ────────────────────────────────────────────────────────────────────

DEFAULT_ENGINE = os.environ.get("DEFAULT_ENGINE", "edge")
# Engine to use when another one fails. Piper itself has no fallback.
FALLBACK = {"edge": "piper"}
DEFAULT_LANG = os.environ.get("DEFAULT_LANG", textproc.SW)  # used when detection is unsure

# ── Flask app ─────────────────────────────────────────────────────────────────

app = Flask(__name__)


@app.get("/health")
def health():
    engines = {}
    for name, engine in ENGINES.items():
        ok, detail = engine.available()
        engines[name] = {"available": ok, "detail": detail}
    return jsonify({"status": "ok", "default_engine": DEFAULT_ENGINE, "engines": engines})


@app.post("/tts")
def tts():
    data = request.get_json(force=True, silent=True) or {}

    engine_name = (data.get("engine") or DEFAULT_ENGINE).lower()
    engine = ENGINES.get(engine_name)
    if engine is None:
        return jsonify({"error": f"Unknown engine '{engine_name}'", "engines": list(ENGINES)}), 400

    lang = (data.get("lang") or "auto").lower()
    if lang not in ("auto", *textproc.LANGS):
        return jsonify({"error": f"Unknown lang '{lang}' (use auto, sw or en)"}), 400

    voice = (data.get("voice") or "").lower()
    if voice and voice not in VOICES:
        return jsonify({"error": f"Unknown voice '{voice}' (use male or female)"}), 400

    attachments = data.get("attachments") or []
    if not isinstance(attachments, list) or not all(isinstance(a, dict) for a in attachments):
        return jsonify({"error": "'attachments' must be a list of objects"}), 400

    segments = textproc.prepare(
        str(data.get("text") or ""),
        lang=lang,
        default=DEFAULT_LANG,
        speaker=str(data.get("speaker") or ""),
        reply_to=str(data.get("reply_to") or ""),
        attachments=attachments,
    )
    if not segments:
        return jsonify({"error": "Nothing speakable in the message"}), 400
    spoken = " ".join(s.text for s in segments)

    started = time.monotonic()
    fallback_reason = ""
    try:
        audio, mimetype = engine.synthesize(segments, voice)
    except Exception as exc:  # noqa: BLE001
        backup = FALLBACK.get(engine_name)
        if backup is None:
            log.exception("Synthesis failed (%s)", engine_name)
            status = 502 if isinstance(exc, EngineError) else 500
            return jsonify({"error": f"{engine_name}: {exc}"}), status

        fallback_reason = str(exc)
        log.warning("%s failed (%s), falling back to %s", engine_name, exc, backup)
        engine_name = backup
        try:
            audio, mimetype = ENGINES[backup].synthesize(segments, voice)
        except Exception as exc2:  # noqa: BLE001
            log.exception("Fallback synthesis failed (%s)", backup)
            return jsonify({"error": f"{fallback_reason}; {backup} also failed: {exc2}"}), 500

    log.info(
        "%s: %r langs=%s, %.2fs",
        engine_name,
        spoken[:120],
        "+".join(s.lang for s in segments),
        time.monotonic() - started,
    )
    resp = send_file(io.BytesIO(audio), mimetype=mimetype, as_attachment=False)
    resp.headers["X-TTS-Engine"] = engine_name
    resp.headers["X-TTS-Langs"] = ",".join(s.lang for s in segments)
    if fallback_reason:
        # Header values must be one line of plain ASCII.
        reason = " ".join(fallback_reason.split())[:200]
        resp.headers["X-TTS-Fallback"] = reason.encode("ascii", "replace").decode()
    return resp


# ── Startup ───────────────────────────────────────────────────────────────────

if __name__ == "__main__":
    # Pre-load Piper voices so the first message has no warm-up delay.
    ENGINES["piper"].warm_up()
    app.run(host="0.0.0.0", port=8000, threaded=True)
