package discord

import (
	"fmt"
	"log"

	"github.com/bwmarrin/discordgo"

	"github.com/danielkosgei/tooki/internal/embeds"
	"github.com/danielkosgei/tooki/internal/tts"
)

func (b *Bot) onInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.Type != discordgo.InteractionApplicationCommand {
		return
	}

	data := i.ApplicationCommandData()
	switch data.Name {
	case "say":
		b.handleSay(s, i, data)
	case "engine":
		b.handleEngine(s, i, data)
	case "enroll":
		b.handleEnroll(s, i, true)
	case "unenroll":
		b.handleEnroll(s, i, false)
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
		engine:         b.resolveEngine(userID, optionString(data.Options, "engine")),
		lang:           optionString(data.Options, "lang"),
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

// resolveEngine picks the engine for a message: the /say option, then the
// user's /engine choice, then the server default.
func (b *Bot) resolveEngine(userID, option string) string {
	if tts.Valid(option) {
		return option
	}
	if pref := b.prefs.Engine(userID); tts.Valid(pref) {
		return pref
	}
	return b.tts.Engine()
}

func (b *Bot) handleEngine(s *discordgo.Session, i *discordgo.InteractionCreate, data discordgo.ApplicationCommandInteractionData) {
	userID := userIDFromInteraction(i)
	if userID == "" {
		b.respondError(s, i, "Could not identify you", "Try the command again.")
		return
	}

	choice := optionString(data.Options, "engine")
	switch {
	case choice == "":
		// Just show the current setting.
	case choice == "default":
		if err := b.prefs.SetEngine(userID, ""); err != nil {
			log.Printf("[%s] save engine pref: %v", i.GuildID, err)
			b.respondError(s, i, "Could not save", "Your choice could not be saved. Try again later.")
			return
		}
	case tts.Valid(choice):
		if err := b.prefs.SetEngine(userID, choice); err != nil {
			log.Printf("[%s] save engine pref: %v", i.GuildID, err)
			b.respondError(s, i, "Could not save", "Your choice could not be saved. Try again later.")
			return
		}
	default:
		b.respondError(s, i, "Unknown engine", "Pick **edge** or **piper**.")
		return
	}

	embed := embeds.EngineChoice(b.prefs.Engine(userID), b.tts.Engine(), choice != "")
	_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Embeds: []*discordgo.MessageEmbed{embed},
			Flags:  discordgo.MessageFlagsEphemeral,
		},
	})
}

func (b *Bot) handleEnroll(s *discordgo.Session, i *discordgo.InteractionCreate, enroll bool) {
	userID := userIDFromInteraction(i)
	if userID == "" {
		b.respondError(s, i, "Could not identify you", "Try the command again.")
		return
	}
	if err := b.prefs.SetEnrolled(userID, enroll); err != nil {
		log.Printf("[%s] save enrollment: %v", i.GuildID, err)
		b.respondError(s, i, "Could not save", "Your choice could not be saved. Try again later.")
		return
	}

	_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Embeds: []*discordgo.MessageEmbed{embeds.Enrollment(enroll, b.resolveEngine(userID, ""))},
			Flags:  discordgo.MessageFlagsEphemeral,
		},
	})
}

func (b *Bot) handleVoice(s *discordgo.Session, i *discordgo.InteractionCreate) {
	engines, err := b.tts.Health()
	if err != nil {
		log.Printf("[%s] tts health: %v", i.GuildID, err)
	}
	embed := embeds.VoiceInfo(b.tts.Engine(), b.prefs.Engine(userIDFromInteraction(i)), tts.Engines, engines)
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
	log.Printf("slash commands ready: /say, /engine, /enroll, /unenroll, /voice (scope=%s)", scopeLabel(b.cfg.GuildID))
	return nil
}

func scopeLabel(guildID string) string {
	if guildID == "" {
		return "global"
	}
	return "guild"
}
