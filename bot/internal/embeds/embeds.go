package embeds

import "github.com/bwmarrin/discordgo"

const (
	colorSuccess = 0x57F287
	colorError   = 0xED4245
	colorInfo    = 0x5865F2
	colorPending = 0xFEE75C
)

// Speaking returns a deferred-reply embed while TTS is in progress.
func Speaking(text string) *discordgo.MessageEmbed {
	return &discordgo.MessageEmbed{
		Color:       colorPending,
		Title:       "Speaking…",
		Description: truncate(text, 2000),
		Footer:      &discordgo.MessageEmbedFooter{Text: "Join a voice channel first if you hear nothing"},
	}
}

// Spoke returns a success embed after audio was played.
func Spoke(text, voiceChannelID string) *discordgo.MessageEmbed {
	return &discordgo.MessageEmbed{
		Color: colorSuccess,
		Title: "Spoke in voice",
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Text", Value: truncate(text, 1024), Inline: false},
			{Name: "Voice channel", Value: channelMention(voiceChannelID), Inline: true},
		},
	}
}

// Error returns a user-facing error embed.
func Error(title, detail string) *discordgo.MessageEmbed {
	return &discordgo.MessageEmbed{
		Color:       colorError,
		Title:       title,
		Description: truncate(detail, 4096),
	}
}

// VoiceInfo returns embed for the /voice command.
func VoiceInfo(voice, ttsURL string) *discordgo.MessageEmbed {
	return &discordgo.MessageEmbed{
		Color:       colorInfo,
		Title:       "TTS voice",
		Description: "This server uses Piper for local text-to-speech.",
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Model", Value: "`" + voice + "`", Inline: true},
			{Name: "Service", Value: ttsURL, Inline: true},
			{Name: "How to use", Value: "Use **`/say`** with your text while you are in a voice channel.", Inline: false},
		},
	}
}

func channelMention(id string) string {
	if id == "" {
		return "—"
	}
	return "<#" + id + ">"
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-1] + "…"
}
