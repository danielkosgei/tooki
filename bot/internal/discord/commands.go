package discord

import (
	"github.com/bwmarrin/discordgo"
)

func intPtr(v int) *int { return &v }

// commandDefinitions returns slash commands registered on startup.
func commandDefinitions() []*discordgo.ApplicationCommand {
	return []*discordgo.ApplicationCommand{
		{
			Name:        "say",
			Description: "Speak text aloud in your current voice channel",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        "text",
					Description: "What the bot should say",
					Required:    true,
					MinLength:   intPtr(1),
					MaxLength:   500,
				},
			},
		},
		{
			Name:        "voice",
			Description: "Show which TTS voice model is configured",
		},
	}
}
