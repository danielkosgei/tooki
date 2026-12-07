package discord

import (
	"context"
	"fmt"
	"log"
	"sync"

	"github.com/bwmarrin/discordgo"

	"github.com/danielkosgei/tooki/internal/config"
	"github.com/danielkosgei/tooki/internal/prefs"
	"github.com/danielkosgei/tooki/internal/tts"
)

// Bot is the Discord TTS bot.
type Bot struct {
	cfg     config.Config
	session *discordgo.Session
	tts     *tts.Client
	prefs   *prefs.Store

	mu     sync.Mutex
	guilds map[string]*guildState
}

// New creates a bot and wires handlers. Call Start after New.
func New(cfg config.Config) (*Bot, error) {
	dg, err := discordgo.New("Bot " + cfg.Token)
	if err != nil {
		return nil, fmt.Errorf("discord session: %w", err)
	}

	store, err := prefs.Load(cfg.Prefs)
	if err != nil {
		return nil, err
	}

	b := &Bot{
		cfg:     cfg,
		session: dg,
		tts:     tts.New(cfg.TTSURL, cfg.Engine),
		prefs:   store,
		guilds:  make(map[string]*guildState),
	}

	dg.AddHandler(b.onReady)
	dg.AddHandler(b.onInteraction)
	dg.AddHandler(b.onMessage)
	// Message Content is a privileged intent: enable it for the bot in the
	// Discord Developer Portal, or the gateway connection is refused.
	dg.Identify.Intents = discordgo.IntentsGuilds |
		discordgo.IntentsGuildVoiceStates |
		discordgo.IntentsGuildMessages |
		discordgo.IntentsMessageContent

	return b, nil
}

func (b *Bot) onReady(s *discordgo.Session, r *discordgo.Ready) {
	log.Printf("connected as %s#%s", r.User.Username, r.User.Discriminator)

	b.setPresence(s)

	if err := b.registerCommands(); err != nil {
		log.Printf("slash command registration failed: %v", err)
	}
}

// Start opens the gateway connection.
func (b *Bot) Start() error {
	return b.session.Open()
}

// Stop disconnects voice sessions and closes the gateway.
func (b *Bot) Stop() {
	b.mu.Lock()
	defer b.mu.Unlock()

	for _, gs := range b.guilds {
		gs.mu.Lock()
		if gs.vc != nil {
			_ = gs.vc.Disconnect(context.Background())
			gs.vc = nil
		}
		gs.mu.Unlock()
	}

	if err := b.session.Close(); err != nil {
		log.Printf("session close: %v", err)
	}
}
