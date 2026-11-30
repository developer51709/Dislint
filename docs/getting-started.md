# Getting started

This guide takes a bot you already have and gets it under Dislint. It assumes nothing about your
project beyond "it is a Python or Node Discord bot".

## 1. Build Dislint

```bash
git clone https://github.com/developer51709/Dislint.git
cd Dislint
go build -o disclint ./cmd/dislint
./dislint version        # disclint 0.1.0-m0
```

Requires Go 1.27.4+. The binary is self-contained; you can copy it anywhere on `PATH`.

## 2. Scaffold your project

Point `init` at the bot's directory:

```bash
./dislint init --dir ../my-bot
```

`init` looks for `package.json` (Node), then `pyproject.toml`, `requirements.txt` or `.venv`
(Python), and falls back to `generic`. It writes three files and never overwrites existing ones
unless you pass `--force`:

```
detected adapter: python (entry: .venv/bin/python bot.py)
  wrote disclint.toml
  wrote fixtures/example-guild.json
  wrote tests/ping.suite.toml
```

| File | Meaning |
|---|---|
| `disclint.toml` | Project, emulator and suite configuration |
| `fixtures/example-guild.json` | The guild, channels and members the emulator serves |
| `tests/ping.suite.toml` | One suite with one `dispatch` → `expect` test |

If the detected adapter is wrong, edit `[project].adapter` and `[project].entry` by hand — they are
plain configuration, not generated magic. On Windows the interpreter is
`.venv/Scripts/python.exe`.

## 3. Let the bot take its token from the environment

This is the only change Dislint asks of your code, and it is the same change you would need for any
staging deployment:

```python
# discord.py
client.run(os.environ["DISCORD_TOKEN"])
```

```js
// discord.js
client.login(process.env.DISCORD_TOKEN);
```

Dislint sets `DISCORD_TOKEN` (and `DISCORD_BOT_TOKEN`) to the fixture's token before launching the
bot. A token-shaped default is built into the emulator, so libraries that validate the token's shape
before logging in accept it.

## 4. Check the environment

```bash
./dislint doctor
```

```
dislint 0.1.0-m0 doctor

  [ok  ] config     /home/you/my-bot/disclint.toml
  [ok  ] entry      /home/you/my-bot/.venv/bin/python
  [ok  ] fixture    fixtures/example-guild.json (1 guilds, 2 channels, 3 members)
  [ok  ] suites     1 suites, 1 tests
  [ok  ] adapter    python (L1), shim at /tmp/dislint-doctor-1234/python
  [ok  ] emulator   bound 127.0.0.1:41234
```

`doctor` exits `3` if any check fails, and the failing line says why. It is the first thing to run
when something is wrong, because it separates a broken environment from a broken test.

## 5. Run

```bash
./dislint run                      # from inside the bot project
./dislint run --verbose            # stream bot output and adapter progress
./dislint run --trace trace.json   # keep every request and frame
```

`run` walks up from the current directory to the nearest `disclint.toml`, starts the emulator on an
ephemeral loopback port, launches your bot, waits for it to identify, and then executes the suites.

## 6. Write a test that means something

Open `tests/ping.suite.toml`:

```toml
suite = "ping"
kind  = "gateway"

[[test]]
name = "replies pong to !ping in #general"

[[test.step]]
dispatch = { event = "MESSAGE_CREATE", channel = "#general", author = "@user", content = "!ping" }

[[test.step]]
expect = { rest_calls = [{ method = "POST", path = "/channels/{channel}/messages", content_matches = "pong" }], within_ms = 8000 }
```

Read it as: *inject a message from `@user` into `#general`; then, within 8 seconds, expect a `POST`
to the messages endpoint whose body content matches `pong`, with a 2xx response.*

Notes that save time:

- `channel`, `author` and `target` accept fixture names (`#general`, `@user`) or raw IDs.
- `path` uses `{channel}`, `{guild}`, `{user}`, `{bot}`, `{message}` or `{id}` instead of hard-coded
  snowflakes, so the suite survives a fixture change.
- **Status defaults to "any 2xx".** A `403` is never evidence that the bot behaved correctly.
- `within_ms` is per expectation, and the runner polls until the deadline, so slow CI is fine.

[docs/test-suites.md](test-suites.md) has every field. [docs/world-and-fixtures.md](world-and-fixtures.md)
explains how to add the channels and members your tests need.

## Common failures

| Symptom | Cause and fix |
|---|---|
| `dislint: no disclint.toml found in ... or any parent directory` | Run from inside the project, or pass `--config`. |
| `dislint: E_ADAPTER_PATCH_FAILED ...` | The library version is outside the supported range, or it is not installed next to the project. Reinstall it, or set `adapter = "generic"` and point the library at `DISLINT_API_BASE` / `DISLINT_GATEWAY_URL` yourself. |
| `entry ... does not exist (run the project's install step first)` | The venv or `node_modules` is missing. Install it; `doctor` reports the same thing. |
| `bot did not identify within 20s` | The bot crashed or never logged in. The error prints the tail of the bot's own stdout/stderr. |
| `bot exited before it identified: exit status 1` | Same, but the process ended. The printed output is the traceback. |
| `expected 1 × POST /channels/{channel}/messages, saw 0` | The bot did not answer. Look at the `--verbose` output for its log line, and check the bot's intent configuration. |
| `expected 1 × ..., saw 1` with `→ 403` | The bot was denied. Add the permission to the fixture's bot role, or assert the denial deliberately. |
| Exit code `2` | Bad flags, unreadable config, invalid suite file. The message names the file and field. |
| Exit code `3` | Environment or adapter problem — the same class `doctor` reports. |

## Next

- [Configuration](configuration.md) — every key, with defaults.
- [Adapters](adapters.md) — how the redirect works and which versions are supported.
- [Emulator](emulator.md) — exactly what is served, and what is not.
