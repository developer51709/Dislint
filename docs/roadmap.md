# Roadmap

Dislint is built in milestones. This page is the honest line between *what ships today* and *what is
planned*; anything not ticked below does not exist yet, no matter how good it sounds.

## M0 — foundation (done, `0.1.0-m0`)

- [x] Go module, CLI surface (`run`, `init`, `doctor`, `inspect world`, `inspect gateway`, `version`)
- [x] Contracted exit codes: 0 pass, 1 failure, 2 usage/config, 3 environment/adapter, 4 policy
- [x] `disclint.toml` + `*.suite.toml` loading, defaults, validation, glob expansion
- [x] World model with Discord-shaped JSON, fixtures, generated defaults
- [x] Permission calculation with Discord precedence (roles, admin bypass, overwrites)
- [x] REST emulator with real status codes for the routes a bot uses to start up and reply
- [x] Gateway emulator: HELLO, IDENTIFY/READY, GUILD_CREATE, heartbeat, RESUME, member chunks,
      `zlib-stream`
- [x] Trace recording of every REST call and gateway frame, with a shared sequence
- [x] L1 adapters for discord.py 2.x and discord.js 14.x, with probes that fail loudly
- [x] L0 generic adapter via the environment contract
- [x] Suite engine: dispatch `MESSAGE_CREATE` / `INTERACTION_CREATE`, assert on REST calls
- [x] Pretty and JSON reporters, `--filter`, `--trace`, `--timeout`, `--verbose`
- [x] Process supervision with process groups on Unix; kills bots that ignore `SIGTERM`
- [x] Two working examples: a real discord.py bot and a real discord.js bot, both passing
- [x] Cross-compiles to Linux, macOS and Windows

## M1 — determinism and coverage

- [ ] **Virtual clock.** Snowflakes and timestamps from an injectable clock; `clock = "virtual"`
      becomes real, and the same suite produces byte-identical IDs twice.
- [ ] **Resume with replay.** Buffer dispatches per session and replay what a reconnecting client
      missed, rather than only acknowledging `RESUMED`.
- [ ] **Reconnect and failure coverage.** Session invalidation, `op 7` / `op 9`, close-code
      scenarios, and assertions that a bot recovers rather than silently stops answering.
- [ ] **Richer matchers.** Negation, `any_of`, embed/component assertions, ordered-call assertions,
      and per-call latency bounds.
- [ ] **Reporters.** JUnit XML for CI, plus a compact diff view for failing expectations.
- [ ] **`--watch`.** Re-run affected suites when the bot's source changes.
- [ ] **Parallel jobs.** Fork the world per job; the fixture loader is already pure, so this is
      wiring rather than redesign.
- [ ] **Windows job objects.** Reliable tree-kill for bots that spawn children.

## M2 — permission test kind

- [ ] `kind = "permission"` suites that declare an actor, a channel and the permission under test.
- [ ] Auto-generated cases: allowed, denied, overwrite-shadowed, admin-bypass, owner-bypass.
- [ ] Assertions on the *shape* of a denial (status, error code, no leaked content).
- [ ] Fixture helpers for overwrite matrices so a suite reads as a table, not as JSON.

## M3 — rate limits and the native SDK

- [ ] `kind = "rate-limit"` suites: bucket modelling, `429` with `retry_after`, global limits,
      per-route limits, and assertions that a bot backs off instead of hammering.
- [ ] Burst detection over a window, reported as a rate-limit violation with the offending calls.
- [ ] **L2 adapter**: a native client that drives the same live session instead of patching a
      library, removing the version-pinning problem for supported languages.

## M4 — targeted and policy checks

- [ ] `kind = "targeted"` suites: multi-actor scenarios, mention handling, reply chains, DM versus
      guild context, interaction responses.
- [ ] `kind = "policy"` (ToS compliance): advisory lint over observed traffic — self-bot style
      behaviour, unsolicited mass actions, evidence of token abuse patterns.
- [ ] Policy findings are advisory by default (exit code 4 only when a project opts in), because a
      linter that blocks builds on heuristics gets switched off.

## Non-goals

These are decisions, not backlog:

- **Connecting to real Discord.** Never. Dislint emulates; connecting would reintroduce the
  flakiness, rate limits and credentials the tool exists to remove.
- **Voice.** Out of scope until there is a real emulation story for it.
- **Running your bot in production.** Dislint is a test harness, not a host.
- **Mocking libraries in-process.** The whole design is that the real library talks to a real socket.

## Revisit triggers

- **Rust instead of Go:** revisit only if a single machine needs more than ~5,000 concurrent bot
  sessions; goroutine-per-connection is far below that today.
- **Protocol drift:** the emulator follows the v10 wire format; when Discord changes it, the fix
  belongs in `internal/emulator` plus the fixtures, not in the adapters.
- **Adapter breakage:** if an L1 patch stops applying, the shim exits with `E_ADAPTER_PATCH_FAILED`
  rather than passing silently — that error is the signal to update the shim and the version matrix
  in [adapters](adapters.md).
