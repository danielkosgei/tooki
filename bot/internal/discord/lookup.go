package discord

import (
	"github.com/danielkosgei/tooki/internal/speech"
)

// The bot resolves names from its gateway cache first and asks Discord's API
// only when someone is not cached (no privileged members intent needed).

// MemberName returns a member's server nickname or display name.
func (b *Bot) MemberName(guildID, userID string) string {
	if m, err := b.session.State.Member(guildID, userID); err == nil {
		return speech.DisplayName(m, m.User)
	}
	m, err := b.session.GuildMember(guildID, userID)
	if err != nil {
		return ""
	}
	_ = b.session.State.MemberAdd(m)
	return speech.DisplayName(m, m.User)
}

// RoleName returns a role's name.
func (b *Bot) RoleName(guildID, roleID string) string {
	if r, err := b.session.State.Role(guildID, roleID); err == nil {
		return r.Name
	}
	roles, err := b.session.GuildRoles(guildID)
	if err != nil {
		return ""
	}
	for _, r := range roles {
		if r.ID == roleID {
			return r.Name
		}
	}
	return ""
}

// ChannelName returns a channel's name.
func (b *Bot) ChannelName(channelID string) string {
	if c, err := b.session.State.Channel(channelID); err == nil {
		return c.Name
	}
	c, err := b.session.Channel(channelID)
	if err != nil {
		return ""
	}
	return c.Name
}
