package discord

import (
	"github.com/bwmarrin/discordgo"
)

func intPtr(v int) *int { return &v }

// engineChoices are the engines users can pick. Edge falls back to Piper.
var engineChoices = []*discordgo.ApplicationCommandOptionChoice{
	{Name: "Edge: Kenyan voices (falls back to Piper)", Value: "edge"},
	{Name: "Piper: local voices", Value: "piper"},
}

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
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        "engine",
					Description: "Engine for this message only (default: your /engine choice)",
					Choices:     engineChoices,
				},
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        "lang",
					Description: "Language (default: detect per sentence)",
					Choices: []*discordgo.ApplicationCommandOptionChoice{
						{Name: "Auto-detect", Value: "auto"},
						{Name: "Swahili", Value: "sw"},
						{Name: "English", Value: "en"},
					},
				},
			},
		},
		{
			Name:        "engine",
			Description: "Choose the TTS engine used for your messages",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        "engine",
					Description: "Leave empty to see your current choice",
					Choices: append(append([]*discordgo.ApplicationCommandOptionChoice{}, engineChoices...),
						&discordgo.ApplicationCommandOptionChoice{Name: "Server default", Value: "default"}),
				},
			},
		},
		{
			Name:        "voice",
			Description: "Choose a male or female voice, or see the engines and your settings",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        "voice",
					Description: "Leave empty to see your current settings",
					Choices: []*discordgo.ApplicationCommandOptionChoice{
						{Name: "Male (Rafiki / Chilemba)", Value: "male"},
						{Name: "Female (Zuri / Asilia)", Value: "female"},
						{Name: "Server default", Value: "default"},
					},
				},
			},
		},
		{
			Name:        "enroll",
			Description: "Read what you type in your voice channel's chat aloud, no /say needed",
		},
		{
			Name:        "unenroll",
			Description: "Stop reading your voice channel chat messages aloud",
		},
		{
			Name:        "skip",
			Description: "Stop the message being read right now",
		},
		{
			Name:        "leave",
			Description: "Clear the queue and make the bot leave the voice channel",
		},
	}
}
