package emulator

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dislint/dislint/internal/world"
)

// handleREST wraps the router with trace recording so every request the bot
// makes is available as evidence.
func (e *Emulator) handleREST(rw http.ResponseWriter, r *http.Request) {
	start := time.Now()
	path := normalizePath(r.URL.Path)
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))

	call := Call{Seq: e.trace.NextSeq(), Method: r.Method, Path: path, At: start}
	if len(body) > 0 {
		var m map[string]any
		if json.Unmarshal(body, &m) == nil {
			call.ReqBody = m
		} else {
			call.RawBody = string(body)
		}
	}

	status, resp := e.route(r, path, body)
	if e.opts.DebugLog != nil {
		fmt.Fprintf(e.opts.DebugLog, "dislint: %s %s -> %d\n", r.Method, path, status)
	}
	call.Status = status
	call.DurationMS = time.Since(start).Milliseconds()
	if resp != nil {
		if b, err := json.Marshal(resp); err == nil {
			var m map[string]any
			if json.Unmarshal(b, &m) == nil {
				call.RespBody = m
			}
		}
	}
	e.trace.AddCall(call)

	writeJSON(rw, status, resp)
}

func (e *Emulator) route(r *http.Request, path string, body []byte) (int, any) {
	if r.Method == http.MethodGet {
		switch path {
		case "/gateway":
			return http.StatusOK, map[string]any{"url": e.GatewayURL()}
		case "/gateway/bot":
			return http.StatusOK, map[string]any{
				"url":    e.GatewayURL(),
				"shards": 1,
				"session_start_limit": map[string]any{
					"total": 1000, "remaining": 999, "reset_after": 14400000, "max_concurrency": 1,
				},
			}
		}
	}

	if !e.authorized(r) {
		return http.StatusUnauthorized, apiError(0, "401: Unauthorized")
	}

	if r.Method == http.MethodGet {
		switch path {
		case "/users/@me":
			return http.StatusOK, e.world.Bot
		case "/users/@me/guilds":
			return http.StatusOK, e.userGuilds()
		case "/applications/@me", "/oauth2/applications/@me":
			return http.StatusOK, e.application()
		}
	}

	segs := splitPath(path)
	if len(segs) == 0 {
		return http.StatusNotFound, apiError(0, "404: Not Found")
	}
	switch segs[0] {
	case "guilds":
		if len(segs) < 2 {
			return http.StatusNotFound, apiError(0, "404: Not Found")
		}
		return e.guildRoutes(r, segs, body)
	case "channels":
		if len(segs) < 2 {
			return http.StatusNotFound, apiError(0, "404: Not Found")
		}
		return e.channelRoutes(r, segs, body)
	case "interactions":
		if len(segs) >= 4 && segs[3] == "callback" && r.Method == http.MethodPost {
			return http.StatusNoContent, nil
		}
	}
	return http.StatusNotFound, apiError(0, "404: Not Found")
}

func (e *Emulator) authorized(r *http.Request) bool {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	for _, prefix := range []string{"Bot ", "Bearer "} {
		if strings.HasPrefix(h, prefix) {
			h = strings.TrimSpace(strings.TrimPrefix(h, prefix))
			break
		}
	}
	return e.tokenOK(h)
}

func (e *Emulator) userGuilds() []map[string]any {
	out := make([]map[string]any, 0, len(e.world.Guilds))
	for _, g := range e.world.Guilds {
		out = append(out, map[string]any{
			"id":          g.ID,
			"name":        g.Name,
			"icon":        g.Icon,
			"owner":       g.OwnerID == e.world.BotID(),
			"permissions": world.FormatPermissions(world.PermAdministrator),
			"features":    []string{},
		})
	}
	return out
}

func (e *Emulator) application() map[string]any {
	return map[string]any{
		"id":                     e.world.BotID(),
		"name":                   "DislintBot",
		"icon":                   nil,
		"description":            "",
		"bot_public":             true,
		"bot_require_code_grant": false,
		"verify_key":             "",
		"owner":                  e.world.Bot,
		"flags":                  0,
	}
}

func (e *Emulator) guildRoutes(r *http.Request, segs []string, body []byte) (int, any) {
	g := e.world.Guild(segs[1])
	if g == nil {
		return http.StatusNotFound, apiError(10004, "Unknown Guild")
	}
	if len(segs) == 2 {
		if r.Method == http.MethodGet {
			return http.StatusOK, g.Payload()
		}
		return http.StatusMethodNotAllowed, apiError(0, "405: Method Not Allowed")
	}

	switch segs[2] {
	case "channels":
		if r.Method == http.MethodGet {
			list := g.Channels
			if list == nil {
				list = []world.Channel{}
			}
			return http.StatusOK, list
		}
	case "roles":
		if r.Method == http.MethodGet {
			return http.StatusOK, g.Roles
		}
	case "members":
		switch {
		case len(segs) == 3 && r.Method == http.MethodGet:
			list := g.Members
			if list == nil {
				list = []world.Member{}
			}
			return http.StatusOK, list
		case len(segs) == 4 && r.Method == http.MethodGet:
			m := g.MemberRef(segs[3])
			if m == nil {
				return http.StatusNotFound, apiError(10007, "Unknown Member")
			}
			return http.StatusOK, m
		}
	case "bans":
		if len(segs) == 3 && r.Method == http.MethodGet {
			return http.StatusOK, []any{}
		}
		if len(segs) == 4 && (r.Method == http.MethodPut || r.Method == http.MethodDelete) {
			if !e.world.BotCan(g, nil, world.PermBanMembers) {
				return http.StatusForbidden, apiError(50013, "Missing Permissions")
			}
			return http.StatusNoContent, nil
		}
	}
	return http.StatusNotFound, apiError(0, "404: Not Found")
}

func (e *Emulator) channelRoutes(r *http.Request, segs []string, body []byte) (int, any) {
	g, ch := e.world.ChannelByID(segs[1])
	if ch == nil {
		return http.StatusNotFound, apiError(10003, "Unknown Channel")
	}
	if len(segs) == 2 && r.Method == http.MethodGet {
		return http.StatusOK, ch
	}
	if len(segs) < 3 {
		return http.StatusNotFound, apiError(0, "404: Not Found")
	}

	switch segs[2] {
	case "messages":
		if len(segs) == 3 {
			switch r.Method {
			case http.MethodGet:
				return http.StatusOK, e.channelHistory(ch.ID, r.URL.Query().Get("limit"))
			case http.MethodPost:
				return e.postMessage(g, ch, body)
			}
		}
		if len(segs) == 4 {
			msg := e.world.Message(segs[3])
			if msg == nil {
				return http.StatusNotFound, apiError(10008, "Unknown Message")
			}
			switch r.Method {
			case http.MethodGet:
				return http.StatusOK, msg
			case http.MethodDelete:
				if !e.world.BotCan(g, ch, world.PermManageMessages) {
					return http.StatusForbidden, apiError(50013, "Missing Permissions")
				}
				return http.StatusNoContent, nil
			}
		}
	case "typing":
		if r.Method == http.MethodPost {
			return http.StatusNoContent, nil
		}
	}
	return http.StatusNotFound, apiError(0, "404: Not Found")
}

func (e *Emulator) channelHistory(channelID, limitParam string) []*world.Message {
	msgs := e.world.MessagesIn(channelID)
	limit := 50
	if n, err := strconv.Atoi(limitParam); err == nil && n > 0 && n <= 100 {
		limit = n
	}
	// Discord returns newest first.
	out := make([]*world.Message, 0, limit)
	for i := len(msgs) - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, msgs[i])
	}
	return out
}

type messageInput struct {
	Content          string                  `json:"content"`
	TTS              bool                    `json:"tts"`
	Embeds           []any                   `json:"embeds"`
	Components       []any                   `json:"components"`
	MessageReference *world.MessageReference `json:"message_reference"`
	AllowedMentions  map[string]any          `json:"allowed_mentions"`
	Nonce            any                     `json:"nonce"`
}

func (e *Emulator) postMessage(g *world.Guild, ch *world.Channel, body []byte) (int, any) {
	var in messageInput
	if len(body) > 0 {
		if err := json.Unmarshal(body, &in); err != nil {
			return http.StatusBadRequest, apiError(50109, "The request body contains invalid JSON.")
		}
	}
	if strings.TrimSpace(in.Content) == "" && len(in.Embeds) == 0 && len(in.Components) == 0 {
		return http.StatusBadRequest, apiError(50006, "Cannot send an empty message")
	}
	if !e.world.BotCan(g, ch, world.PermSendMessages) {
		return http.StatusForbidden, apiError(50013, "Missing Permissions")
	}

	msg := e.world.AddMessage(&world.Message{
		ChannelID:  ch.ID,
		GuildID:    g.ID,
		Author:     *e.world.Bot,
		Content:    in.Content,
		TTS:        in.TTS,
		Embeds:     in.Embeds,
		Components: in.Components,
		Reference:  in.MessageReference,
	})
	// Discord echoes a created message back over the gateway; emulating that
	// is what lets a suite assert on what other members would observe.
	e.Dispatch("MESSAGE_CREATE", msg)
	return http.StatusOK, msg
}
