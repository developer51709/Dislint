package engine

import (
	"context"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/dislint/dislint/internal/adapter"
	"github.com/dislint/dislint/internal/config"
	"github.com/dislint/dislint/internal/emulator"
	"github.com/dislint/dislint/internal/world"
)

type Options struct {
	Config  *config.Config
	Suites  []*config.Suite
	Filter  string
	Output  io.Writer
	Verbose bool
}

type TestResult struct {
	Suite      string          `json:"suite"`
	Name       string          `json:"name"`
	Passed     bool            `json:"passed"`
	DurationMS int64           `json:"duration_ms"`
	Failures   []string        `json:"failures,omitempty"`
	Calls      []emulator.Call `json:"calls,omitempty"`
}

type SuiteResult struct {
	Name  string       `json:"name"`
	Tests []TestResult `json:"tests"`
}

type Result struct {
	Started    time.Time              `json:"started"`
	DurationMS int64                  `json:"duration_ms"`
	StartupMS  int64                  `json:"startup_ms"`
	Adapter    string                 `json:"adapter"`
	Tier       string                 `json:"tier"`
	Emulator   string                 `json:"emulator"`
	Suites     []SuiteResult          `json:"suites"`
	Trace      emulator.TraceSnapshot `json:"trace"`
}

// Counts reports passed and failed test totals.
func (r *Result) Counts() (passed, failed int) {
	for _, s := range r.Suites {
		for _, t := range s.Tests {
			if t.Passed {
				passed++
			} else {
				failed++
			}
		}
	}
	return
}

type runner struct {
	cfg   *config.Config
	world *world.World
	emu   *emulator.Emulator
}

// Run boots one isolated emulated Discord, launches the bot against it and
// executes every suite in that single session.
func Run(ctx context.Context, opts Options) (*Result, error) {
	cfg := opts.Config
	res := &Result{Started: time.Now(), Adapter: cfg.Project.Adapter}

	w, err := world.LoadFixture(cfg.FixturePath())
	if err != nil {
		return nil, err
	}

	var debug io.Writer
	if opts.Verbose {
		debug = opts.Output
	}
	emu := emulator.New(w, emulator.Options{
		Port:     cfg.Emulator.Port,
		Clock:    cfg.Emulator.Clock,
		Strict:   cfg.Emulator.StrictSpec,
		DebugLog: debug,
	})
	if err := emu.Start(); err != nil {
		return nil, err
	}
	defer emu.Close()
	res.Emulator = emu.BaseURL()

	shimRoot, err := os.MkdirTemp("", "dislint-shims-")
	if err != nil {
		return nil, fmt.Errorf("create shim dir: %w", err)
	}
	defer os.RemoveAll(shimRoot)

	launch, err := adapter.Prepare(
		adapter.Spec{
			Kind:    adapter.Kind(cfg.Project.Adapter),
			Entry:   cfg.Project.Entry,
			Workdir: cfg.Workdir(),
		},
		adapter.Env{
			APIBase:     emu.BaseURL() + "/api",
			EmulatorURL: emu.BaseURL(),
			GatewayURL:  emu.GatewayURL(),
			RunID:       fmt.Sprintf("run-%d", time.Now().UnixNano()),
			Clock:       cfg.Emulator.Clock,
		},
		shimRoot,
	)
	if err != nil {
		return nil, err
	}
	res.Tier = launch.Tier

	bot, err := startBot(launch, cfg, w.Token)
	if err != nil {
		return nil, err
	}
	defer bot.Stop()

	timeout := time.Duration(cfg.Project.StartupTimeoutMS) * time.Millisecond
	if err := bot.WaitReady(ctx, emu.Ready(), timeout); err != nil {
		return nil, fmt.Errorf("%w\n--- bot output ---\n%s", err, bot.Output())
	}
	res.StartupMS = time.Since(res.Started).Milliseconds()
	if opts.Verbose {
		fmt.Fprintf(opts.Output, "dislint: bot identified after %dms (adapter %s, %s)\n", res.StartupMS, res.Adapter, launch.Tier)
	}

	r := &runner{cfg: cfg, world: w, emu: emu}
	for _, suite := range opts.Suites {
		sr := SuiteResult{Name: suite.Name}
		for _, test := range suite.Tests {
			if !matchFilter(opts.Filter, suite, test) {
				continue
			}
			sr.Tests = append(sr.Tests, r.runTest(ctx, suite, test))
		}
		if len(sr.Tests) > 0 {
			res.Suites = append(res.Suites, sr)
		}
	}

	res.DurationMS = time.Since(res.Started).Milliseconds()
	res.Trace = emu.Trace().Snapshot()

	if opts.Verbose {
		if out := bot.Output(); out != "" {
			fmt.Fprintf(opts.Output, "\n--- bot output ---\n%s\n", out)
		}
	}

	bot.Stop()
	return res, nil
}

func matchFilter(filter string, suite *config.Suite, test config.Test) bool {
	if filter == "" {
		return true
	}
	if key, value, ok := strings.Cut(filter, "="); ok {
		switch key {
		case "kind":
			return strings.EqualFold(suite.Kind, value) || strings.EqualFold(test.Kind, value)
		case "suite":
			return strings.Contains(strings.ToLower(suite.Name), strings.ToLower(value))
		}
		return false
	}
	needle := strings.ToLower(filter)
	return strings.Contains(strings.ToLower(suite.Name), needle) ||
		strings.Contains(strings.ToLower(test.Name), needle)
}

func (r *runner) runTest(ctx context.Context, suite *config.Suite, test config.Test) TestResult {
	start := time.Now()
	res := TestResult{Suite: suite.Name, Name: test.Name}
	guild := r.world.DefaultGuild()
	if guild == nil {
		res.Failures = append(res.Failures, "fixture defines no guilds")
	}

	for _, step := range test.Steps {
		if guild == nil {
			break
		}
		if step.Dispatch != nil {
			if err := r.dispatch(guild, step.Dispatch); err != nil {
				res.Failures = append(res.Failures, err.Error())
				break
			}
			continue
		}
		if failures := r.await(guild, step.Expect, start); len(failures) > 0 {
			res.Failures = append(res.Failures, failures...)
			break
		}
	}

	res.DurationMS = time.Since(start).Milliseconds()
	res.Passed = len(res.Failures) == 0
	if !res.Passed {
		for _, c := range r.emu.Trace().Calls() {
			if c.At.After(start) {
				res.Calls = append(res.Calls, c)
			}
		}
	}
	return res
}

func (r *runner) dispatch(g *world.Guild, d *config.Dispatch) error {
	ch := g.ChannelRef(d.Channel)
	if ch == nil {
		return fmt.Errorf("unknown channel %q in fixture (channels: %s)", d.Channel, channelNames(g))
	}

	switch strings.ToUpper(d.Event) {
	case "MESSAGE_CREATE":
		var author world.User
		if m := g.MemberRef(d.Author); m != nil {
			author = m.User
		} else if m := g.MemberRef("user"); m != nil {
			author = m.User
		} else {
			return fmt.Errorf("unknown author %q in fixture", d.Author)
		}
		msg := r.world.AddMessage(&world.Message{
			ChannelID: ch.ID,
			GuildID:   g.ID,
			Author:    author,
			Content:   d.Content,
		})
		r.emu.Dispatch("MESSAGE_CREATE", msg)
		return nil

	case "INTERACTION_CREATE":
		return r.dispatchInteraction(g, ch, d)

	default:
		return fmt.Errorf("unsupported dispatch event %q (M0 supports MESSAGE_CREATE and INTERACTION_CREATE)", d.Event)
	}
}

func (r *runner) dispatchInteraction(g *world.Guild, ch *world.Channel, d *config.Dispatch) error {
	ref := d.User
	if ref == "" {
		ref = d.Author
	}
	actor := g.MemberRef(ref)
	if actor == nil {
		return fmt.Errorf("unknown user %q in fixture", ref)
	}

	options := make([]any, 0, len(d.Options)+1)
	if d.Target != "" {
		target := g.MemberRef(d.Target)
		if target == nil {
			return fmt.Errorf("unknown target %q in fixture", d.Target)
		}
		options = append(options, map[string]any{"name": "target", "type": 6, "value": target.User.ID})
	}
	for name, value := range d.Options {
		options = append(options, map[string]any{"name": name, "type": 3, "value": value})
	}

	payload := map[string]any{
		"id":             r.world.NextID(),
		"application_id": r.world.BotID(),
		"type":           2, // APPLICATION_COMMAND
		"token":          "dislint-" + r.world.NextID(),
		"version":        1,
		"guild_id":       g.ID,
		"channel_id":     ch.ID,
		"member": map[string]any{
			"user":      actor.User,
			"roles":     actor.Roles,
			"joined_at": actor.JoinedAt,
			"deaf":      false,
			"mute":      false,
			"flags":     0,
			"pending":   false,
		},
		"channel": ch,
		"data": map[string]any{
			"id":      "900000000000000099",
			"name":    d.Command,
			"type":    1,
			"options": options,
		},
		"locale":          "en-US",
		"app_permissions": world.FormatPermissions(^uint64(0)),
	}
	r.emu.Dispatch("INTERACTION_CREATE", payload)
	return nil
}

// await polls the recorded calls until the expectation holds or the step's
// within_ms budget expires.
func (r *runner) await(g *world.Guild, e *config.Expect, since time.Time) []string {
	if e == nil {
		return nil
	}
	timeout := time.Duration(e.WithinMS) * time.Millisecond
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	deadline := since.Add(timeout)

	// Give the bot a moment to act before the first check.
	time.Sleep(20 * time.Millisecond)
	for {
		failures := r.check(g, e, since)
		if len(failures) == 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return failures
		}
		time.Sleep(40 * time.Millisecond)
	}
}

func (r *runner) check(g *world.Guild, e *config.Expect, since time.Time) []string {
	var failures []string

	calls := make([]emulator.Call, 0)
	for _, c := range r.emu.Trace().Calls() {
		if c.At.After(since) {
			calls = append(calls, c)
		}
	}

	specs := append([]config.CallExpect{}, e.RestCalls...)
	for _, pattern := range e.ReplyMatches {
		specs = append(specs, config.CallExpect{
			Method:         "POST",
			Path:           "/channels/{channel}/messages",
			ContentMatches: pattern,
		})
	}

	for _, spec := range specs {
		matched := 0
		for _, c := range calls {
			if callMatches(g, spec, c) {
				matched++
			}
		}
		want := spec.Count
		if want == 0 {
			want = 1
		}
		if matched < want {
			failures = append(failures, fmt.Sprintf(
				"expected %d × %s %s, saw %d%s",
				want, orAny(spec.Method), spec.Path, matched, describeCalls(calls),
			))
		}
	}

	if e.NoRestCalls && len(calls) > 0 {
		failures = append(failures, fmt.Sprintf("expected no REST calls, saw %d%s", len(calls), describeCalls(calls)))
	}
	if e.MaxCalls > 0 && len(calls) > e.MaxCalls {
		failures = append(failures, fmt.Sprintf("expected at most %d REST calls, saw %d%s", e.MaxCalls, len(calls), describeCalls(calls)))
	}
	return failures
}

func callMatches(g *world.Guild, spec config.CallExpect, c emulator.Call) bool {
	if spec.Method != "" && !strings.EqualFold(spec.Method, c.Method) {
		return false
	}
	if spec.Path != "" && !pathMatches(spec.Path, c.Path) {
		return false
	}
	if spec.ContentMatches != "" {
		content, _ := c.ReqBody["content"].(string)
		if !globMatch(spec.ContentMatches, content) {
			return false
		}
	}
	// A request that the emulator rejected is not evidence of correct
	// behaviour, so the default is any 2xx rather than any status.
	if spec.Status != 0 {
		return c.Status == spec.Status
	}
	return c.Status >= 200 && c.Status < 300
}

// pathMatches compares a recorded path against a suite pattern. Suite patterns
// name fixture objects ({guild}, {channel}, {user}, {bot}) rather than raw IDs
// so they stay readable and fixture-independent.
func pathMatches(pattern, actual string) bool {
	re := regexp.QuoteMeta(pattern)
	re = strings.ReplaceAll(re, `\{guild\}`, `[0-9]+`)
	re = strings.ReplaceAll(re, `\{channel\}`, `[0-9]+`)
	re = strings.ReplaceAll(re, `\{user\}`, `[0-9]+`)
	re = strings.ReplaceAll(re, `\{bot\}`, `[0-9]+`)
	re = strings.ReplaceAll(re, `\{message\}`, `[0-9]+`)
	re = strings.ReplaceAll(re, `\{id\}`, `[0-9]+`)
	compiled, err := regexp.Compile("^" + re + "$")
	if err != nil {
		return pattern == actual
	}
	return compiled.MatchString(actual)
}

// globMatch is a case-insensitive substring test, or a glob when the pattern
// contains * or ?.
func globMatch(pattern, value string) bool {
	p := strings.ToLower(pattern)
	v := strings.ToLower(value)
	if !strings.ContainsAny(p, "*?") {
		return strings.Contains(v, p)
	}
	var b strings.Builder
	b.WriteString("^")
	for _, r := range p {
		switch r {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteString(".")
		default:
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	b.WriteString("$")
	compiled, err := regexp.Compile(b.String())
	if err != nil {
		return false
	}
	return compiled.MatchString(v)
}

func describeCalls(calls []emulator.Call) string {
	if len(calls) == 0 {
		return " (no REST calls recorded)"
	}
	var b strings.Builder
	limit := len(calls)
	if limit > 5 {
		limit = 5
	}
	for i := 0; i < limit; i++ {
		c := calls[i]
		b.WriteString(fmt.Sprintf("\n        %s %s → %d", c.Method, c.Path, c.Status))
		if content, ok := c.ReqBody["content"].(string); ok && content != "" {
			b.WriteString(fmt.Sprintf(" content=%q", content))
		}
	}
	if len(calls) > limit {
		b.WriteString(fmt.Sprintf("\n        … %d more", len(calls)-limit))
	}
	return b.String()
}

func channelNames(g *world.Guild) string {
	names := make([]string, 0, len(g.Channels))
	for _, c := range g.Channels {
		names = append(names, "#"+c.Name)
	}
	return strings.Join(names, ", ")
}

func orAny(v string) string {
	if v == "" {
		return "ANY"
	}
	return strings.ToUpper(v)
}
