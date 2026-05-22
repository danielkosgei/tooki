# Discord TTS Bot

Speaks text in your voice channel using local Piper TTS. Built for Kenyan servers (Swahili voice by default).

| Component | Tech |
|-----------|------|
| Discord bot | Go — slash commands, embeds, `discordgo` + DAVE voice |
| Text-to-speech | Piper (`sw_CD-lanfrica-medium`) |
| Audio pipeline | ffmpeg → Opus → Discord voice |
| Infrastructure | Docker Compose |

---

## Project layout

```
tooki/
├── .env.example
├── compose.yaml
├── Makefile
├── bot/
│   ├── cmd/bot/              entry point
│   ├── internal/
│   │   ├── config/           env configuration
│   │   ├── discord/          bot, slash commands, voice queue
│   │   ├── embeds/           Discord embed builders
│   │   ├── tts/              Piper HTTP client
│   │   └── voice/            Opus playback + DAVE wait
│   ├── Dockerfile
│   └── go.mod
└── tts/
    ├── Dockerfile
    └── server.py             Flask POST /tts → WAV
```

---

## Quick start

### 1. Create a Discord bot

1. [Discord Developer Portal](https://discord.com/developers/applications) → **New Application**
2. **Bot** → **Reset Token** → copy into `.env`
3. **OAuth2 → URL Generator**
   - Scopes: `bot`, **`applications.commands`**
   - Bot permissions: `Connect`, `Speak`, `Send Messages`
4. Invite the bot to your server with that URL

### 2. Configure

```bash
cp .env.example .env
# DISCORD_TOKEN=...
# Optional: DISCORD_GUILD_ID=... for instant slash command updates
```

### 3. Start

```bash
make up
```

### 4. Use

1. Join a **voice channel**
2. Run **`/say`** with your text (e.g. `Habari rafiki`)
3. **`/voice`** shows the active Piper model

Slash commands appear immediately if `DISCORD_GUILD_ID` is set; otherwise global registration can take up to ~1 hour.

---

## Commands

| Command | Description |
|---------|-------------|
| `/say text:<message>` | Speak up to 500 characters in your current voice channel |
| `/voice` | Show configured TTS voice and usage help |

Responses use embeds: yellow while speaking, green on success, red on errors (not in voice, queue full, etc.).

---

## Changing the voice

Set `TTS_VOICE` in `.env` (models must be in `tts/Dockerfile`):

| Voice | Language |
|-------|----------|
| `sw_CD-lanfrica-medium` | Swahili *(default)* |
| `en_US-ryan-high` | English |

More Piper voices: [rhasspy/piper-voices](https://huggingface.co/rhasspy/piper-voices)

---

## Makefile

```bash
make up          # build and start
make logs        # follow logs
make restart     # restart bot only
make down        # stop
```
