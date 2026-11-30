// Package emulator serves a local Discord: a REST API over the world model
// plus a gateway WebSocket server, on one loopback listener.
package emulator

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/dislint/dislint/internal/world"
)

type Options struct {
	Port     int
	Clock    string
	Strict   bool
	APIPath  string // e.g. "/api/v10"
	DebugLog io.Writer
}

// Emulator is one isolated emulated Discord. All state lives in World; all
// traffic is recorded in Trace.
type Emulator struct {
	world *world.World
	trace *Trace
	opts  Options

	ln  net.Listener
	srv *http.Server

	mu       sync.Mutex
	sessions map[*session]struct{}
	ready    chan struct{}
	once     sync.Once
}

func New(w *world.World, opts Options) *Emulator {
	if opts.Clock == "" {
		opts.Clock = "virtual"
	}
	return &Emulator{
		world:    w,
		trace:    NewTrace(),
		opts:     opts,
		sessions: map[*session]struct{}{},
		ready:    make(chan struct{}),
	}
}

func (e *Emulator) Start() error {
	addr := fmt.Sprintf("127.0.0.1:%d", e.opts.Port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("bind %s: %w", addr, err)
	}
	e.ln = ln
	e.srv = &http.Server{
		Handler:           e,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		_ = e.srv.Serve(ln)
	}()
	return nil
}

func (e *Emulator) BaseURL() string     { return "http://" + e.ln.Addr().String() }
func (e *Emulator) GatewayURL() string  { return "ws://" + e.ln.Addr().String() + "/gateway" }
func (e *Emulator) Addr() string        { return e.ln.Addr().String() }
func (e *Emulator) Port() int           { return e.ln.Addr().(*net.TCPAddr).Port }
func (e *Emulator) World() *world.World { return e.world }
func (e *Emulator) Trace() *Trace       { return e.trace }

// Ready is closed as soon as the first bot session has identified.
func (e *Emulator) Ready() <-chan struct{} { return e.ready }

// Identified reports how many live sessions completed IDENTIFY.
func (e *Emulator) Identified() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := 0
	for s := range e.sessions {
		if s.isIdentified() {
			n++
		}
	}
	return n
}

func (e *Emulator) markReady() { e.once.Do(func() { close(e.ready) }) }

func (e *Emulator) Close() error {
	e.mu.Lock()
	for s := range e.sessions {
		s.conn.CloseNow()
	}
	e.mu.Unlock()
	if e.srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		return e.srv.Shutdown(ctx)
	}
	return nil
}

func (e *Emulator) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/gateway" || strings.HasPrefix(r.URL.Path, "/gateway/"):
		e.handleGateway(rw, r)
	case strings.HasPrefix(r.URL.Path, "/_dislint/"):
		e.handleControl(rw, r)
	default:
		e.handleREST(rw, r)
	}
}

func (e *Emulator) handleControl(rw http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/_dislint/health":
		writeJSON(rw, http.StatusOK, map[string]any{
			"ready":    e.Identified() > 0,
			"clock":    e.opts.Clock,
			"sessions": e.Identified(),
		})
	case "/_dislint/world":
		writeJSON(rw, http.StatusOK, e.world.Snapshot())
	default:
		writeJSON(rw, http.StatusNotFound, apiError(0, "404: Not Found"))
	}
}

// Dispatch pushes a gateway event to every identified session.
func (e *Emulator) Dispatch(eventType string, data any) {
	e.mu.Lock()
	targets := make([]*session, 0, len(e.sessions))
	for s := range e.sessions {
		if s.isIdentified() {
			targets = append(targets, s)
		}
	}
	e.mu.Unlock()
	for _, s := range targets {
		e.dispatchTo(s, eventType, data)
	}
}

func (e *Emulator) dispatchTo(s *session, eventType string, data any) {
	e.dispatchToWithSeq(s, eventType, data, nil)
}

// dispatchToWithSeq sends a dispatch, optionally forcing a sequence number
// (used only when replaying the resume buffer).
func (e *Emulator) dispatchToWithSeq(s *session, eventType string, data any, seq *int) {
	s.mu.Lock()
	if seq == nil {
		s.seq++
		v := s.seq
		seq = &v
	}
	payload := map[string]any{"op": 0, "t": eventType, "s": *seq, "d": data}
	if eventType != "RESUMED" {
		s.buffer = append(s.buffer, bufferedEvent{T: eventType, Data: data, S: *seq})
		if len(s.buffer) > 200 {
			s.buffer = s.buffer[len(s.buffer)-200:]
		}
	}
	s.mu.Unlock()
	s.sendJSON(payload)
}

// sendJSON records and delivers one gateway payload.
func (s *session) sendJSON(v map[string]any) {
	op, _ := v["op"].(int)
	t, _ := v["t"].(string)
	// d is often a typed world object, not a map; normalise it so the trace
	// and `dislint inspect gateway` show the payload that actually went out.
	var d map[string]any
	switch value := v["d"].(type) {
	case map[string]any:
		d = value
	case nil:
	default:
		if b, err := json.Marshal(value); err == nil {
			_ = json.Unmarshal(b, &d)
		}
	}
	s.emu.trace.AddFrame(Frame{
		Seq:       s.emu.trace.NextSeq(),
		Direction: "out",
		Op:        op,
		Type:      t,
		Data:      d,
		At:        time.Now(),
	})
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	select {
	case s.out <- b:
	default:
	}
}

func (e *Emulator) removeSession(s *session) {
	e.mu.Lock()
	delete(e.sessions, s)
	e.mu.Unlock()
}

func (e *Emulator) registerSession(s *session) {
	e.mu.Lock()
	e.sessions[s] = struct{}{}
	e.mu.Unlock()
}

func (e *Emulator) tokenOK(token string) bool {
	token = strings.TrimSpace(token)
	return token != "" && token == e.world.Token
}

// --- shared response helpers ---

type errorBody struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func apiError(code int, msg string) errorBody { return errorBody{Code: code, Message: msg} }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-RateLimit-Limit", "5")
	w.Header().Set("X-RateLimit-Remaining", "4")
	w.Header().Set("X-RateLimit-Reset-After", "1.000")
	w.Header().Set("X-RateLimit-Bucket", "dislint")
	w.WriteHeader(status)
	if status == http.StatusNoContent || v == nil {
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}

func splitPath(p string) []string {
	trimmed := strings.Trim(p, "/")
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "/")
}

func normalizePath(p string) string {
	for _, prefix := range []string{"/api/v10", "/api/v9", "/api/v8", "/api"} {
		if p == prefix {
			return "/"
		}
		if strings.HasPrefix(p, prefix+"/") {
			return strings.TrimPrefix(p, prefix)
		}
	}
	return p
}
