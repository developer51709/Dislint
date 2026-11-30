// Package world holds the in-memory Discord state that Dislint emulates:
// guilds, channels, roles, members and messages. Payload shapes follow the
// Discord API v10 JSON so they can be served and asserted on unchanged.
package world

import "encoding/json"

// ID is a Discord snowflake rendered as a decimal string, which is how the
// API transmits it.
type ID string

// Snowflake accepts a snowflake in either form it appears on the wire: a
// decimal string (the REST spec) or a JSON number (what discord.py sends for
// nested IDs like message_reference.channel_id). Rejecting the numeric form
// would make a valid client request fail with a JSON parse error.
type Snowflake string

func (s *Snowflake) UnmarshalJSON(data []byte) error {
	trimmed := string(data)
	switch {
	case trimmed == "null" || trimmed == "":
		*s = ""
		return nil
	case trimmed[0] == '"':
		var v string
		if err := json.Unmarshal(data, &v); err != nil {
			return err
		}
		*s = Snowflake(v)
		return nil
	default:
		var n json.Number
		if err := json.Unmarshal(data, &n); err != nil {
			return err
		}
		*s = Snowflake(n.String())
		return nil
	}
}

func (s Snowflake) MarshalJSON() ([]byte, error) {
	return json.Marshal(string(s))
}

type User struct {
	ID            string  `json:"id"`
	Username      string  `json:"username"`
	Discriminator string  `json:"discriminator"`
	GlobalName    *string `json:"global_name"`
	Avatar        *string `json:"avatar"`
	Bot           bool    `json:"bot,omitempty"`
	System        bool    `json:"system,omitempty"`
}

type Role struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Color       int    `json:"color"`
	Hoist       bool   `json:"hoist"`
	Position    int    `json:"position"`
	Permissions string `json:"permissions"`
	Managed     bool   `json:"managed"`
	Mentionable bool   `json:"mentionable"`
	Flags       int    `json:"flags"`
}

// Overwrite is a channel permission overwrite. Type 0 is a role, 1 a member.
type Overwrite struct {
	ID    string `json:"id"`
	Type  int    `json:"type"`
	Allow string `json:"allow"`
	Deny  string `json:"deny"`
}

type Channel struct {
	ID            string      `json:"id"`
	Type          int         `json:"type"`
	GuildID       string      `json:"guild_id,omitempty"`
	Position      int         `json:"position"`
	Name          string      `json:"name"`
	Topic         *string     `json:"topic"`
	NSFW          bool        `json:"nsfw,omitempty"`
	ParentID      *string     `json:"parent_id"`
	RateLimitPer  int         `json:"rate_limit_per_user"`
	Overwrites    []Overwrite `json:"permission_overwrites"`
	LastMessageID *string     `json:"last_message_id"`
}

type MessageReference struct {
	MessageID       Snowflake `json:"message_id,omitempty"`
	ChannelID       Snowflake `json:"channel_id,omitempty"`
	GuildID         Snowflake `json:"guild_id,omitempty"`
	FailIfNotExists bool      `json:"fail_if_not_exists,omitempty"`
}

type Message struct {
	ID              string            `json:"id"`
	ChannelID       string            `json:"channel_id"`
	GuildID         string            `json:"guild_id,omitempty"`
	Author          User              `json:"author"`
	Content         string            `json:"content"`
	Timestamp       string            `json:"timestamp"`
	EditedTimestamp *string           `json:"edited_timestamp"`
	TTS             bool              `json:"tts"`
	MentionEveryone bool              `json:"mention_everyone"`
	Mentions        []User            `json:"mentions"`
	MentionRoles    []string          `json:"mention_roles"`
	Attachments     []any             `json:"attachments"`
	Embeds          []any             `json:"embeds"`
	Components      []any             `json:"components,omitempty"`
	Pinned          bool              `json:"pinned"`
	Type            int               `json:"type"`
	Flags           int               `json:"flags,omitempty"`
	Reference       *MessageReference `json:"message_reference,omitempty"`
}

// Member carries the keys every client library reads unconditionally, not just
// the ones a fixture author cares about: discord.py indexes data['flags'],
// data['deaf'] and data['mute'] directly and raises KeyError without them.
type Member struct {
	User                       User     `json:"user"`
	Nick                       *string  `json:"nick"`
	Avatar                     *string  `json:"avatar"`
	Roles                      []string `json:"roles"`
	JoinedAt                   string   `json:"joined_at"`
	PremiumSince               *string  `json:"premium_since"`
	Deaf                       bool     `json:"deaf"`
	Mute                       bool     `json:"mute"`
	Flags                      int      `json:"flags"`
	Pending                    bool     `json:"pending"`
	CommunicationDisabledUntil *string  `json:"communication_disabled_until"`
}

// Guild is the emulated guild. Channels, roles and members live inside it
// because that is how fixtures are authored and how GUILD_CREATE is shaped.
type Guild struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	OwnerID  string    `json:"owner_id"`
	Icon     *string   `json:"icon"`
	Roles    []Role    `json:"roles"`
	Channels []Channel `json:"channels"`
	Members  []Member  `json:"members"`
}

// Payload renders the guild as a GUILD_CREATE object.
func (g *Guild) Payload() map[string]any {
	return map[string]any{
		"id":                            g.ID,
		"name":                          g.Name,
		"owner_id":                      g.OwnerID,
		"icon":                          g.Icon,
		"roles":                         g.Roles,
		"channels":                      g.Channels,
		"members":                       g.Members,
		"emojis":                        []any{},
		"stickers":                      []any{},
		"features":                      []string{},
		"presences":                     []any{},
		"voice_states":                  []any{},
		"threads":                       []any{},
		"stage_instances":               []any{},
		"guild_scheduled_events":        []any{},
		"unavailable":                   false,
		"member_count":                  len(g.Members),
		"large":                         false,
		"joined_at":                     Timestamp(),
		"verification_level":            0,
		"premium_tier":                  0,
		"nsfw_level":                    0,
		"mfa_level":                     0,
		"explicit_content_filter":       0,
		"default_message_notifications": 0,
		"system_channel_flags":          0,
		"afk_timeout":                   300,
		"widget_enabled":                false,
		"premium_subscription_count":    0,
		"preferred_locale":              "en-US",
	}
}
