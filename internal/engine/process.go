package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/dislint/dislint/internal/adapter"
	"github.com/dislint/dislint/internal/config"
)

// botProcess owns the bot under test: its argv, its log and its lifecycle.
//
// Readiness and exit are separate signals. Exit is broadcast by closing
// `finished` (never by sending a value), so any number of callers can observe
// it without racing or deadlocking on a single-slot channel.
type botProcess struct {
	cmd      *exec.Cmd
	log      *os.File
	logPath  string
	finished chan struct{}
	exitErr  error
	stopOnce sync.Once
}

func startBot(l *adapter.Launch, cfg *config.Config, token string) (*botProcess, error) {
	if l == nil || len(l.Argv) == 0 {
		return nil, errors.New("adapter produced an empty command")
	}

	logFile, err := os.CreateTemp("", "dislint-bot-*.log")
	if err != nil {
		return nil, fmt.Errorf("create bot log: %w", err)
	}

	cmd := exec.Command(l.Argv[0], l.Argv[1:]...)
	cmd.Dir = cfg.Workdir()
	cmd.Env = mergeEnv(os.Environ(), append(l.Env,
		"DISCORD_TOKEN="+token,
		"DISCORD_BOT_TOKEN="+token,
	))
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	configureProcess(cmd)

	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return nil, fmt.Errorf("start bot (%s): %w", strings.Join(l.Argv, " "), err)
	}

	b := &botProcess{
		cmd:      cmd,
		log:      logFile,
		logPath:  logFile.Name(),
		finished: make(chan struct{}),
	}
	go func() {
		b.exitErr = cmd.Wait()
		close(b.finished)
	}()
	return b, nil
}

// WaitReady blocks until the bot has identified, exits, or times out.
func (b *botProcess) WaitReady(ctx context.Context, ready <-chan struct{}, timeout time.Duration) error {
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case <-ready:
		return nil
	case <-b.finished:
		return fmt.Errorf("bot exited before it identified: %v", b.exitErr)
	case <-timer.C:
		return fmt.Errorf("bot did not identify within %s", timeout)
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Stop terminates the bot: SIGTERM to its process group, then a hard kill.
// Safe to call more than once, and safe after the bot has already exited.
func (b *botProcess) Stop() {
	b.stopOnce.Do(func() {
		select {
		case <-b.finished:
			// Already gone.
		default:
			if b.cmd.Process != nil {
				_ = terminateProcess(b.cmd.Process)
			}
			select {
			case <-b.finished:
			case <-time.After(3 * time.Second):
				if b.cmd.Process != nil {
					_ = b.cmd.Process.Kill()
				}
				<-b.finished
			}
		}
		if b.log != nil {
			_ = b.log.Close()
		}
	})
}

// Output returns the tail of the bot's stdout/stderr, for failure reports.
func (b *botProcess) Output() string {
	if b.logPath == "" {
		return ""
	}
	if b.log != nil {
		_ = b.log.Sync()
	}
	data, err := os.ReadFile(b.logPath)
	if err != nil {
		return ""
	}
	text := strings.TrimRight(string(data), "\n")
	if text == "" {
		return ""
	}
	lines := strings.Split(text, "\n")
	if len(lines) > 40 {
		lines = lines[len(lines)-40:]
	}
	return strings.Join(lines, "\n")
}

// mergeEnv applies overrides on top of a base environment without leaving
// duplicate keys behind (duplicates are platform-dependent to resolve).
func mergeEnv(base, overrides []string) []string {
	key := func(s string) string {
		if i := strings.IndexByte(s, '='); i >= 0 {
			return s[:i]
		}
		return s
	}
	overrideKeys := make(map[string]bool, len(overrides))
	for _, o := range overrides {
		overrideKeys[key(o)] = true
	}
	out := make([]string, 0, len(base)+len(overrides))
	for _, b := range base {
		if !overrideKeys[key(b)] {
			out = append(out, b)
		}
	}
	return append(out, overrides...)
}
