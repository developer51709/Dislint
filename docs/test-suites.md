# Test suites

A suite is one `*.suite.toml` file. A suite holds one or more tests; a test is an ordered list of
steps that either **inject** something into the emulator or **assert** on what the bot did.

```toml
suite = "ping"          # suite name shown in reports (defaults to the directory name)
kind  = "gateway"       # metadata: used by --filter kind=gateway

[[test]]
name = "replies pong to !ping in #general"

[[test.step]]
dispatch = { event = "MESSAGE_CREATE", channel = "#general", author = "@user", content = "!ping" }

[[test.step]]
expect = { rest_calls = [{ method = "POST", path = "/channels/{channel}/messages", content_matches = "pong" }], within_ms = 8000 }
```

Rules enforced when a suite is loaded (all exit code `2`, with the file and test named):

- the file must contain at least one `[[test]]`;
- every test needs a `name`;
- every test needs at least one step;
- every step must have **exactly one** of `dispatch` or `expect`.

Steps run in order. The first step that fails ends that test; remaining steps are skipped and the
failure is reported. A test with no failing step passes.

## `dispatch`

A dispatch injects an event into every identified gateway session, exactly as Discord would.

| Key | Type | Meaning |
|---|---|---|
| `event` | string | `MESSAGE_CREATE` or `INTERACTION_CREATE` (M0); anything else fails the test with a clear message |
| `channel` | string | `#name`, `name` or a channel ID, resolved against the fixture |
| `author` | string | `@name`, `name`, `bot` or a user ID — the message author, or the actor for an interaction |
| `user` | string | Interaction only: the acting member (falls back to `author`) |
| `content` | string | Message content |
| `command` | string | Interaction only: the command name in `data.name` |
| `target` | string | Interaction only: a member resolved into a `target` option of type `USER` |
| `options` | table | Interaction only: extra options, each sent as type `STRING` |

### `MESSAGE_CREATE`

The message is built from the fixture member and stored in the world (so the bot can fetch it, and
so history works), then dispatched. A bot that answers by calling `message.reply(...)` works because
Discord echoes the created message back over the gateway — Dislint does the same, so a suite can
also assert on what *other* members would observe.

### `INTERACTION_CREATE`

Builds an application-command interaction: id, application id, token, guild, channel, resolved
member (with the `deaf`/`mute`/`flags` keys client libraries expect), `data` with the command name
and options, and `app_permissions` set to everything. The emulator accepts the callback at
`POST /interactions/{id}/{token}/callback`.

## `expect`

An expectation is polled until it holds or its budget expires.

| Key | Type | Default | Meaning |
|---|---|---|---|
| `rest_calls` | array of tables | — | Each entry must match at least once (see below) |
| `reply_matches` | array of strings | — | Shorthand: `POST /channels/{channel}/messages` with matching content |
| `no_rest_calls` | bool | `false` | Assert the bot made no REST calls at all in this step |
| `max_calls` | int | `0` (off) | Assert at most N REST calls in this step |
| `within_ms` | int | `5000` | Deadline for this step |

### `rest_calls` entries

| Key | Type | Meaning |
|---|---|---|
| `method` | string | HTTP method, compared case-insensitively; empty means any |
| `path` | string | Path pattern with placeholders; empty means any |
| `content_matches` | string | Case-insensitive substring of the JSON body's `content`; `*` and `?` turn it into a glob |
| `count` | int | Required number of matches (default `1`) |
| `status` | int | Exact status required; **when omitted, any 2xx is required** |

The default-2xx rule is deliberate. A `400` or `403` response is proof the bot *tried*, not proof it
worked, so it never satisfies an expectation unless you assert that status explicitly:

```toml
expect = { rest_calls = [{ method = "POST", path = "/channels/{channel}/messages", status = 403 }] }
```

### Path placeholders

`{guild}`, `{channel}`, `{user}`, `{bot}`, `{message}` and `{id}` each match one or more digits.
They keep suites readable and independent of fixture IDs:

```toml
path = "/channels/{channel}/messages"
path = "/guilds/{guild}/members/{user}"
```

### Polling semantics

After a dispatch the runner sleeps 20 ms, then checks, then re-checks every 40 ms until the
`within_ms` deadline. This absorbs normal scheduling jitter without making failures slow: a test
that passes does so as soon as the evidence appears, and a test that fails waits out its budget once.

### Evidence on failure

A failing test is reported with the calls that actually happened, up to five of them:

```
  ping › replies pong to !ping in #general                       FAIL    8001ms
        expected 1 × POST /channels/{channel}/messages, saw 0
        POST /channels/200000000000000001/messages → 403 content="pong"
```

The same calls appear in the JSON report under the failing test's `calls` array. For the gateway
side, run with `--trace trace.json` and then `dislint inspect gateway trace.json`.

## Filtering

`--filter` selects tests without editing files:

| Query | Effect |
|---|---|
| `kind=gateway` | Tests in suites or tests whose `kind` matches |
| `suite=ping` | Suites whose name contains the value (case-insensitive) |
| `pong` | Suite or test name containing the substring |

If a filter selects nothing, `run` prints `dislint: no tests matched` and exits `1` — a filter that
silently passes is worse than a failing one.

## Kinds

`kind` is currently **metadata**, not behaviour: every suite runs through the same
dispatch-and-assert engine, and `kind` only drives filtering and the report. The taxonomy the tool
is being built around — gateway, permission, rate-limit, targeted, ToS/policy — is described in
[the roadmap](roadmap.md). Until those engines exist, naming a suite `kind = "permission"` does not
make Dislint enforce permissions beyond what the emulator already does (it does return real `403`s).
