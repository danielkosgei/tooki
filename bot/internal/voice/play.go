package voice

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"os/exec"
	"time"

	"github.com/bwmarrin/discordgo"
	"layeh.com/gopus"
)

const (
	sampleRate    = 48000
	numChannels   = 2
	frameSizeSamp = 960
	bitrate       = 96000
)

// Play streams WAV or other ffmpeg-supported audio into a voice connection.
// Cancelling ctx stops playback straight away (used by /skip and /leave) and
// returns ctx.Err().
func Play(ctx context.Context, vc *discordgo.VoiceConnection, audio []byte) error {
	pcm, err := resample(ctx, audio)
	if err != nil {
		return err
	}

	enc, err := gopus.NewEncoder(sampleRate, numChannels, gopus.Audio)
	if err != nil {
		return fmt.Errorf("create opus encoder: %w", err)
	}
	enc.SetBitrate(bitrate)

	if err := vc.Speaking(true); err != nil {
		return fmt.Errorf("set speaking true: %w", err)
	}
	defer vc.Speaking(false) //nolint:errcheck

	bytesPerFrame := frameSizeSamp * numChannels * 2

	for i := 0; i+bytesPerFrame <= len(pcm); i += bytesPerFrame {
		opusFrame, err := encodeFrame(enc, pcm[i:i+bytesPerFrame])
		if err != nil {
			return err
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case vc.OpusSend <- opusFrame:
		case <-time.After(2 * time.Second):
			return fmt.Errorf("opus send timed out; voice connection lost?")
		}
	}

	time.Sleep(250 * time.Millisecond)
	return nil
}

func resample(ctx context.Context, audio []byte) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "ffmpeg",
		"-i", "pipe:0",
		"-f", "s16le",
		"-ar", "48000",
		"-ac", "2",
		"-loglevel", "error",
		"pipe:1",
	)
	cmd.Stdin = bytes.NewReader(audio)

	out, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, fmt.Errorf("ffmpeg resample: %w", err)
	}
	return out, nil
}

func encodeFrame(enc *gopus.Encoder, raw []byte) ([]byte, error) {
	samples := make([]int16, len(raw)/2)
	for i := range samples {
		samples[i] = int16(binary.LittleEndian.Uint16(raw[i*2:]))
	}

	frame, err := enc.Encode(samples, frameSizeSamp, len(raw))
	if err != nil {
		return nil, fmt.Errorf("opus encode frame: %w", err)
	}
	return frame, nil
}
