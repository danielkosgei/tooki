package speech

import (
	"reflect"
	"testing"

	"github.com/bwmarrin/discordgo"
)

type fakeLookup struct{}

func (fakeLookup) MemberName(_, id string) string {
	if id == "1" {
		return "Danny"
	}
	return ""
}
func (fakeLookup) RoleName(_, id string) string {
	if id == "2" {
		return "Moderators"
	}
	return ""
}
func (fakeLookup) ChannelName(id string) string {
	if id == "3" {
		return "general"
	}
	return ""
}

func TestResolveMentions(t *testing.T) {
	got := ResolveMentions("hey <@1> <@!1>, ask <@&2> in <#3> or <@99>", "g", fakeLookup{})
	want := "hey Danny Danny, ask Moderators in general or <@99>"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestDisplayName(t *testing.T) {
	u := &discordgo.User{Username: "danny_k", GlobalName: "Danny K"}
	if got := DisplayName(&discordgo.Member{Nick: "Dee"}, u); got != "Dee" {
		t.Errorf("nick: got %q", got)
	}
	if got := DisplayName(nil, u); got != "Danny K" {
		t.Errorf("global name: got %q", got)
	}
	if got := DisplayName(nil, &discordgo.User{Username: "danny_k"}); got != "danny_k" {
		t.Errorf("username: got %q", got)
	}
}

func TestAttachments(t *testing.T) {
	m := &discordgo.Message{
		Attachments: []*discordgo.MessageAttachment{
			{Filename: "cat.png", ContentType: "image/png"},
			{Filename: "dance.gif", ContentType: "image/gif"},
			{Filename: "clip.mp4", ContentType: "video/mp4"},
			{Filename: "notes.pdf", ContentType: "application/pdf"},
		},
		StickerItems: []*discordgo.StickerItem{{Name: "wave"}},
	}
	want := []Attachment{{Kind: "image"}, {Kind: "gif"}, {Kind: "video"}, {Kind: "file"}, {Kind: "sticker", Name: "wave"}}
	if got := Attachments(m); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	voice := &discordgo.Message{
		Flags:       discordgo.MessageFlagsIsVoiceMessage,
		Attachments: []*discordgo.MessageAttachment{{Filename: "voice-message.ogg", ContentType: "audio/ogg"}},
	}
	if got := Attachments(voice); len(got) != 1 || got[0].Kind != "voice" {
		t.Fatalf("voice message: got %+v", got)
	}
}
