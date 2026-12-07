# Discord TTS Bot

Speaks text in your voice channel. Built for Kenyan servers: each sentence is detected as Swahili or English and read with a matching voice. Uses Microsoft's Kenyan voices (edge) by default, with local Piper voices as a fallback.

| Component | Tech |
|-----------|------|
| Discord bot | Go — slash commands, embeds, `discordgo` + DAVE voice |
| Text-to-speech | Python gateway → edge-tts (Kenyan voices) with Piper fallback |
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
│   │   ├── prefs/            each user's /engine choice (JSON file)
│   │   ├── tts/              TTS gateway HTTP client
│   │   └── voice/            Opus playback + DAVE wait
│   ├── Dockerfile
│   └── go.mod
└── tts/
    ├── Dockerfile
    ├── server.py             Flask POST /tts → audio
    ├── engines.py            edge / piper
    └── textproc.py           clean-up + Swahili/English detection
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
3. **`/voice`** shows the engines and which are available

Slash commands appear immediately if `DISCORD_GUILD_ID` is set; otherwise global registration can take up to ~1 hour.

---

## Commands

| Command | Description |
|---------|-------------|
| `/say text:<message> [engine:] [lang:]` | Speak up to 500 characters in your current voice channel. `engine` applies to this message only; `lang` is auto / Swahili / English |
| `/engine [engine:]` | Choose your engine (edge, piper or server default). Saved across restarts. Without an option, shows your current choice |
| `/voice` | Show the server default, your engine and which engines are available |

Responses use embeds: yellow while speaking, green on success, red on errors (not in voice, queue full, etc.).

---

## Engines

| Engine | Voices (sw / en) | Cost | Notes |
|--------|------------------|------|-------|
| `edge` *(default)* | `sw-KE-RafikiNeural` / `en-KE-ChilembaNeural` | Free, no key | Uses Microsoft Edge's "Read Aloud" service. **Unofficial**: it can be rate-limited or blocked. If it fails or takes over 15 s (`EDGE_TIMEOUT`), the message is read with Piper instead and the reply says so |
| `piper` | `sw_CD-lanfrica-medium` / `en_US-ryan-high` | Free, offline | Runs locally in the `tts` container. No fallback |

Which engine a message uses: `/say engine:` if given → the user's `/engine` choice → `TTS_ENGINE` from `.env`.

How language routing works: text is cleaned (links, mentions, emoji, chat slang), split into sentences, and each sentence is classified as Swahili or English from common words. Unclear sentences use `TTS_DEFAULT_LANG` (Swahili). Force a language with `/say lang:`.

More Piper voices: [rhasspy/piper-voices](https://huggingface.co/rhasspy/piper-voices)

---

## Makefile

```bash
make up          # build and start
make logs        # follow logs
make restart     # restart bot only
make down        # stop
```
