# Dislint

**A local Discord emulator and test runner for Discord bots.**

Dislint starts an emulated Discord — REST API and gateway — on a loopback port, redirects your
bot's own Discord library at it, injects events, and asserts on what the bot actually did. No test
guild, no real bot token, no network, no rate limits, no flaky CI.

Supported today: **discord.py 2.x** (Python) and **discord.js 14.x** (Node). Both projects under
[`examples/`](examples) are ordinary bots using the real libraries, and both pass.

> **Status: M0 (foundation), version `0.1.0-m0`.** The emulator, adapters, runner and reporters work
> end to end. The permission, rate-limit, targeted and policy test kinds from the roadmap are not
> built yet — see [docs/roadmap.md](docs/roadmap.md).

## Why not just mock the library?

Mocking `discord.py` or `discord.js` tests your mocks, not your bot. It skips the parts that
actually break in production: gateway handshakes, `GUILD_CREATE` ordering, permission checks
returning `403`, snowflake serialisation, message references, resume handling.

Dislint emulates the *wire*, so the real library runs unmodified. The bot logs in, receives events
and calls the REST API exactly as it would against Discord — the only difference is that the
endpoint is a local process you control, with a world you define in a fixture.

## How it works

```
                       ┌──────────────────────────────────────┐
   your bot            │  Dislint emulator  (127.0.0.1:PORT)  │        world model
   (real discord.py  ──┤  REST   /api/v10/...                 ├──▶  guilds, channels,
    or discord.js)  ◀──┤  gateway ws://.../gateway            │      roles, members,
                       │  trace: every request + frame        │      messages
                       └──────────────────────────────────────┘        ▲
                                    ▲                                  │
                                    └──────── fixture JSON ─────────────┘

   test suite (*.suite.toml) ──▶ dispatch events ──▶ bot reacts ──▶ assertions over the trace
```

1. The fixture JSON is loaded into a world model (guilds, channels, roles, members).
2. The emulator listens on an ephemeral loopback port.
3. The adapter launches your bot with `DISLINT_API_BASE` / `DISLINT_GATEWAY_URL` and a shim that
   points the library at the emulator. The shim verifies its patches took effect, and exits loudly
   if they did not.
4. The runner waits for the bot to identify, then feeds each suite's `dispatch` steps into the
   gateway and checks each `expect` step against the recorded REST calls.
5. Every REST request and gateway frame is recorded, so a failure is explained with evidence rather
   than a bare timeout.

## Requirements

- **Go 1.27.4 or newer** to build Dislint (the `go` directive in `go.mod` is `1.27.4`).
- For the examples: **Python 3.11+** with `venv`, or **Node 18+** with npm.
- Nothing else. Dislint has two dependencies (`BurntSushi/toml`, `coder/websocket`) and no cgo, so
  it cross-compiles to Linux, macOS and Windows.

## Build

```bash
git clone https://github.com/developer51709/Dislint.git
cd Dislint
go build -o disclint ./cmd/dislint
./dislint version     # disclint 0.1.0-m0
```

Or run it without producing a binary:

```bash
go run ./cmd/dislint run --config examples/py-bot/disclint.toml
```

Cross-compiling:

```bash
GOOS=windows GOARCH=amd64 go build -o disclint.exe ./cmd/dislint
GOOS=darwin  GOARCH=arm64 go build -o disclint-macos ./cmd/dislint
GOOS=linux   GOARCH=arm64 go build -o disclint-arm64 ./cmd/dislint
```

## Run the examples

Build `dislint` first (above), then from the repository root:

### discord.py

One-time install of the example's virtualenv:

```bash
cd examples/py-bot
python3 -m venv .venv
.venv/bin/pip install -r requirements.txt
cd ../..
```

Run it:

```bash
./dislint run --config examples/py-bot/disclint.toml
```

Expected output (the port and timings vary):

```
Dislint · adapter python (L1) · http://127.0.0.1:41799
startup 492ms

  ping › replies pong to !ping in #general                       PASS    21ms
  ping › answers each !ping exactly once                         PASS    21ms

  2 passed, 0 failed  in 0.54s
```

### discord.js

One-time install (the example ships a lockfile):

```bash
cd examples/node-bot
npm ci
cd ../..
```

Run it:

```bash
./dislint run --config examples/node-bot/disclint.toml
```

```
Dislint · adapter node (L1) · http://127.0.0.1:46071
startup 284ms

  ping › replies pong to !ping in #general                       PASS    21ms
  ping › answers each !ping exactly once                         PASS    20ms

  2 passed, 0 failed  in 0.33s
```

You can also run from inside an example directory, because `run` walks up to the nearest
`disclint.toml`:

```bash
cd examples/py-bot && ../../dislint run
```

Each example's bot is deliberately boring — `!ping` answered with `pong` — so that what you are
reading is the harness, not the bot. See
[docs/getting-started.md](docs/getting-started.md) to point Dislint at your own project.

## Commands

| Command | What it does |
|---|---|
| `dislint run` | Start the emulator, launch the bot, execute all suites |
| `dislint init` | Scaffold `dislint.toml`, a fixture and a sample suite in a bot project |
| `dislint doctor` | Check config, entry command, fixture, suites, adapter and port binding |
| `dislint inspect world` | Print the world model built from a fixture |
| `dislint inspect gateway FILE` | Print the gateway frames from a trace file |
| `dislint version` | Print the version |

Useful `run` flags:

| Flag | Purpose |
|---|---|
| `--config PATH` | Path to `dislint.toml` (default: nearest parent) |
| `--filter QUERY` | Only run matching tests: `kind=gateway`, `suite=ping`, or a substring of a test name |
| `--trace PATH` | Write a JSON trace of every REST call and gateway frame |
| `--format FORMAT` | `pretty` or `json` (JSON is intended for CI) |
| `--timeout DURATION` | Overall run timeout (default `2m`) |
| `--verbose` | Stream adapter and bot progress |

Exit codes are part of the contract: **0** pass, **1** test failure, **2** usage/config error,
**3** environment or adapter error, **4** policy violation (reserved).

## What works today

- Fixture-driven world: guilds, channels, roles, members, messages; Discord-shaped JSON.
- Permission calculation with Discord's precedence (base roles, owner/administrator bypass, channel
  overwrites in `@everyone` → roles → member order).
- REST routes for the endpoints a bot hits while starting up and answering messages, with real
  status codes (`403` when the bot lacks a permission, `400` for an empty message, and so on).
- Gateway: `HELLO`, `IDENTIFY` → `READY` + one `GUILD_CREATE` per guild, heartbeat ack, `RESUME`,
  `GUILD_MEMBERS_CHUNK`, and `zlib-stream` compression.
- Adapters that redirect **discord.py** and **discord.js** without touching your bot's code, with
  loud, specific failures when a patch stops applying.
- Suites that dispatch `MESSAGE_CREATE` and `INTERACTION_CREATE` and assert on REST calls by method,
  path, content, count and status.
- Pretty and JSON reporters, trace recording, `inspect`, `doctor`, `init`, and cross-platform
  process supervision (process groups on Unix).

## What is not there yet

These are accepted-but-inert or unimplemented, and the docs say so where it matters:

- `[emulator].clock = "virtual"` is validated and reported but **time is still real**. Deterministic
  time is M1 work.
- `[emulator].strict_spec` is parsed and passed to the emulator but **nothing enforces it yet**.
- `RESUME` is acknowledged (`RESUMED`), but buffered events are **not replayed**.
- One shard; no parallel jobs; `MESSAGE_CREATE` and `INTERACTION_CREATE` are the only dispatchable
  events.
- No permission, rate-limit, targeted or ToS-compliance test kinds, no native SDK adapter, no voice,
  and no connection to real Discord (by design — it is a non-goal).

## Repository layout

```
cmd/dislint/            entry point
internal/cli/           command surface, exit codes, usage text
internal/config/        disclint.toml + *.suite.toml loading, defaults, validation
internal/world/         wire types, world model, permission math, fixture loader
internal/emulator/      loopback listener, REST routes, gateway FSM, trace
internal/adapter/       L0/L1 adapters and the Python/Node shims
internal/engine/        runner, matchers, bot process supervision
internal/report/        pretty and JSON reporters
examples/py-bot/        real discord.py bot + fixture + suite
examples/node-bot/      real discord.js bot + fixture + suite
docs/                   detailed guides
```

## Documentation

| Document | Covers |
|---|---|
| [Getting started](docs/getting-started.md) | Build, `init`, doctor, first suite, common failures |
| [Configuration](docs/configuration.md) | Every `disclint.toml` key, defaults and validation |
| [Test suites](docs/test-suites.md) | Suite format, dispatch, expectations, matchers, evidence |
| [Adapters](docs/adapters.md) | L0/L1 tiers, environment contract, how each shim patches, failure modes |
| [World and fixtures](docs/world-and-fixtures.md) | Fixture schema, generated defaults, permission model |
| [Emulator](docs/emulator.md) | REST surface, gateway operations, close codes, trace format |
| [Architecture](docs/architecture.md) | Packages, run lifecycle, concurrency, design constraints |
| [Roadmap](docs/roadmap.md) | M0 status, planned milestones, non-goals |

## Development

```bash
go build ./...        # compile
go vet ./...          # static checks
gofmt -l .            # formatting (must print nothing)
go test ./...         # emulator tests: HELLO → IDENTIFY → READY, 4004 on a bad token, /gateway/bot
```

The two end-to-end checks are the examples above; they exercise the real libraries, which is the
only thing that proves an adapter still works.
