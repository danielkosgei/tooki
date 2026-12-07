package discord

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"

	"github.com/danielkosgei/tooki/internal/embeds"
	"github.com/danielkosgei/tooki/internal/tts"
	"github.com/danielkosgei/tooki/internal/voice"
)

const idleTimeout = 5 * time.Minute

type interactionReply struct {
	Token         string
	ApplicationID string
}

type job struct {
	text           string
	engine         string // edge | piper (already resolved)
	lang           string // auto | sw | en
	voiceChannelID string
	reply          interactionReply
}

type guildState struct {
	mu            sync.Mutex
	vc            *discordgo.VoiceConnection
	channelID     string
	queue         chan job
	idle          *time.Timer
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

	if gs.idle != nil {
		gs.idle.Reset(idleTimeout)
	}

	select {
	case gs.queue <- j:
		return true
	default:
		return false
	}
}

func (b *Bot) worker(guildID string, gs *guildState) {
	gs.idle = time.AfterFunc(idleTimeout, func() {
		log.Printf("[%s] idle timeout — disconnecting", guildID)

		gs.mu.Lock()
		if gs.vc != nil {
			_ = gs.vc.Disconnect(context.Background())
			gs.vc = nil
			gs.channelID = ""
		}
		gs.mu.Unlock()

		b.mu.Lock()
		delete(b.guilds, guildID)
		b.mu.Unlock()
	})

	for j := range gs.queue {
		gs.idle.Reset(idleTimeout)

		res, err := b.processJob(guildID, gs, j)
		if err != nil {
			log.Printf("[%s] %v", guildID, err)
			b.editReplyFromJob(guildID, j.reply, embeds.Error("Could not speak", err.Error()))
			continue
		}

		b.editReplyFromJob(guildID, j.reply, embeds.Spoke(j.text, j.voiceChannelID, res.Engine, res.Fallback))
		log.Printf("[%s] spoke %q in %s (engine=%s lang=%s)", guildID, j.text, j.voiceChannelID, res.Engine, j.lang)
	}
}

func (b *Bot) processJob(guildID string, gs *guildState, j job) (tts.Result, error) {
	vc, err := b.ensureVoice(guildID, gs, j.voiceChannelID)
	if err != nil {
		return tts.Result{}, fmt.Errorf("voice join: %w", err)
	}

	daveCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := voice.WaitForDAVE(daveCtx, vc); err != nil {
		return tts.Result{}, fmt.Errorf("voice encryption not ready: %w", err)
	}

	res, err := b.tts.Synthesize(j.text, j.engine, j.lang)
	if err != nil {
		return tts.Result{}, fmt.Errorf("synthesis failed: %w", err)
	}

	if err := voice.Play(vc, res.Audio); err != nil {
		return tts.Result{}, err
	}
	return res, nil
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
