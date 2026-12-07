package discord

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"

	"github.com/danielkosgei/tooki/internal/embeds"
	"github.com/danielkosgei/tooki/internal/tts"
	"github.com/danielkosgei/tooki/internal/voice"
)

// repeatNameAfter is how long the same person can keep talking before their
// name is said again. Replies always say both names.
const repeatNameAfter = 2 * time.Minute

type interactionReply struct {
	Token         string
	ApplicationID string
}

// sourceMessage is a voice-channel chat message read aloud for an enrolled user.
type sourceMessage struct {
	ChannelID string
	MessageID string
}

type job struct {
	req            tts.Request // what to say; Speaker is dropped if the name was just said
	display        string      // text shown in the /say reply
	speakerID      string      // Discord user ID of the speaker
	voiceChannelID string
	reply          interactionReply // set for /say
	message        sourceMessage    // set for enrolled users' chat messages
}

// The bot stays in the voice channel once it has joined; it only moves when
// someone speaks from a different channel in the same server, or on /leave.
type guildState struct {
	mu        sync.Mutex // guards vc and channelID
	vc        *discordgo.VoiceConnection
	channelID string
	queue     chan job

	playMu      sync.Mutex
	cancelPlay  context.CancelFunc // stops the message being spoken; nil when idle
	lastSpeaker string
	lastSpokeAt time.Time
}

func (b *Bot) guild(guildID string) *guildState {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.guilds[guildID]
}

// enqueue adds a job; returns false if the queue is full.
func (b *Bot) enqueue(guildID string, j job) bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	gs, ok := b.guilds[guildID]
	if !ok {
		gs = &guildState{queue: make(chan job, 20)}
		b.guilds[guildID] = gs
		go b.worker(guildID, gs)
	}

	select {
	case gs.queue <- j:
		return true
	default:
		return false
	}
}

func (b *Bot) worker(guildID string, gs *guildState) {
	for j := range gs.queue {
		ctx, cancel := context.WithCancel(context.Background())
		gs.playMu.Lock()
		gs.cancelPlay = cancel
		gs.playMu.Unlock()

		res, err := b.processJob(ctx, guildID, gs, j)

		gs.playMu.Lock()
		gs.cancelPlay = nil
		gs.playMu.Unlock()
		cancel()

		switch {
		case errors.Is(err, context.Canceled):
			b.reportJob(guildID, j, embeds.Skipped(j.display), true)
			log.Printf("[%s] skipped %q", guildID, j.display)
		case err != nil:
			log.Printf("[%s] %v", guildID, err)
			b.reportJob(guildID, j, embeds.Error("Could not speak", err.Error()), false)
		default:
			b.reportJob(guildID, j, embeds.Spoke(j.display, j.voiceChannelID, res.Engine, res.Fallback), true)
			log.Printf("[%s] spoke %q in %s (engine=%s)", guildID, j.display, j.voiceChannelID, res.Engine)
		}
	}
}

// reportJob tells the user how a job went: /say gets its reply edited, and a
// chat message gets a warning reaction if it could not be spoken.
func (b *Bot) reportJob(guildID string, j job, embed *discordgo.MessageEmbed, ok bool) {
	if j.reply.Token != "" {
		b.editReplyFromJob(guildID, j.reply, embed)
		return
	}
	if !ok && j.message.MessageID != "" {
		if err := b.session.MessageReactionAdd(j.message.ChannelID, j.message.MessageID, "⚠️"); err != nil {
			log.Printf("[%s] react to failed message: %v", guildID, err)
		}
	}
}

// announce reports whether to say who is speaking: always for replies,
// otherwise when the speaker changed or has been quiet for a while.
func (gs *guildState) announce(j job) bool {
	if j.req.Speaker == "" {
		return false
	}
	if j.req.ReplyTo != "" {
		return true
	}
	gs.playMu.Lock()
	defer gs.playMu.Unlock()
	return j.speakerID != gs.lastSpeaker || time.Since(gs.lastSpokeAt) > repeatNameAfter
}

func (gs *guildState) spoke(speakerID string) {
	gs.playMu.Lock()
	defer gs.playMu.Unlock()
	gs.lastSpeaker = speakerID
	gs.lastSpokeAt = time.Now()
}

func (b *Bot) processJob(ctx context.Context, guildID string, gs *guildState, j job) (tts.Result, error) {
	vc, err := b.ensureVoice(guildID, gs, j.voiceChannelID)
	if err != nil {
		return tts.Result{}, fmt.Errorf("voice join: %w", err)
	}

	daveCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := voice.WaitForDAVE(daveCtx, vc); err != nil {
		if ctx.Err() != nil {
			return tts.Result{}, ctx.Err()
		}
		return tts.Result{}, fmt.Errorf("voice encryption not ready: %w", err)
	}

	req := j.req
	if !gs.announce(j) {
		req.Speaker, req.ReplyTo = "", ""
	}
	res, err := b.tts.Synthesize(req)
	if err != nil {
		return tts.Result{}, fmt.Errorf("synthesis failed: %w", err)
	}
	if ctx.Err() != nil {
		return tts.Result{}, ctx.Err()
	}

	if err := voice.Play(ctx, vc, res.Audio); err != nil {
		return tts.Result{}, err
	}
	gs.spoke(j.speakerID)
	return res, nil
}

// skip stops the message being spoken in a guild. Returns false if nothing was playing.
func (b *Bot) skip(guildID string) bool {
	gs := b.guild(guildID)
	if gs == nil {
		return false
	}
	gs.playMu.Lock()
	defer gs.playMu.Unlock()
	if gs.cancelPlay == nil {
		return false
	}
	gs.cancelPlay()
	return true
}

// leave clears the queue, stops playback and disconnects from voice.
// Returns false if the bot was not in a voice channel.
func (b *Bot) leave(guildID string) bool {
	gs := b.guild(guildID)
	if gs == nil {
		return b.disconnectStray(guildID)
	}

	for drained := false; !drained; {
		select {
		case j := <-gs.queue:
			b.reportJob(guildID, j, embeds.Skipped(j.display), true)
		default:
			drained = true
		}
	}
	b.skip(guildID)

	gs.playMu.Lock()
	gs.lastSpeaker = ""
	gs.playMu.Unlock()

	gs.mu.Lock()
	defer gs.mu.Unlock()
	if gs.vc == nil {
		return b.disconnectStray(guildID)
	}
	_ = gs.vc.Disconnect(context.Background())
	gs.vc = nil
	gs.channelID = ""
	return true
}

// disconnectStray handles a voice connection the queue does not know about
// (for example one left over from before a restart of the queue).
func (b *Bot) disconnectStray(guildID string) bool {
	b.session.RLock()
	vc, ok := b.session.VoiceConnections[guildID]
	b.session.RUnlock()
	if !ok || vc == nil {
		return false
	}
	_ = vc.Disconnect(context.Background())
	return true
}

func (b *Bot) ensureVoice(guildID string, gs *guildState, channelID string) (*discordgo.VoiceConnection, error) {
	gs.mu.Lock()
	defer gs.mu.Unlock()

	if gs.vc != nil &&
		gs.vc.Status == discordgo.VoiceConnectionStatusReady &&
		gs.channelID == channelID {
		return gs.vc, nil
	}

	if gs.vc != nil {
		_ = gs.vc.Disconnect(context.Background())
		gs.vc.Kill()
		gs.vc = nil
		gs.channelID = ""
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	vc, err := b.session.ChannelVoiceJoin(ctx, guildID, channelID, false, true)
	if err != nil {
		return nil, fmt.Errorf("channel voice join: %w", err)
	}
	gs.vc = vc
	gs.channelID = channelID
	return vc, nil
}
