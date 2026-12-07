package embeds

import (
	"fmt"
	"strings"

	"github.com/bwmarrin/discordgo"

	"github.com/danielkosgei/tooki/internal/tts"
)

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

// Spoke returns a success embed after audio was played. fallback is set when
// the chosen engine failed and another one was used.
func Spoke(text, voiceChannelID, engine, fallback string) *discordgo.MessageEmbed {
	engineValue := "`" + engine + "`"
	if fallback != "" {
		engineValue += " (edge unavailable)"
	}
	return &discordgo.MessageEmbed{
		Color: colorSuccess,
		Title: "Spoke in voice",
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Text", Value: truncate(text, 1024), Inline: false},
			{Name: "Voice channel", Value: channelMention(voiceChannelID), Inline: true},
			{Name: "Engine", Value: engineValue, Inline: true},
		},
	}
}

// EngineChoice shows a user's engine setting. changed is true right after /engine set it.
func EngineChoice(userEngine, defaultEngine string, changed bool) *discordgo.MessageEmbed {
	title := "Your TTS engine"
	if changed {
		title = "TTS engine saved"
	}
	current := "`" + defaultEngine + "` (server default)"
	if userEngine != "" {
		current = "`" + userEngine + "`"
	}
	return &discordgo.MessageEmbed{
		Color: colorInfo,
		Title: title,
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Using", Value: current, Inline: false},
			{Name: "Engines", Value: "**edge**: Kenyan Swahili and English voices; if it fails, Piper is used.\n" +
				"**piper**: local voices only.", Inline: false},
		},
		Footer: &discordgo.MessageEmbedFooter{Text: "Change it with /engine, or use /say engine: for one message"},
	}
}

// Enrollment confirms /enroll or /unenroll.
func Enrollment(enrolled bool, engine string) *discordgo.MessageEmbed {
	if !enrolled {
		return &discordgo.MessageEmbed{
			Color:       colorInfo,
			Title:       "Unenrolled",
			Description: "Your voice channel chat messages are no longer read aloud. `/say` still works.",
		}
	}
	return &discordgo.MessageEmbed{
		Color: colorSuccess,
		Title: "Enrolled",
		Description: "While you are in a voice channel, anything you type in **that voice channel's chat** " +
			"is read aloud. No `/say` needed.",
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Engine", Value: "`" + engine + "` (change with `/engine`)", Inline: true},
			{Name: "Stop", Value: "`/unenroll`", Inline: true},
		},
		Footer: &discordgo.MessageEmbedFooter{Text: "A warning reaction means a message could not be spoken"},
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

// Info is a plain informational embed.
func Info(title, detail string) *discordgo.MessageEmbed {
	return &discordgo.MessageEmbed{Color: colorInfo, Title: title, Description: detail}
}

// Skipped replaces the /say reply when the message was skipped or cleared.
func Skipped(text string) *discordgo.MessageEmbed {
	return &discordgo.MessageEmbed{
		Color:       colorInfo,
		Title:       "Skipped",
		Description: truncate(text, 2000),
	}
}

// VoiceSettings is what /voice shows about the user.
type VoiceSettings struct {
	DefaultEngine string
	UserEngine    string // "" = server default
	UserVoice     string // "" = server default
	Enrolled      bool
	Saved         bool // /voice just changed the voice
}

// VoiceInfo returns the embed for the /voice command.
// status may be nil if the TTS service could not be reached.
func VoiceInfo(v VoiceSettings, engines []string, status map[string]tts.EngineStatus) *discordgo.MessageEmbed {
	engine := "`" + v.DefaultEngine + "` (server default)"
	if v.UserEngine != "" {
		engine = "`" + v.UserEngine + "`"
	}
	voice := "server default"
	if v.UserVoice != "" {
		voice = "`" + v.UserVoice + "`"
	}
	enrolled := "no (`/enroll` to turn on)"
	if v.Enrolled {
		enrolled = "yes (`/unenroll` to turn off)"
	}
	title := "Your TTS settings"
	if v.Saved {
		title = "Voice saved"
	}

	var lines []string
	for _, name := range engines {
		st, ok := status[name]
		switch {
		case status == nil:
			lines = append(lines, fmt.Sprintf("❔ `%s`: TTS service unreachable", name))
		case !ok:
			lines = append(lines, fmt.Sprintf("❔ `%s`: unknown", name))
		case st.Available:
			lines = append(lines, fmt.Sprintf("✅ `%s`: %s", name, st.Detail))
		default:
			lines = append(lines, fmt.Sprintf("❌ `%s`: %s", name, st.Detail))
		}
	}

	return &discordgo.MessageEmbed{
		Color:       colorInfo,
		Title:       title,
		Description: "Swahili and English sentences are detected automatically and read with matching voices.",
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Engine", Value: engine, Inline: true},
			{Name: "Voice", Value: voice + " (edge only)", Inline: true},
			{Name: "Enrolled", Value: enrolled, Inline: true},
			{Name: "Engines", Value: truncate(strings.Join(lines, "\n"), 1024), Inline: false},
			{Name: "Commands", Value: "`/say`, `/enroll`, `/engine`, `/voice`, `/skip`, `/leave`", Inline: false},
		},
	}
}

func channelMention(id string) string {
	if id == "" {
		return "-"
	}
	return "<#" + id + ">"
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-1] + "…"
}
