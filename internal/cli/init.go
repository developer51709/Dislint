package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func cmdInit(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".", "project directory to scaffold")
	force := fs.Bool("force", false, "overwrite an existing disclint.toml")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	root, err := filepath.Abs(*dir)
	if err != nil {
		fmt.Fprintf(stderr, "dislint: %v\n", err)
		return 2
	}

	cfgPath := filepath.Join(root, "dislint.toml")
	if _, err := os.Stat(cfgPath); err == nil && !*force {
		fmt.Fprintf(stderr, "dislint: %s already exists (use --force to overwrite)\n", cfgPath)
		return 2
	}

	adapterKind, entry := detectAdapter(root)
	written := make([]string, 0, 3)

	files := []struct {
		path    string
		content string
		skip    bool
	}{
		{path: cfgPath, content: configTemplate(filepath.Base(root), adapterKind, entry), skip: false},
		{path: filepath.Join(root, "fixtures", "example-guild.json"), content: exampleFixture, skip: !*force},
		{path: filepath.Join(root, "tests", "ping.suite.toml"), content: exampleSuite, skip: !*force},
	}

	for _, f := range files {
		if f.skip {
			if _, err := os.Stat(f.path); err == nil {
				continue
			}
		}
		if err := os.MkdirAll(filepath.Dir(f.path), 0o755); err != nil {
			fmt.Fprintf(stderr, "dislint: %v\n", err)
			return 3
		}
		if err := os.WriteFile(f.path, []byte(f.content), 0o644); err != nil {
			fmt.Fprintf(stderr, "dislint: %v\n", err)
			return 3
		}
		written = append(written, f.path)
	}

	fmt.Fprintf(stdout, "detected adapter: %s (entry: %s)\n", adapterKind, strings.Join(entry, " "))
	for _, p := range written {
		rel, _ := filepath.Rel(root, p)
		fmt.Fprintf(stdout, "  wrote %s\n", rel)
	}
	fmt.Fprint(stdout, `
Next:
  1. Point your bot's login token at DISCORD_TOKEN:
       discord.py : client.run(os.environ["DISCORD_TOKEN"])
       discord.js : client.login(process.env.DISCORD_TOKEN)
  2. disclint doctor        # verify runtimes, fixture, suites and ports
  3. disclint run
`)
	return 0
}

func detectAdapter(dir string) (kind string, entry []string) {
	if fileExists(filepath.Join(dir, "package.json")) {
		return "node", []string{"node", "index.js"}
	}
	if fileExists(filepath.Join(dir, "pyproject.toml")) ||
		fileExists(filepath.Join(dir, "requirements.txt")) ||
		dirExists(filepath.Join(dir, ".venv")) {
		python := ".venv/bin/python"
		if runtime.GOOS == "windows" {
			python = ".venv/Scripts/python.exe"
		}
		return "python", []string{python, "bot.py"}
	}
	return "generic", []string{"./bot"}
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func tomlArray(values []string) string {
	quoted := make([]string, 0, len(values))
	for _, v := range values {
		quoted = append(quoted, fmt.Sprintf("%q", v))
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

func configTemplate(name, adapterKind string, entry []string) string {
	return fmt.Sprintf(`# Dislint configuration. Docs: see the Foundation Plan.
[project]
name    = %q
adapter = %q            # python | node | generic
entry   = %s
startup_timeout_ms = 20000

[discord]
api_version = 10
intents     = ["GUILDS", "GUILD_MESSAGES", "MESSAGE_CONTENT"]
shards      = 1

[emulator]
port        = 0          # 0 = ephemeral port, best for CI
compression = "none"     # none | zlib-stream
clock       = "virtual"  # virtual | real
strict_spec = false

[world]
fixture = "fixtures/example-guild.json"

[tests]
paths = ["tests/*.suite.toml"]

[report]
format = ["pretty"]
`, name, adapterKind, tomlArray(entry))
}

const exampleFixture = `{
  "bot": {
    "id": "100000000000000001",
    "username": "DislintBot",
    "permissions": ["VIEW_CHANNEL", "SEND_MESSAGES", "READ_MESSAGE_HISTORY", "EMBED_LINKS", "ATTACH_FILES"]
  },
  "guilds": [
    {
      "id": "900000000000000001",
      "name": "Dislint Test Guild",
      "owner_id": "300000000000000001",
      "roles": [
        {
          "id": "900000000000000010",
          "name": "Moderator",
          "color": 3447003,
          "hoist": true,
          "position": 5,
          "permissions": "1099511627776",
          "mentionable": true
        }
      ],
      "channels": [
        { "id": "200000000000000001", "type": 0, "name": "general", "topic": "general chat" },
        { "id": "200000000000000002", "type": 0, "name": "mod-log", "topic": "moderation log" }
      ],
      "members": [
        {
          "user": { "id": "300000000000000001", "username": "owner", "discriminator": "0" },
          "nick": null,
          "roles": ["900000000000000010"],
          "joined_at": "2026-01-01T00:00:00.000000+00:00"
        },
        {
          "user": { "id": "300000000000000002", "username": "user", "discriminator": "0" },
          "nick": null,
          "roles": [],
          "joined_at": "2026-01-01T00:00:00.000000+00:00"
        }
      ]
    }
  ]
}
`

const exampleSuite = `suite = "ping"
kind  = "gateway"

[[test]]
name = "replies pong to !ping in #general"

[[test.step]]
dispatch = { event = "MESSAGE_CREATE", channel = "#general", author = "@user", content = "!ping" }

[[test.step]]
expect = { rest_calls = [{ method = "POST", path = "/channels/{channel}/messages", content_matches = "pong" }], within_ms = 8000 }
`
