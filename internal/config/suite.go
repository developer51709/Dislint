package config

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/BurntSushi/toml"
)

// Suite is one *.suite.toml file: a named group of tests that share a kind.
type Suite struct {
	Name  string `toml:"suite"`
	Kind  string `toml:"kind"`
	Path  string `toml:"-"`
	Tests []Test `toml:"test"`
}

// Test is one scenario: an ordered list of dispatch/expect steps.
type Test struct {
	Name  string `toml:"name"`
	Kind  string `toml:"kind"`
	Steps []Step `toml:"step"`
}

// Step either injects an event into the emulator or asserts on what the bot
// did in response. Exactly one field must be set.
type Step struct {
	Dispatch *Dispatch `toml:"dispatch"`
	Expect   *Expect   `toml:"expect"`
}

type Dispatch struct {
	Event   string         `toml:"event"`
	Channel string         `toml:"channel"`
	Author  string         `toml:"author"`
	Content string         `toml:"content"`
	Command string         `toml:"command"`
	Target  string         `toml:"target"`
	User    string         `toml:"user"`
	Options map[string]any `toml:"options"`
}

type Expect struct {
	RestCalls    []CallExpect `toml:"rest_calls"`
	NoRestCalls  bool         `toml:"no_rest_calls"`
	ReplyMatches []string     `toml:"reply_matches"`
	MaxCalls     int          `toml:"max_calls"`
	WithinMS     int          `toml:"within_ms"`
}

// CallExpect describes one expected REST call. Path supports {guild},
// {channel}, {user} and {bot} placeholders. Status defaults to "any 2xx": a
// failed request is never evidence that the bot behaved correctly.
type CallExpect struct {
	Method         string `toml:"method"`
	Path           string `toml:"path"`
	ContentMatches string `toml:"content_matches"`
	Count          int    `toml:"count"`
	Status         int    `toml:"status"`
}

// LoadSuite reads and validates a single suite file.
func LoadSuite(path string) (*Suite, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	s := &Suite{Path: abs}
	if _, err := toml.DecodeFile(abs, s); err != nil {
		return nil, fmt.Errorf("parse suite %s: %w", abs, err)
	}
	if s.Name == "" {
		s.Name = filepath.Base(filepath.Dir(abs))
	}
	if len(s.Tests) == 0 {
		return nil, fmt.Errorf("suite %s defines no [[test]] blocks", abs)
	}
	for i, t := range s.Tests {
		if t.Name == "" {
			return nil, fmt.Errorf("suite %s: test %d has no name", abs, i+1)
		}
		if len(t.Steps) == 0 {
			return nil, fmt.Errorf("suite %s: test %q has no steps", abs, t.Name)
		}
		for j, st := range t.Steps {
			if (st.Dispatch == nil) == (st.Expect == nil) {
				return nil, fmt.Errorf("suite %s: test %q step %d needs exactly one of dispatch or expect", abs, t.Name, j+1)
			}
		}
	}
	return s, nil
}

// LoadSuites expands glob patterns (relative to dir) and loads every match.
func LoadSuites(dir string, patterns []string) ([]*Suite, error) {
	seen := map[string]bool{}
	var paths []string
	for _, pat := range patterns {
		if !filepath.IsAbs(pat) {
			pat = filepath.Join(dir, pat)
		}
		matches, err := filepath.Glob(pat)
		if err != nil {
			return nil, fmt.Errorf("bad test pattern %q: %w", pat, err)
		}
		if len(matches) == 0 {
			return nil, fmt.Errorf("no test suites matched %q", pat)
		}
		for _, m := range matches {
			if !seen[m] {
				seen[m] = true
				paths = append(paths, m)
			}
		}
	}
	sort.Strings(paths)

	suites := make([]*Suite, 0, len(paths))
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			return nil, err
		}
		s, err := LoadSuite(p)
		if err != nil {
			return nil, err
		}
		suites = append(suites, s)
	}
	return suites, nil
}
