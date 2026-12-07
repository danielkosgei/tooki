# Discord TTS Bot

Speaks text in your voice channel. Built for Kenyan servers: each sentence is detected as Swahili or English and read with a matching voice. Uses Microsoft's Kenyan voices (edge) by default, with local Piper voices as a fallback.

| Component | Tech |
|-----------|------|
| Discord bot | Go: slash commands, embeds, `discordgo` + DAVE voice |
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
├── .github/workflows/ci.yml
├── bot/
│   ├── cmd/bot/              entry point
│   ├── internal/
│   │   ├── config/           env configuration
│   │   ├── discord/          bot, slash commands, voice queue
│   │   ├── embeds/           Discord embed builders
│   │   ├── prefs/            each user's engine, voice and /enroll (JSON file)
│   │   ├── speech/           mentions, names, attachments → what to say
│   │   ├── tts/              TTS gateway HTTP client
│   │   └── voice/            Opus playback + DAVE wait
│   ├── Dockerfile
│   └── go.mod
└── tts/
    ├── Dockerfile
    ├── server.py             Flask POST /tts → audio
    ├── engines.py            edge / piper
    ├── textproc.py           emoji, GIFs, links, names, Swahili/English detection
    ├── lexicon.json          pronunciations, slang, emoji words (editable)
    └── test_textproc.py
```

---

## Quick start

### 1. Create a Discord bot

1. [Discord Developer Portal](https://discord.com/developers/applications) → **New Application**
2. **Bot** → **Reset Token** → copy into `.env`
3. **Bot** → **Privileged Gateway Intents** → turn on **Message Content Intent** (needed for `/enroll`; without it the bot cannot connect)
4. **OAuth2 → URL Generator**
   - Scopes: `bot`, **`applications.commands`**
   - Bot permissions: `View Channels`, `Connect`, `Speak`, `Send Messages`, `Read Message History`, `Add Reactions`
5. Invite the bot to your server with that URL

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
3. Or run **`/enroll`** once, then just type in the voice channel's chat
4. **`/voice`** shows the engines and which are available

Once it joins, the bot stays in the voice channel. It only moves when someone speaks from a different channel in the same server.

Slash commands appear immediately if `DISCORD_GUILD_ID` is set; otherwise global registration can take up to ~1 hour.

---

## Commands

| Command | Description |
|---------|-------------|
| `/say text:<message> [engine:] [lang:]` | Speak up to 500 characters in your current voice channel. `engine` applies to this message only; `lang` is auto / Swahili / English |
| `/enroll` | Read what you type in a voice channel's chat aloud, without `/say`, while you are connected to that voice channel. Saved across restarts |
| `/unenroll` | Stop reading your chat messages aloud |
| `/voice [voice:]` | Pick a male (Rafiki / Chilemba) or female (Zuri / Asilia) voice, or the server default. Without an option, shows your settings and which engines are up |
| `/engine [engine:]` | Choose your engine (edge, piper or server default). Without an option, shows your current choice |
| `/skip` | Stop the message being read right now |
| `/leave` | Clear the queue and make the bot leave the voice channel. It joins again when someone speaks |

Chat messages read through `/enroll` get no reply; a ⚠️ reaction means one could not be spoken, ⏳ means the queue was full.

Responses use embeds: yellow while speaking, green on success, red on errors (not in voice, queue full, etc.).

---

## What it reads, and how

- **Who is talking:** "Danny said, ..." (or "Danny amesema, ..." in Swahili). The name is said again only when someone else speaks or after 2 minutes of quiet. Replies always say both names: "Danny replied to Brian, ...".
- **Mentions:** `@user` reads their server nickname, `@role` the role name, `#channel` the channel name, `@everyone` / `@here` as "everyone" / "kila mtu".
- **Emoji:** common emoji are read as words in the sentence's language (🔥 "fire" / "moto", 😂 "haha"); repeats are said once; other emoji use their name. Custom server emoji use their name, with known Twitch-style emotes (KEKW, Sadge, Pog...) mapped to words.
- **GIFs and links:** a Tenor or Giphy GIF is read from its title ("Danny sent a GIF of cat dancing"); links say which site they are ("a YouTube link").
- **Files and stickers:** "sent an image", "sent 2 videos", "sent a voice message", "sent a wave sticker".
- **Discord formatting:** bold/italic/quotes are read as plain text; spoilers are not read out ("a spoiler"); code blocks are skipped ("a code block"); timestamps are read as dates.
- **Chat style:** "nooooo" becomes "noo", "hahahaha" and "lmaooo" become "haha", and slang like `gg`, `idk`, `brb`, `ngl`, `xawa` is expanded.

### Pronunciation list

[`tts/lexicon.json`](tts/lexicon.json) holds slang, gaming terms, emoji words and how to say names. It is mounted into the TTS container, so edit it and save; the next message uses the new version, no rebuild needed.

```json
"names": { "Wanjiku": "Wan-jee-koo", "xX_Sniper_Xx": "Sniper" },
"words": { "gg": "good game" }
```

---

## Engines

| Engine | Voices (sw / en) | Cost | Notes |
|--------|------------------|------|-------|
| `edge` *(default)* | male `sw-KE-RafikiNeural` / `en-KE-ChilembaNeural`, female `sw-KE-ZuriNeural` / `en-KE-AsiliaNeural` | Free, no key | Uses Microsoft Edge's "Read Aloud" service. **Unofficial**: it can be rate-limited or blocked. If it fails or takes over 15 s (`EDGE_TIMEOUT`), the message is read with Piper instead and the reply says so |
| `piper` | `sw_CD-lanfrica-medium` / `en_US-ryan-high` | Free, offline | Runs locally in the `tts` container. One voice per language, so `/voice` does not change it. No fallback |

Which engine a message uses: `/say engine:` if given → the user's `/engine` choice → `TTS_ENGINE` from `.env`.

How language routing works: each sentence is classified as Swahili or English from common words and read with that language's voice. Unclear sentences use `TTS_DEFAULT_LANG` (Swahili). Force a language with `/say lang:`.

More Piper voices: [rhasspy/piper-voices](https://huggingface.co/rhasspy/piper-voices)

---

## Checks

GitHub Actions ([`.github/workflows/ci.yml`](.github/workflows/ci.yml)) runs on every pull request and push to `master`: `gofmt`, `go vet` and Go tests for the bot, Python tests and a `lexicon.json` check for the TTS service, and a build of both Docker images. Locally:

```bash
cd bot && go test ./...
cd tts && python -m unittest discover -s .
```

---

## Makefile

```bash
make up          # build and start
make logs        # follow logs
make restart     # restart bot only
make down        # stop
```
