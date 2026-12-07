package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/danielkosgei/tooki/internal/config"
	"github.com/danielkosgei/tooki/internal/discord"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	bot, err := discord.New(cfg)
	if err != nil {
		log.Fatalf("bot: %v", err)
	}

	if err := bot.Start(); err != nil {
		log.Fatalf("start: %v", err)
	}
	defer bot.Stop()

	scope := "global"
	if cfg.GuildID != "" {
		scope = "guild " + cfg.GuildID
	}
	log.Printf("TTS bot online | commands=/say,/voice | engine=%s | tts=%s | scope=%s",
		cfg.Engine, cfg.TTSURL, scope)

	sc := make(chan os.Signal, 1)
	signal.Notify(sc, syscall.SIGINT, syscall.SIGTERM)
	<-sc

	log.Println("shutting down…")
}
