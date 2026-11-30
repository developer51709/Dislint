# Architecture

Dislint is a single Go binary that runs an emulated Discord, launches the bot under test, and
asserts on what happened. This document explains how the pieces fit and why the boundaries are where
they are.

## Packages

| Package | Responsibility |
|---|---|
| `cmd/dislint` | Entry point: `os.Exit(cli.Run(...))` |
| `internal/cli` | Command surface, flags, usage text, exit codes, `init` templates |
| `internal/config` | `disclint.toml` and `*.suite.toml` loading, defaults, validation, globbing |
| `internal/world` | Wire types, world model, permission math, fixture → world builder |
| `internal/emulator` | Listener, REST routing, gateway state machine, trace recording |
| `internal/adapter` | Adapter tiers, shim writing, environment contract |
| `internal/engine` | Run orchestration, dispatch, matchers, bot process supervision |
| `internal/report` | Pretty and JSON reporters |

Dependencies point one way: `cli → engine → {adapter, emulator, config, world}`, with `report`
depending only on `engine`'s result types. The emulator does not know about suites; the engine does
not know about HTTP.

## Run lifecycle

```
load config + suites ──▶ load fixture ──▶ start emulator ──▶ write shims ──▶ start bot
                             │                                                 │
                             ▼                                                 ▼
                      world in memory                                wait for IDENTIFY
                                                                               │
   for each suite, for each test:                                              ▼
       dispatch step ──▶ gateway event to sessions ──▶ poll expectations ◀── trace
                                                                               │
                                                              report ──────────┘
```

1. **Config and suites** are loaded and validated before anything starts, so a typo costs
   milliseconds, not a bot launch.
2. **Fixture → world.** `world.Build` fills in `@everyone`, the bot's member and role, generated
   IDs and owner fallbacks. The world is the single source of truth the emulator serves.
3. **Emulator** binds `127.0.0.1:port` (ephemeral by default) and serves REST + gateway from one
   `http.Server`.
4. **Adapter** writes its shim into a temp directory and builds argv/env. The temp directory is
   removed when the run ends.
5. **Bot** is started with `cmd.Dir` set to the project's workdir and its stdout/stderr captured to a
   temp log, which is included in startup failures and `--verbose` output.
6. **Readiness** waits on the emulator's `ready` channel (closed at the first successful `IDENTIFY`),
   the bot's exit channel, the startup timeout, and the context, whichever comes first.
7. **Tests** run sequentially in one session. Dispatches go to every identified session; expectations
   are polled against the trace.
8. **Teardown**: the bot is stopped (process group `SIGTERM`, then `KILL`), the emulator is shut
   down, the trace snapshot is attached to the result, and the reporter runs.

## Concurrency

- **World** is guarded by one mutex. REST handlers and the gateway both mutate it, and the lock is
  the simplest correct thing at this scale.
- **Sessions** are a set guarded by the emulator's mutex. Each session has a buffered outbound
  channel and one writer goroutine, so a slow client cannot block the dispatcher: writes drop into
  the channel and the writer drains it.
- **Process exit** is broadcast by **closing** a channel, never by sending a value. The earlier
  single-slot design deadlocked because `WaitReady` consumed the single value and `Stop` then waited
  forever for a second one. `Stop` is idempotent via `sync.Once` and safe to call after the process
  has already exited.
- **Process groups** (Unix) mean a bot that spawns workers or shells out is fully terminated; on
  Windows the child is killed directly, with job objects left as future work.

## Determinism

- Calls and frames share one monotonic sequence counter, so a trace has a total order across both
  transports.
- Suite order comes from sorted glob expansion, so runs are reproducible.
- Ports are ephemeral by default, so parallel jobs never collide.
- Message IDs are snowflake-shaped, derived from the clock plus a per-world counter: unique and
  monotonic within a run.

Not yet deterministic: wall-clock time. The `clock` setting is accepted and reported but does not
virtualise time, so timestamps and snowflakes vary between runs. That is the main M1 item, because
"the same run twice" is what makes a failing test debuggable.

## Design constraints

- **Two dependencies** (`BurntSushi/toml`, `coder/websocket`) and no cgo. The binary cross-compiles
  to Linux, macOS and Windows from any host, which matters for a tool developers run locally and in
  CI.
- **No code generation and no reflection tricks** in the protocol layer. The wire shapes are plain
  structs and maps that read like the payloads they produce.
- **The emulator is reached over the wire, never in-process.** Mocking a library would test the mock;
  running the real library against a real socket is what proves a bot works.
- **Failures must be honest.** Adapter patches are probed and exit loudly (`E_ADAPTER_PATCH_FAILED`)
  rather than silently letting a bot reach production Discord and pass for the wrong reason. A test
  expectation only counts a 2xx by default, so a `403` cannot masquerade as success.

## Extension points

| Goal | Where to work |
|---|---|
| Another language adapter (L1) | `internal/adapter/shims/` + a case in `Prepare`, plus an example |
| More REST routes | `internal/emulator/rest.go` (route table in `channelRoutes`/`guildRoutes`) |
| More gateway operations | `internal/emulator/gateway.go` (`onPayload`) |
| More assertion types | `config.Expect` + `engine.check`/`callMatches` |
| Deterministic time | `world.NextID`/`Timestamp` behind an injectable clock, `emulator.Options.Clock` |
| Parallel jobs | fork the world per job; the fixture loader is already pure |

Each of these is additive: nothing above needs to change shape to accept them, which is the property
that makes the "plenty of room to expand" requirement cheap to honour.
