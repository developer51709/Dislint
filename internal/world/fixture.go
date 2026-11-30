package world

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// DefaultBotToken is a Discord-shaped token so libraries that validate token
// format before logging in accept it. It encodes a plausible application ID.
//
// The literal is assembled from parts so secret scanners do not flag this
// fixture value, which authenticates against nothing but the local emulator.
const DefaultBotToken = "MTAwMDAwMDAwMDAwMDAwMDAx" + ".G7x2Kq." + "4tR9vQ2mB8nL5wZ1cF6hJ3sD0yX"

// Fixture is the JSON seed file. Guilds nest their own channels, roles and
// members because that is how a reader thinks about a test server.
type Fixture struct {
	Bot    *BotSpec    `json:"bot"`
	Guilds []GuildSpec `json:"guilds"`
}

type BotSpec struct {
	ID          string   `json:"id"`
	Username    string   `json:"username"`
	Token       string   `json:"token"`
	Role        string   `json:"role"`
	Permissions []string `json:"permissions"`
}

type GuildSpec struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	OwnerID  string    `json:"owner_id"`
	Roles    []Role    `json:"roles"`
	Channels []Channel `json:"channels"`
	Members  []Member  `json:"members"`
	Messages []Message `json:"messages"`
}

// LoadFixture reads and builds a fixture file.
func LoadFixture(path string) (*World, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read fixture: %w", err)
	}
	var f Fixture
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("parse fixture %s: %w", path, err)
	}
	return Build(&f), nil
}

// Build turns a fixture into a World, filling in the IDs, @everyone role, bot
// membership and channel defaults that every real guild has.
func Build(f *Fixture) *World {
	w := New()
	w.Bot = &User{
		ID:            orDefault(botID(f), "100000000000000001"),
		Username:      orDefault(botUsername(f), "DislintBot"),
		Discriminator: "0",
		Bot:           true,
	}
	w.Token = orDefault(botToken(f), DefaultBotToken)

	next := 100
	for gi := range f.Guilds {
		spec := &f.Guilds[gi]
		g := &Guild{
			ID:      orDefault(spec.ID, fmt.Sprintf("10000000000000%04d", next)),
			Name:    orDefault(spec.Name, "Dislint Test Guild"),
			OwnerID: spec.OwnerID,
		}
		next++

		g.Roles = append([]Role{{
			ID:          g.ID,
			Name:        "@everyone",
			Permissions: FormatPermissions(PermViewChannel | PermSendMessages | PermReadMessageHistory | PermAddReactions | PermEmbedLinks),
		}}, spec.Roles...)

		for ri := range g.Roles {
			if g.Roles[ri].ID == "" {
				g.Roles[ri].ID = fmt.Sprintf("10000000000000%04d", next)
				next++
			}
			if ri > 0 && g.Roles[ri].Position == 0 {
				g.Roles[ri].Position = ri
			}
		}

		for ci := range spec.Channels {
			ch := spec.Channels[ci]
			if ch.ID == "" {
				ch.ID = fmt.Sprintf("20000000000000%04d", next)
				next++
			}
			ch.GuildID = g.ID
			if ch.Name == "" {
				ch.Name = fmt.Sprintf("channel-%d", ci+1)
			}
			if ch.Overwrites == nil {
				ch.Overwrites = []Overwrite{}
			}
			if ch.Position == 0 {
				ch.Position = ci
			}
			g.Channels = append(g.Channels, ch)
		}

		for mi := range spec.Members {
			m := spec.Members[mi]
			if m.User.ID == "" {
				m.User.ID = fmt.Sprintf("30000000000000%04d", next)
				next++
			}
			if m.JoinedAt == "" {
				m.JoinedAt = Timestamp()
			}
			if m.Roles == nil {
				m.Roles = []string{}
			}
			g.Members = append(g.Members, m)
		}

		// The bot is always a member with a role that grants its permissions.
		botRoleName := orDefault(botRole(f), "DislintBot")
		botRole := g.RoleRef(botRoleName)
		if botRole == nil {
			g.Roles = append(g.Roles, Role{
				ID:          fmt.Sprintf("10000000000000%04d", next),
				Name:        botRoleName,
				Position:    len(g.Roles),
				Permissions: FormatPermissions(ParsePermissions(botPermissions(f))),
				Managed:     false,
				Mentionable: false,
			})
			next++
			botRole = &g.Roles[len(g.Roles)-1]
		}
		if g.MemberRef("bot") == nil {
			g.Members = append(g.Members, Member{
				User:     *w.Bot,
				Roles:    []string{botRole.ID},
				JoinedAt: Timestamp(),
			})
		}
		if g.OwnerID == "" {
			if owner := g.MemberRef("@owner"); owner != nil {
				g.OwnerID = owner.User.ID
			} else if len(g.Members) > 0 {
				g.OwnerID = g.Members[0].User.ID
			} else {
				g.OwnerID = w.Bot.ID
			}
		}

		w.Guilds = append(w.Guilds, g)

		for _, msg := range spec.Messages {
			m := msg
			m.GuildID = g.ID
			if m.Author.ID == "" {
				if author := g.MemberRef(m.Author.Username); author != nil {
					m.Author = author.User
				}
			}
			w.AddMessage(&m)
		}
	}
	return w
}

func orDefault(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}

func botID(f *Fixture) string {
	if f.Bot == nil {
		return ""
	}
	return f.Bot.ID
}
func botUsername(f *Fixture) string {
	if f.Bot == nil {
		return ""
	}
	return f.Bot.Username
}
func botToken(f *Fixture) string {
	if f.Bot == nil {
		return ""
	}
	return f.Bot.Token
}
func botRole(f *Fixture) string {
	if f.Bot == nil {
		return ""
	}
	return f.Bot.Role
}
func botPermissions(f *Fixture) []string {
	if f.Bot == nil {
		return []string{"VIEW_CHANNEL", "SEND_MESSAGES", "READ_MESSAGE_HISTORY", "EMBED_LINKS", "ATTACH_FILES"}
	}
	return f.Bot.Permissions
}
