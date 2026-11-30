package emulator

import (
	"sync"
	"time"
)

// Call is one REST request the bot made, with enough detail to explain a
// failure without re-running the test.
type Call struct {
	Seq        int            `json:"seq"`
	Method     string         `json:"method"`
	Path       string         `json:"path"`
	Status     int            `json:"status"`
	ReqBody    map[string]any `json:"req_body,omitempty"`
	RespBody   map[string]any `json:"resp_body,omitempty"`
	RawBody    string         `json:"raw_body,omitempty"`
	DurationMS int64          `json:"duration_ms"`
	At         time.Time      `json:"at"`
}

// Frame is one gateway message, in either direction.
type Frame struct {
	Seq       int            `json:"seq"`
	Direction string         `json:"direction"` // "in" (bot -> emulator) or "out"
	Op        int            `json:"op"`
	Type      string         `json:"t,omitempty"`
	Data      map[string]any `json:"d,omitempty"`
	At        time.Time      `json:"at"`
}

type TraceSnapshot struct {
	Started time.Time `json:"started"`
	Calls   []Call    `json:"calls"`
	Frames  []Frame   `json:"frames"`
}

// Trace records everything that crossed the emulator boundary. It is the
// evidence a failing test reports, and the input to `dislint replay` later.
type Trace struct {
	mu      sync.Mutex
	seq     int
	started time.Time
	calls   []Call
	frames  []Frame
}

func NewTrace() *Trace {
	return &Trace{started: time.Now()}
}

// NextSeq reserves a sequence number so calls and frames share one timeline.
func (t *Trace) NextSeq() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.seq++
	return t.seq
}

func (t *Trace) AddCall(c Call) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.calls = append(t.calls, c)
}

func (t *Trace) AddFrame(f Frame) {
	if f.Data == nil {
		f.Data = map[string]any{}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.frames = append(t.frames, f)
}

// Calls returns a snapshot of recorded REST calls, oldest first.
func (t *Trace) Calls() []Call {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]Call, len(t.calls))
	copy(out, t.calls)
	return out
}

// Frames returns a snapshot of recorded gateway frames.
func (t *Trace) Frames() []Frame {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]Frame, len(t.frames))
	copy(out, t.frames)
	return out
}

func (t *Trace) Snapshot() TraceSnapshot {
	return TraceSnapshot{Started: t.started, Calls: t.Calls(), Frames: t.Frames()}
}
