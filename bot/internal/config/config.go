package config

import (
	"fmt"
	"os"
)

// Config holds runtime settings loaded from the environment.
type Config struct {
	Token   string
	TTSURL  string
	Engine  string // default TTS engine: edge | piper
	Prefs   string // JSON file holding each user's /engine choice
	GuildID string // optional: register slash commands to this guild for instant updates

	// Bot presence for rebel (user ID is reference only — Discord shows name + mode).
	PresenceListenUserID string
	PresenceListenName   string
	PresenceMode         string // listening | streaming | watching | playing
	PresenceStreamURL    string // required for streaming (Twitch or YouTube URL)
}

// Load reads configuration from the environment.
func Load() (Config, error) {
	token := os.Getenv("DISCORD_TOKEN")
	if token == "" {
		return Config{}, fmt.Errorf("DISCORD_TOKEN is required")
	}

	return Config{
		Token:                token,
		TTSURL:               envOr("TTS_URL", "http://tts:8000"),
		Engine:               envOr("TTS_ENGINE", "edge"),
		Prefs:                envOr("PREFS_PATH", "/data/prefs.json"),
		GuildID:              os.Getenv("DISCORD_GUILD_ID"),
		PresenceListenUserID: envOr("PRESENCE_LISTEN_USER_ID", "744165739740790867"),
		PresenceListenName:   envOr("PRESENCE_LISTEN_NAME", "rebel"),
		PresenceMode:         envOr("PRESENCE_MODE", "streaming"),
		PresenceStreamURL:    envOr("PRESENCE_STREAM_URL", "https://www.twitch.tv/rebelgamingke"),
	}, nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
