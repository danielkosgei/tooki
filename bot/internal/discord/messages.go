package discord

import (
	"log"
	"strings"

	"github.com/bwmarrin/discordgo"

	"github.com/danielkosgei/tooki/internal/speech"
	"github.com/danielkosgei/tooki/internal/tts"
)

// maxChatRunes caps how much of a chat message is read aloud (same as /say).
const maxChatRunes = 500

// onMessage reads an enrolled user's message aloud when they post it in the
// text chat of the voice channel they are currently connected to.
func (b *Bot) onMessage(s *discordgo.Session, m *discordgo.MessageCreate) {
	if m.Author == nil || m.Author.Bot || m.GuildID == "" {
		return
	}
	if !b.prefs.Enrolled(m.Author.ID) {
		return
	}

	// A voice channel's built-in text chat shares the voice channel's ID, so
	// this only matches messages typed in the chat of the channel they are in.
	vs := b.voiceState(m.GuildID, m.Author.ID)
	if vs == nil || vs.ChannelID != m.ChannelID {
		return
	}

	text := strings.TrimSpace(speech.ResolveMentions(m.Content, m.GuildID, b))
	if r := []rune(text); len(r) > maxChatRunes {
		text = string(r[:maxChatRunes])
	}
	attachments := speech.Attachments(m.Message)
	if text == "" && len(attachments) == 0 {
		return // e.g. an embed-only message
	}

	var replyTo string
	if ref := m.ReferencedMessage; ref != nil && ref.Author != nil {
		replyTo = b.MemberName(m.GuildID, ref.Author.ID)
		if replyTo == "" {
			replyTo = speech.DisplayName(nil, ref.Author)
		}
	}

	ok := b.enqueue(m.GuildID, job{
		req: tts.Request{
			Text:        text,
			Engine:      b.resolveEngine(m.Author.ID, ""),
			Voice:       b.prefs.Voice(m.Author.ID),
			Speaker:     speech.DisplayName(m.Member, m.Author),
			ReplyTo:     replyTo,
			Attachments: attachments,
		},
		display:        text,
		speakerID:      m.Author.ID,
		voiceChannelID: vs.ChannelID,
		message:        sourceMessage{ChannelID: m.ChannelID, MessageID: m.ID},
	})
	if !ok {
		log.Printf("[%s] queue full, skipped chat message from %s", m.GuildID, m.Author.ID)
		_ = s.MessageReactionAdd(m.ChannelID, m.ID, "⏳")
	}
}
