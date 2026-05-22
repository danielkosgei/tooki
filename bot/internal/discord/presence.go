package discord

import (
	"log"
	"strings"

	"github.com/bwmarrin/discordgo"
)

// setPresence updates the bot's status (listening / streaming / watching rebel).
func (b *Bot) setPresence(s *discordgo.Session) {
	name := b.cfg.PresenceListenName
	if name == "" {
		name = "rebel"
	}

	usd := discordgo.UpdateStatusData{Status: string(discordgo.StatusIdle)}

	switch strings.ToLower(b.cfg.PresenceMode) {
	case "streaming":
		url := b.cfg.PresenceStreamURL
		usd.Activities = []*discordgo.Activity{
			{
				Type: discordgo.ActivityTypeStreaming,
				Name: name,
				URL:  url,
			},
		}
	case "watching":
		usd.Activities = []*discordgo.Activity{
			{
				Type: discordgo.ActivityTypeWatching,
				Name: name,
			},
		}
	case "playing":
		usd.Activities = []*discordgo.Activity{
			{
				Type: discordgo.ActivityTypeGame,
				Name: name,
			},
		}
	default: // listening
		usd.Activities = []*discordgo.Activity{
			{
				Type: discordgo.ActivityTypeListening,
				Name: name,
			},
		}
	}

	if err := s.UpdateStatusComplex(usd); err != nil {
		log.Printf("set presence: %v", err)
		return
	}

	log.Printf("presence: idle, %s %q (user %s)", b.cfg.PresenceMode, name, b.cfg.PresenceListenUserID)
}
