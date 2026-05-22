package voice

import (
	"context"
	"fmt"
	"reflect"
	"time"

	"github.com/bwmarrin/discordgo"
)

// WaitForDAVE blocks until outbound audio can be encrypted, or returns
// immediately when the channel does not use DAVE.
func WaitForDAVE(ctx context.Context, vc *discordgo.VoiceConnection) error {
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()

	for {
		dave := daveSession(vc)
		if dave == nil {
			return nil
		}
		if dave.CanEncrypt() {
			return nil
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("timeout waiting for DAVE encryption: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}

func daveSession(vc *discordgo.VoiceConnection) *discordgo.DAVESession {
	f := reflect.ValueOf(vc).Elem().FieldByName("dave")
	if !f.IsValid() || f.IsNil() {
		return nil
	}
	return (*discordgo.DAVESession)(f.UnsafePointer())
}
