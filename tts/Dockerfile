# TTS gateway: edge-tts (default, online) with local Piper voices as fallback
# The voice model (~60 MB) is downloaded at build time and baked into the
# image so startup is instant on every subsequent `docker compose up`.

FROM python:3.11-slim

# curl is needed only during the build stage to download the voice model
RUN apt-get update && apt-get install -y --no-install-recommends \
    curl \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app

# Install Python dependencies
COPY requirements.txt ./
RUN pip install --no-cache-dir -r requirements.txt

# ── Download voice model ───────────────────────────────────────────────────────
# Piper voices are hosted on HuggingFace. We pin to the v1.0.0 tag for
# reproducibility. Each voice needs both the .onnx weights and the .onnx.json
# config (sample rate, phoneme map, etc.).
#
# To add more voices, copy a download block and change the ARGs.
# Swahili (Lanfrica, medium): best Piper match for Kenyan servers.
ARG VOICE=sw_CD-lanfrica-medium
ARG HF_BASE=https://huggingface.co/rhasspy/piper-voices/resolve/v1.0.0/sw/sw_CD/lanfrica/medium

RUN mkdir -p /models && \
    curl -fsSL -o /models/${VOICE}.onnx      "${HF_BASE}/${VOICE}.onnx"      && \
    curl -fsSL -o /models/${VOICE}.onnx.json "${HF_BASE}/${VOICE}.onnx.json"

# English voice, used for sentences detected as English
ARG VOICE_EN=en_US-ryan-high
ARG HF_BASE_EN=https://huggingface.co/rhasspy/piper-voices/resolve/v1.0.0/en/en_US/ryan/high

RUN curl -fsSL -o /models/${VOICE_EN}.onnx      "${HF_BASE_EN}/${VOICE_EN}.onnx"      && \
    curl -fsSL -o /models/${VOICE_EN}.onnx.json "${HF_BASE_EN}/${VOICE_EN}.onnx.json"

# ── Runtime config ────────────────────────────────────────────────────────────

ENV MODELS_DIR=/models

COPY textproc.py engines.py server.py lexicon.json ./

EXPOSE 8000

# Docker will poll /health to decide when the service is ready.
# The bot's depends_on condition: service_healthy waits for this.
HEALTHCHECK --interval=10s --timeout=5s --start-period=30s --retries=3 \
    CMD curl -f http://localhost:8000/health || exit 1

CMD ["python", "server.py"]
