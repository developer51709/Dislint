package world

import "strconv"

// Permission bits used by the emulator. Names follow Discord's documented
// permission identifiers so fixtures can be authored in terms of them.
const (
	PermCreateInstantInvite uint64 = 1 << 0
	PermKickMembers         uint64 = 1 << 1
	PermBanMembers          uint64 = 1 << 2
	PermAdministrator       uint64 = 1 << 3
	PermManageChannels      uint64 = 1 << 4
	PermManageGuild         uint64 = 1 << 5
	PermAddReactions        uint64 = 1 << 6
	PermViewAuditLog        uint64 = 1 << 7
	PermViewChannel         uint64 = 1 << 10
	PermSendMessages        uint64 = 1 << 11
	PermManageMessages      uint64 = 1 << 13
	PermEmbedLinks          uint64 = 1 << 14
	PermAttachFiles         uint64 = 1 << 15
	PermReadMessageHistory  uint64 = 1 << 16
	PermMentionEveryone     uint64 = 1 << 17
	PermManageRoles         uint64 = 1 << 28
	PermManageWebhooks      uint64 = 1 << 29
)

var permNames = map[string]uint64{
	"CREATE_INSTANT_INVITE": PermCreateInstantInvite,
	"KICK_MEMBERS":          PermKickMembers,
	"BAN_MEMBERS":           PermBanMembers,
	"ADMINISTRATOR":         PermAdministrator,
	"MANAGE_CHANNELS":       PermManageChannels,
	"MANAGE_GUILD":          PermManageGuild,
	"ADD_REACTIONS":         PermAddReactions,
	"VIEW_AUDIT_LOG":        PermViewAuditLog,
	"VIEW_CHANNEL":          PermViewChannel,
	"SEND_MESSAGES":         PermSendMessages,
	"MANAGE_MESSAGES":       PermManageMessages,
	"EMBED_LINKS":           PermEmbedLinks,
	"ATTACH_FILES":          PermAttachFiles,
	"READ_MESSAGE_HISTORY":  PermReadMessageHistory,
	"MENTION_EVERYONE":      PermMentionEveryone,
	"MANAGE_ROLES":          PermManageRoles,
	"MANAGE_WEBHOOKS":       PermManageWebhooks,
}

// ParsePermissions turns ["SEND_MESSAGES", ...] into a bitfield. Unknown names
// are ignored so a fixture written against a newer Discord still loads.
func ParsePermissions(names []string) uint64 {
	var bits uint64
	for _, n := range names {
		if b, ok := permNames[n]; ok {
			bits |= b
		}
	}
	return bits
}

// FormatPermissions renders a bitfield the way the API does: a decimal string.
func FormatPermissions(bits uint64) string {
	return strconv.FormatUint(bits, 10)
}

func parsePermissionString(s string) uint64 {
	if s == "" {
		return 0
	}
	v, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return 0
	}
	return v
}

// Effective computes a member's permissions in a channel using Discord's
// precedence: base role union, owner/administrator bypass, then channel
// overwrites applied in the order @everyone, roles, member.
func (w *World) Effective(g *Guild, c *Channel, m *Member) uint64 {
	if g == nil || m == nil {
		return 0
	}
	var base uint64
	everyoneID := g.ID
	for _, r := range g.Roles {
		if r.ID == everyoneID {
			base |= parsePermissionString(r.Permissions)
		}
	}
	for _, rid := range m.Roles {
		if rid == everyoneID {
			continue
		}
		if r := g.RoleRef(rid); r != nil {
			base |= parsePermissionString(r.Permissions)
		}
	}

	if g.OwnerID == m.User.ID || base&PermAdministrator != 0 {
		return ^uint64(0)
	}

	if c != nil {
		// A single overwrite entry per target is what Discord stores, so this
		// is a lookup rather than a per-permission merge across duplicates.
		for _, ow := range c.Overwrites {
			if ow.Type == 0 && ow.ID == everyoneID {
				base &^= parsePermissionString(ow.Deny)
				base |= parsePermissionString(ow.Allow)
			}
		}
		for _, rid := range m.Roles {
			for _, ow := range c.Overwrites {
				if ow.Type == 0 && ow.ID == rid {
					base &^= parsePermissionString(ow.Deny)
					base |= parsePermissionString(ow.Allow)
				}
			}
		}
		for _, ow := range c.Overwrites {
			if ow.Type == 1 && ow.ID == m.User.ID {
				base &^= parsePermissionString(ow.Deny)
				base |= parsePermissionString(ow.Allow)
			}
		}
	}
	return base
}

// Can reports whether the member holds the permission in the channel.
func (w *World) Can(g *Guild, c *Channel, m *Member, perm uint64) bool {
	return w.Effective(g, c, m)&perm != 0
}

// HasPermission reports whether the bot may act in a channel.
func (w *World) BotCan(g *Guild, c *Channel, perm uint64) bool {
	return w.Can(g, c, w.BotMember(g), perm)
}
