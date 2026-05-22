package discord

import (
	"fmt"
	"log"

	"github.com/bwmarrin/discordgo"

	"github.com/danielkosgei/tooki/internal/embeds"
)

func (b *Bot) onInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.Type != discordgo.InteractionApplicationCommand {
		return
	}

	data := i.ApplicationCommandData()
	switch data.Name {
	case "say":
		b.handleSay(s, i, data)
	case "voice":
		b.handleVoice(s, i)
	default:
		b.respondError(s, i, "Unknown command", "This command is not handled.")
	}
}

func (b *Bot) handleSay(s *discordgo.Session, i *discordgo.InteractionCreate, data discordgo.ApplicationCommandInteractionData) {
	text := optionString(data.Options, "text")
	if text == "" {
		b.respondError(s, i, "Missing text", "Provide something for the bot to say.")
		return
	}

	if i.GuildID == "" {
		b.respondError(s, i, "Server only", "`/say` only works inside a server, not in DMs.")
		return
	}

	userID := userIDFromInteraction(i)
	if userID == "" {
		b.respondError(s, i, "Could not identify you", "Try the command again.")
		return
	}

	vs := b.voiceState(i.GuildID, userID)
	if vs == nil {
		b.respondError(s, i, "Join voice first",
			"You need to be in a **voice channel** before using `/say`.")
		return
	}

	if err := b.deferSpeaking(s, i, text); err != nil {
		log.Printf("[%s] defer /say: %v", i.GuildID, err)
		return
	}

	ok := b.enqueue(i.GuildID, job{
		text:           text,
		voiceChannelID: vs.ChannelID,
		reply: interactionReply{
			Token:         i.Token,
			ApplicationID: i.AppID,
		},
	})
	if !ok {
		b.editReply(s, i, embeds.Error("Queue full",
			"Too many messages are waiting to be spoken. Try again in a moment."))
	}
}

func (b *Bot) handleVoice(s *discordgo.Session, i *discordgo.InteractionCreate) {
	embed := embeds.VoiceInfo(b.tts.Voice(), b.cfg.TTSURL)
	_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Embeds: []*discordgo.MessageEmbed{embed}},
	})
}

func (b *Bot) deferSpeaking(s *discordgo.Session, i *discordgo.InteractionCreate, text string) error {
	return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseDeferredChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Embeds: []*discordgo.MessageEmbed{embeds.Speaking(text)},
		},
	})
}

func (b *Bot) respondError(s *discordgo.Session, i *discordgo.InteractionCreate, title, detail string) {
	flags := discordgo.MessageFlagsEphemeral
	_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Embeds: []*discordgo.MessageEmbed{embeds.Error(title, detail)},
			Flags:  flags,
		},
	})
}

func (b *Bot) editReply(s *discordgo.Session, i *discordgo.InteractionCreate, embed *discordgo.MessageEmbed) {
	_, err := s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
		Embeds: &[]*discordgo.MessageEmbed{embed},
	})
	if err != nil {
		log.Printf("[%s] edit interaction reply: %v", i.GuildID, err)
	}
}

func (b *Bot) editReplyFromJob(guildID string, reply interactionReply, embed *discordgo.MessageEmbed) {
	_, err := b.session.InteractionResponseEdit(&discordgo.Interaction{
		Token: reply.Token,
		AppID: reply.ApplicationID,
	}, &discordgo.WebhookEdit{
		Embeds: &[]*discordgo.MessageEmbed{embed},
	})
	if err != nil {
		log.Printf("[%s] edit job reply: %v", guildID, err)
	}
}

func userIDFromInteraction(i *discordgo.InteractionCreate) string {
	if i.Member != nil && i.Member.User != nil {
		return i.Member.User.ID
	}
	if i.User != nil {
		return i.User.ID
	}
	return ""
}

func optionString(opts []*discordgo.ApplicationCommandInteractionDataOption, name string) string {
	for _, o := range opts {
		if o.Name == name {
			return o.StringValue()
		}
	}
	return ""
}

func (b *Bot) voiceState(guildID, userID string) *discordgo.VoiceState {
	guild, err := b.session.State.Guild(guildID)
	if err != nil {
		return nil
	}
	for _, vs := range guild.VoiceStates {
		if vs.UserID == userID {
			return vs
		}
	}
	return nil
}

// registerCommands syncs slash commands (guild-scoped if GuildID is set).
func (b *Bot) registerCommands() error {
	_, err := b.session.ApplicationCommandBulkOverwrite(
		b.session.State.User.ID,
		b.cfg.GuildID,
		commandDefinitions(),
	)
	if err != nil {
		return fmt.Errorf("register commands: %w", err)
	}
	log.Printf("slash commands ready: /say, /voice (scope=%s)", scopeLabel(b.cfg.GuildID))
	return nil
}

func scopeLabel(guildID string) string {
	if guildID == "" {
		return "global"
	}
	return "guild"
}
