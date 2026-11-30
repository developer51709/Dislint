# Configuration

Dislint reads one TOML file, `disclint.toml`, from the project root (or `--config PATH`). Every
value has a default, so a minimal file is a valid file; `Validate` only rejects configurations that
cannot possibly run, and its messages name the file and the field.

Suites live in separate `*.suite.toml` files (see [test suites](test-suites.md)); `[tests].paths`
decides which are loaded.

## Reference

### `[project]`

| Key | Type | Default | Meaning |
|---|---|---|---|
| `name` | string | directory name | Display name; used by `init` when writing the file |
| `adapter` | string | `"generic"` | `python`, `node` or `generic` |
| `entry` | array of strings | *required* | Command and arguments that start the bot |
| `workdir` | string | `"."` | Directory the bot process runs in, relative to the config |
| `startup_timeout_ms` | int | `15000` | How long to wait for the bot to identify |

`entry` is required; a config without it is rejected:

```
$ disclint doctor
  [FAIL] config     /path/to/disclint.toml: [project].entry is required, e.g. entry = [".venv/bin/python", "bot.py"]
```

Paths in `entry` are resolved against `workdir`, so `[".venv/bin/python", "bot.py"]` works whether
you run Dislint from the project root or from anywhere else.

### `[discord]`

| Key | Type | Default | Meaning |
|---|---|---|---|
| `api_version` | int | `10` | API version advertised in `READY` and used for path matching |
| `intents` | array of strings | `[]` | Declared intents, for display and future use |
| `shards` | int | `1` | Shard count reported by `GET /gateway/bot` |

`intents` is documentation today: the emulator always accepts the `intents` mask a client sends.
Your bot still has to ask its library for the intents it needs (`message_content` in particular).

### `[emulator]`

| Key | Type | Default | Meaning |
|---|---|---|---|
| `port` | int | `0` | Listener port; `0` picks an ephemeral port (recommended for CI) |
| `compression` | string | `"none"` | `none` or `zlib-stream`; the emulator also honours what the client requests |
| `clock` | string | `"virtual"` | `virtual` or `real` |
| `strict_spec` | bool | `false` | Accepts unknown payload fields? |

**Honest status of the last two:** `clock` is validated, stored, reported by
`GET /_dislint/health` and passed to the bot as `DISLINT_CLOCK`, but **time is still real** —
snowflakes and timestamps come from the system clock. `strict_spec` is parsed and handed to the
emulator, but nothing rejects payloads on the basis of it yet. Both exist so the config format does
not change when deterministic time and strict validation land.

Port validation: `[emulator].port must be 0-65535`.

### `[world]`

| Key | Type | Default | Meaning |
|---|---|---|---|
| `fixture` | string | `"fixtures/example-guild.json"` | Fixture file, relative to the config |

See [world and fixtures](world-and-fixtures.md) for the schema.

### `[tests]`

| Key | Type | Default | Meaning |
|---|---|---|---|
| `paths` | array of strings | `["tests/*.suite.toml"]` | Glob patterns, relative to the config |

Patterns are expanded and sorted for a stable order. A pattern that matches nothing is an error, not
a silent pass:

```
dislint: no test suites matched "tests/*.suite.toml"
```

### `[report]`

| Key | Type | Default | Meaning |
|---|---|---|---|
| `format` | array of strings | `["pretty"]` | `pretty`, `json`, or both |

`--format json` overrides the file. JSON is selected automatically when the file asks only for
`json`. The JSON document contains the version, adapter, tier, emulator URL, duration, per-suite
tests, and a `summary` with pass/fail counts — plus failure `calls` evidence per failing test.

## Complete example (Python)

```toml
[project]
name    = "py-bot"
adapter = "python"
entry   = [".venv/bin/python", "bot.py"]
startup_timeout_ms = 20000

[discord]
api_version = 10
intents     = ["GUILDS", "GUILD_MESSAGES", "MESSAGE_CONTENT"]
shards      = 1

[emulator]
port        = 0
compression = "none"
clock       = "virtual"
strict_spec = false

[world]
fixture = "fixtures/example-guild.json"

[tests]
paths = ["tests/*.suite.toml"]

[report]
format = ["pretty"]
```

## Complete example (Node)

```toml
[project]
name    = "node-bot"
adapter = "node"
entry   = ["node", "index.js"]

[world]
fixture = "fixtures/example-guild.json"
```

Everything else takes its default. `adapter = "node"` is what makes the `--require` shim appear in
the bot's argv.

## Validation rules

| Rule | Error |
|---|---|
| `adapter` is one of `python`, `node`, `generic` | `[project].adapter must be one of python, node, generic (got "...")` |
| `entry` is not empty | `[project].entry is required, ...` |
| `clock` is `virtual` or `real` | `[emulator].clock must be virtual or real (got "...")` |
| `port` is 0–65535 | `[emulator].port must be 0-65535 (got N)` |
| `report.format` contains only `pretty`/`json` | `[report].format supports pretty, json (got "...")` |

All of these are exit code `2`.

## CI usage

```yaml
- run: go build -o disclint ./cmd/dislint
- run: ./dislint doctor
- run: ./dislint run --format json --trace trace.json --timeout 5m > report.json
```

With `port = 0` and a per-run ephemeral port, parallel CI jobs on one machine do not collide.
