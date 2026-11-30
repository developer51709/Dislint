package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// Config mirrors disclint.toml. Defaults are applied by Load so the rest of
// the program never has to check for empty values.
type Config struct {
	Path string `toml:"-"`
	Dir  string `toml:"-"`

	Project struct {
		Name             string   `toml:"name"`
		Adapter          string   `toml:"adapter"`
		Entry            []string `toml:"entry"`
		Workdir          string   `toml:"workdir"`
		StartupTimeoutMS int      `toml:"startup_timeout_ms"`
	} `toml:"project"`

	Discord struct {
		APIVersion int      `toml:"api_version"`
		Intents    []string `toml:"intents"`
		Shards     int      `toml:"shards"`
	} `toml:"discord"`

	Emulator struct {
		Port        int    `toml:"port"`
		Compression string `toml:"compression"`
		Clock       string `toml:"clock"`
		StrictSpec  bool   `toml:"strict_spec"`
	} `toml:"emulator"`

	World struct {
		Fixture string `toml:"fixture"`
	} `toml:"world"`

	Tests struct {
		Paths []string `toml:"paths"`
	} `toml:"tests"`

	Report struct {
		Format []string `toml:"format"`
	} `toml:"report"`
}

// Find walks up from the working directory looking for disclint.toml.
func Find(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		candidate := filepath.Join(dir, "dislint.toml")
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no disclint.toml found in %s or any parent directory", start)
		}
		dir = parent
	}
}

// Load reads a config file, applies defaults and validates it.
func Load(path string) (*Config, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	c := &Config{Path: abs, Dir: filepath.Dir(abs)}
	if _, err := toml.DecodeFile(abs, c); err != nil {
		return nil, fmt.Errorf("parse %s: %w", abs, err)
	}
	c.applyDefaults()
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Config) applyDefaults() {
	if c.Project.Adapter == "" {
		c.Project.Adapter = "generic"
	}
	if c.Project.Workdir == "" {
		c.Project.Workdir = "."
	}
	if c.Project.StartupTimeoutMS == 0 {
		c.Project.StartupTimeoutMS = 15000
	}
	if c.Discord.APIVersion == 0 {
		c.Discord.APIVersion = 10
	}
	if c.Discord.Shards == 0 {
		c.Discord.Shards = 1
	}
	if c.Emulator.Clock == "" {
		c.Emulator.Clock = "virtual"
	}
	if c.World.Fixture == "" {
		c.World.Fixture = "fixtures/example-guild.json"
	}
	if len(c.Tests.Paths) == 0 {
		c.Tests.Paths = []string{"tests/*.suite.toml"}
	}
	if len(c.Report.Format) == 0 {
		c.Report.Format = []string{"pretty"}
	}
}

// Validate rejects configurations that cannot possibly run, with messages that
// name the file and field.
func (c *Config) Validate() error {
	switch c.Project.Adapter {
	case "python", "node", "generic":
	default:
		return fmt.Errorf("%s: [project].adapter must be one of python, node, generic (got %q)", c.Path, c.Project.Adapter)
	}
	if len(c.Project.Entry) == 0 {
		return fmt.Errorf("%s: [project].entry is required, e.g. entry = [\".venv/bin/python\", \"bot.py\"]", c.Path)
	}
	if c.Emulator.Clock != "virtual" && c.Emulator.Clock != "real" {
		return fmt.Errorf("%s: [emulator].clock must be virtual or real (got %q)", c.Path, c.Emulator.Clock)
	}
	if c.Emulator.Port < 0 || c.Emulator.Port > 65535 {
		return fmt.Errorf("%s: [emulator].port must be 0-65535 (got %d)", c.Path, c.Emulator.Port)
	}
	for _, f := range c.Report.Format {
		switch f {
		case "pretty", "json":
		default:
			return fmt.Errorf("%s: [report].format supports pretty, json (got %q)", c.Path, f)
		}
	}
	return nil
}

// Resolve turns a config-relative path into an absolute one.
func (c *Config) Resolve(p string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(c.Dir, p)
}

// FixturePath is the absolute path of the world fixture.
func (c *Config) FixturePath() string { return c.Resolve(c.World.Fixture) }

// Workdir is the absolute directory the bot process runs in.
func (c *Config) Workdir() string { return c.Resolve(c.Project.Workdir) }

// HasFormat reports whether a reporter was requested.
func (c *Config) HasFormat(name string) bool {
	for _, f := range c.Report.Format {
		if f == name {
			return true
		}
	}
	return false
}

// IntentNames is the declared intent list, upper-cased for display.
func (c *Config) IntentNames() []string {
	out := make([]string, 0, len(c.Discord.Intents))
	for _, i := range c.Discord.Intents {
		out = append(out, strings.ToUpper(i))
	}
	return out
}
