// Package speech turns Discord messages into what the TTS service needs:
// mentions replaced by names, and attachments and stickers described by kind.
// Emoji, links, GIF links and markdown are handled by the TTS service.
package speech

import (
	"regexp"
	"strings"

	"github.com/bwmarrin/discordgo"
)

// Attachment is one non-text part of a message, e.g. {Kind: "image"}.
type Attachment struct {
	Kind string `json:"kind"`           // image | gif | video | audio | voice | file | sticker
	Name string `json:"name,omitempty"` // sticker name
}

// Lookup finds names for IDs. Return "" when unknown.
type Lookup interface {
	MemberName(guildID, userID string) string
	RoleName(guildID, roleID string) string
	ChannelName(channelID string) string
}

var mentionRE = regexp.MustCompile(`<(@!?|@&|#)(\d+)>`)

// ResolveMentions replaces <@user>, <@&role> and <#channel> with names.
// Unknown mentions are left as they are; the TTS service drops them.
func ResolveMentions(text, guildID string, l Lookup) string {
	return mentionRE.ReplaceAllStringFunc(text, func(m string) string {
		parts := mentionRE.FindStringSubmatch(m)
		var name string
		switch parts[1] {
		case "@", "@!":
			name = l.MemberName(guildID, parts[2])
		case "@&":
			name = l.RoleName(guildID, parts[2])
		case "#":
			name = l.ChannelName(parts[2])
		}
		if name == "" {
			return m
		}
		return name
	})
}

// DisplayName is the name people see: server nickname, then global display
// name, then username.
func DisplayName(member *discordgo.Member, user *discordgo.User) string {
	if member != nil && member.Nick != "" {
		return member.Nick
	}
	if user == nil && member != nil {
		user = member.User
	}
	if user == nil {
		return ""
	}
	if user.GlobalName != "" {
		return user.GlobalName
	}
	return user.Username
}

// Attachments describes a message's files and stickers.
func Attachments(m *discordgo.Message) []Attachment {
	var out []Attachment
	voice := m.Flags&discordgo.MessageFlagsIsVoiceMessage != 0
	for _, a := range m.Attachments {
		out = append(out, Attachment{Kind: kindOf(a, voice)})
	}
	for _, s := range m.StickerItems {
		out = append(out, Attachment{Kind: "sticker", Name: s.Name})
	}
	return out
}

func kindOf(a *discordgo.MessageAttachment, voiceMessage bool) string {
	ct := strings.ToLower(a.ContentType)
	name := strings.ToLower(a.Filename)
	switch {
	case voiceMessage || a.Waveform != "":
		return "voice"
	case ct == "image/gif" || strings.HasSuffix(name, ".gif"):
		return "gif"
	case strings.HasPrefix(ct, "image/"):
		return "image"
	case strings.HasPrefix(ct, "video/"):
		return "video"
	case strings.HasPrefix(ct, "audio/"):
		return "audio"
	default:
		return "file"
	}
}
