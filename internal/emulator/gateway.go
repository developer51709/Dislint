package emulator

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

// bufferedEvent is kept per session so a RESUME can replay what was missed.
type bufferedEvent struct {
	T    string
	Data any
	S    int
}

type session struct {
	emu  *Emulator
	conn *websocket.Conn
	out  chan []byte

	compress bool
	zw       *zlib.Writer
	zbuf     bytes.Buffer

	mu         sync.Mutex
	seq        int
	buffer     []bufferedEvent
	identified bool
	sessionID  string
	closed     atomic.Bool
}

func (s *session) isIdentified() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.identified
}

func (s *session) closeWith(code int, reason string) {
	if s.closed.Swap(true) {
		return
	}
	_ = s.conn.Close(websocket.StatusCode(code), reason)
}

func (e *Emulator) handleGateway(rw http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(rw, r, &websocket.AcceptOptions{
		// Bot clients do not send an Origin header; Dislint is loopback-only.
		InsecureSkipVerify: true,
	})
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(1 << 20)

	s := &session{
		emu:      e,
		conn:     conn,
		out:      make(chan []byte, 256),
		compress: r.URL.Query().Get("compress") == "zlib-stream",
	}
	if s.compress {
		zw, err := zlib.NewWriterLevel(&s.zbuf, zlib.DefaultCompression)
		if err == nil {
			s.zw = zw
		} else {
			s.compress = false
		}
	}

	e.registerSession(s)
	defer e.removeSession(s)

	ctx := r.Context()
	go s.writeLoop(ctx)

	s.sendJSON(map[string]any{
		"op": 10,
		"d":  map[string]any{"heartbeat_interval": 45000},
	})

	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		e.onPayload(s, data)
	}
}

func (s *session) writeLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case payload, ok := <-s.out:
			if !ok {
				return
			}
			if s.compress && s.zw != nil {
				s.zbuf.Reset()
				if _, err := s.zw.Write(payload); err != nil {
					return
				}
				if err := s.zw.Flush(); err != nil {
					return
				}
				frame := append([]byte(nil), s.zbuf.Bytes()...)
				if err := s.conn.Write(ctx, websocket.MessageBinary, frame); err != nil {
					return
				}
				continue
			}
			if err := s.conn.Write(ctx, websocket.MessageText, payload); err != nil {
				return
			}
		}
	}
}

func (e *Emulator) onPayload(s *session, data []byte) {
	var env struct {
		Op int             `json:"op"`
		D  json.RawMessage `json:"d"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return
	}

	var raw map[string]any
	_ = json.Unmarshal(data, &raw)
	t, _ := raw["t"].(string)
	d, _ := raw["d"].(map[string]any)
	e.trace.AddFrame(Frame{
		Seq:       e.trace.NextSeq(),
		Direction: "in",
		Op:        env.Op,
		Type:      t,
		Data:      d,
		At:        time.Now(),
	})

	switch env.Op {
	case 1: // Heartbeat
		s.sendJSON(map[string]any{"op": 11})
	case 2: // Identify
		var id struct {
			Token   string `json:"token"`
			Intents int    `json:"intents"`
			Shard   []int  `json:"shard"`
		}
		_ = json.Unmarshal(env.D, &id)
		if !e.tokenOK(id.Token) {
			if e.opts.DebugLog != nil {
				fmt.Fprintf(e.opts.DebugLog, "dislint: rejected IDENTIFY: token %q does not match the fixture token %q\n", id.Token, e.world.Token)
			}
			s.closeWith(4004, "Authentication failed.")
			return
		}
		e.identify(s)
	case 3: // Presence update: accepted, nothing to model yet.
	case 6: // Resume
		e.resume(s)
	case 8: // Request guild members
		var req struct {
			GuildID string `json:"guild_id"`
			Nonce   string `json:"nonce"`
			Limit   int    `json:"limit"`
		}
		_ = json.Unmarshal(env.D, &req)
		e.guildMembersChunk(s, req.GuildID, req.Nonce, req.Limit)
	}
}

func (e *Emulator) identify(s *session) {
	s.mu.Lock()
	if s.identified {
		s.mu.Unlock()
		s.closeWith(4005, "Already authenticated.")
		return
	}
	s.identified = true
	s.sessionID = e.world.NextID()
	s.seq = 1
	sessionID := s.sessionID
	s.mu.Unlock()

	// READY announces the guilds as unavailable and each one follows as a
	// GUILD_CREATE dispatch. Sending full guilds inline in READY is valid per
	// the spec, but discord.js waits for GUILD_CREATE packets before it marks
	// the shard ready and will drop events that arrive in between
	// ("Shard did not receive any guild packets in 15000 ms").
	unavailable := make([]any, 0, len(e.world.Guilds))
	for _, g := range e.world.Guilds {
		unavailable = append(unavailable, map[string]any{"id": g.ID, "unavailable": true})
	}

	s.sendJSON(map[string]any{
		"op": 0,
		"t":  "READY",
		"s":  1,
		"d": map[string]any{
			"v":                  10,
			"user":               e.world.Bot,
			"guilds":             unavailable,
			"session_id":         sessionID,
			"resume_gateway_url": e.GatewayURL(),
			"application":        map[string]any{"id": e.world.BotID(), "flags": 0},
			"shard":              []int{0, 1},
		},
	})

	for _, g := range e.world.Guilds {
		e.dispatchTo(s, "GUILD_CREATE", g.Payload())
	}

	e.markReady()
}

func (e *Emulator) resume(s *session) {
	s.mu.Lock()
	identified := s.identified
	sessionID := s.sessionID
	s.mu.Unlock()

	if !identified {
		// Not resumable: the client must IDENTIFY again.
		s.sendJSON(map[string]any{"op": 9, "d": false})
		return
	}

	s.mu.Lock()
	s.seq++
	seq := s.seq
	s.mu.Unlock()

	// Replaying buffered events is M1 work; M0 acknowledges the resume so a
	// reconnecting bot recovers instead of hanging.
	s.sendJSON(map[string]any{
		"op": 0, "t": "RESUMED", "s": seq,
		"d": map[string]any{"session_id": sessionID},
	})
}

func (e *Emulator) guildMembersChunk(s *session, guildID, nonce string, limit int) {
	g := e.world.Guild(guildID)
	if g == nil {
		return
	}
	members := g.Members
	if limit > 0 && limit < len(members) {
		members = members[:limit]
	}

	s.mu.Lock()
	s.seq++
	seq := s.seq
	s.mu.Unlock()

	s.sendJSON(map[string]any{
		"op": 0, "t": "GUILD_MEMBERS_CHUNK", "s": seq,
		"d": map[string]any{
			"guild_id":    guildID,
			"members":     members,
			"chunk_index": 0,
			"chunk_count": 1,
			"nonce":       nonce,
		},
	})
}
