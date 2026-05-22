.PHONY: up down build logs restart bot-logs tts-logs

# Start everything (builds first if images are missing)
up:
	docker compose up --build -d

# Stop and remove containers
down:
	docker compose down

# Rebuild images without cache
build:
	docker compose build --no-cache

# Tail logs from both services
logs:
	docker compose logs -f

# Tail logs from the bot only
bot-logs:
	docker compose logs -f bot

# Tail logs from the TTS service only
tts-logs:
	docker compose logs -f tts

# Restart just the bot (fast — skips TTS rebuild)
restart:
	docker compose restart bot
