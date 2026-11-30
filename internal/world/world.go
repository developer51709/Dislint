package world

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

const discordEpoch = 1420070400000 // 2015-01-01T00:00:00Z in ms

// World is the single source of truth the emulator serves. It is safe for
// concurrent use; the REST and gateway paths both mutate it.
type World struct {
	mu       sync.Mutex
	Guilds   []*Guild
	Messages []*Message
	Bot      *User
	Token    string
	seq      uint32
	started  time.Time
}

func New() *World {
	return &World{started: time.Now()}
}

// Timestamp renders a Discord-shaped ISO-8601 timestamp.
func Timestamp() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000000+00:00")
}

// NextID returns a snowflake-shaped ID derived from the current clock.
func (w *World) NextID() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.nextIDLocked()
}

func (w *World) nextIDLocked() string {
	ms := uint64(time.Now().UnixMilli() - discordEpoch)
	w.seq++
	return fmt.Sprintf("%d", (ms<<22)|uint64(w.seq&0x3FFFFF))
}

func (w *World) BotID() string {
	if w.Bot == nil {
		return ""
	}
	return w.Bot.ID
}

// Guild returns the guild with the given ID.
func (w *World) Guild(id string) *Guild {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.guildLocked(id)
}

func (w *World) guildLocked(id string) *Guild {
	for _, g := range w.Guilds {
		if g.ID == id {
			return g
		}
	}
	return nil
}

// DefaultGuild returns the first guild, which is what most single-guild
// fixtures and suites assume.
func (w *World) DefaultGuild() *Guild {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.Guilds) == 0 {
		return nil
	}
	return w.Guilds[0]
}

// ChannelRef resolves "#name", "name" or an ID to a channel.
func (g *Guild) ChannelRef(ref string) *Channel {
	ref = strings.TrimPrefix(ref, "#")
	for i := range g.Channels {
		if g.Channels[i].ID == ref || g.Channels[i].Name == ref {
			return &g.Channels[i]
		}
	}
	return nil
}

// MemberRef resolves "@name", "name", "bot" or an ID to a member.
func (g *Guild) MemberRef(ref string) *Member {
	ref = strings.TrimPrefix(ref, "@")
	for i := range g.Members {
		m := &g.Members[i]
		if m.User.ID == ref || m.User.Username == ref {
			return m
		}
		if m.Nick != nil && *m.Nick == ref {
			return m
		}
		if ref == "bot" && m.User.Bot {
			return m
		}
	}
	return nil
}

func (g *Guild) RoleRef(ref string) *Role {
	for i := range g.Roles {
		if g.Roles[i].ID == ref || g.Roles[i].Name == ref {
			return &g.Roles[i]
		}
	}
	return nil
}

// ChannelByID finds a channel and its guild.
func (w *World) ChannelByID(id string) (*Guild, *Channel) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, g := range w.Guilds {
		for i := range g.Channels {
			if g.Channels[i].ID == id {
				return g, &g.Channels[i]
			}
		}
	}
	return nil, nil
}

// MemberByID finds a member in a guild.
func (w *World) MemberByID(guildID, userID string) *Member {
	g := w.Guild(guildID)
	if g == nil {
		return nil
	}
	for i := range g.Members {
		if g.Members[i].User.ID == userID {
			return &g.Members[i]
		}
	}
	return nil
}

// BotMember returns the bot's member object in a guild.
func (w *World) BotMember(g *Guild) *Member {
	if g == nil || w.Bot == nil {
		return nil
	}
	for i := range g.Members {
		if g.Members[i].User.ID == w.Bot.ID {
			return &g.Members[i]
		}
	}
	return nil
}

// AddMessage stores a message, filling in ID and timestamp when absent.
func (w *World) AddMessage(m *Message) *Message {
	w.mu.Lock()
	defer w.mu.Unlock()
	if m.ID == "" {
		m.ID = w.nextIDLocked()
	}
	if m.Timestamp == "" {
		m.Timestamp = Timestamp()
	}
	if m.Attachments == nil {
		m.Attachments = []any{}
	}
	if m.Embeds == nil {
		m.Embeds = []any{}
	}
	if m.Mentions == nil {
		m.Mentions = []User{}
	}
	if m.MentionRoles == nil {
		m.MentionRoles = []string{}
	}
	if m.GuildID == "" {
		for _, g := range w.Guilds {
			for _, c := range g.Channels {
				if c.ID == m.ChannelID {
					m.GuildID = g.ID
				}
			}
		}
	}
	w.Messages = append(w.Messages, m)
	return m
}

// MessagesIn returns messages for a channel, oldest first.
func (w *World) MessagesIn(channelID string) []*Message {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]*Message, 0, len(w.Messages))
	for _, m := range w.Messages {
		if m.ChannelID == channelID {
			out = append(out, m)
		}
	}
	return out
}

// Message returns a stored message by ID.
func (w *World) Message(id string) *Message {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, m := range w.Messages {
		if m.ID == id {
			return m
		}
	}
	return nil
}

// Snapshot returns a JSON-friendly view used by the control plane and trace.
func (w *World) Snapshot() map[string]any {
	w.mu.Lock()
	defer w.mu.Unlock()
	guilds := make([]any, 0, len(w.Guilds))
	for _, g := range w.Guilds {
		guilds = append(guilds, map[string]any{
			"id":       g.ID,
			"name":     g.Name,
			"owner_id": g.OwnerID,
			"roles":    g.Roles,
			"channels": g.Channels,
			"members":  g.Members,
		})
	}
	return map[string]any{
		"bot":      w.Bot,
		"guilds":   guilds,
		"messages": w.Messages,
	}
}
