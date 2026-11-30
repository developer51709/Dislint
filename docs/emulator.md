# Emulator

The emulator is a single HTTP listener on `127.0.0.1` that serves both the REST API and the gateway
WebSocket. It is deliberately out-of-process and reachable only over the loopback interface: the bot
sees a normal Discord endpoint, and nothing about your bot's own process is mocked or imported.

- Bind address: `127.0.0.1:PORT`. `port = 0` picks an ephemeral port.
- Base URL: `http://127.0.0.1:PORT`, gateway at `ws://127.0.0.1:PORT/gateway`.
- Path prefixes `/api`, `/api/v8`, `/api/v9` and `/api/v10` are stripped before routing, so both
  `@discordjs/rest` (which appends its own version) and discord.py (which includes it) work.

## Authentication

Every REST route except `GET /gateway` and `GET /gateway/bot` requires an `Authorization` header in
the form `Bot <token>` or `Bearer <token>`, where `<token>` equals the fixture's token. Anything else
gets:

```json
{ "code": 0, "message": "401: Unauthorized" }
```

with status `401`. The gateway does the same check during `IDENTIFY` and closes with `4004` on a
mismatch.

## REST routes

| Method | Path | Notes |
|---|---|---|
| GET | `/gateway` | `{ "url": ... }` |
| GET | `/gateway/bot` | URL, `shards: 1`, session-start limit block |
| GET | `/users/@me` | The bot user |
| GET | `/users/@me/guilds` | Guilds with `owner`, `permissions`, `features` |
| GET | `/applications/@me` | Application object |
| GET | `/oauth2/applications/@me` | Same, alias |
| GET | `/guilds/{guild}` | Full guild payload (the `GUILD_CREATE` shape) |
| GET | `/guilds/{guild}/channels` | Channel list |
| GET | `/guilds/{guild}/roles` | Role list |
| GET | `/guilds/{guild}/members` | Member list |
| GET | `/guilds/{guild}/members/{user}` | One member (`@me` resolves to the bot) |
| GET | `/guilds/{guild}/bans` | Always `[]` |
| PUT / DELETE | `/guilds/{guild}/bans/{user}` | `204`, or `403` without `BAN_MEMBERS` |
| GET | `/channels/{channel}` | Channel object |
| GET | `/channels/{channel}/messages` | Newest first, `limit` 1–100 (default 50) |
| POST | `/channels/{channel}/messages` | Creates and echoes a `MESSAGE_CREATE` |
| GET | `/channels/{channel}/messages/{message}` | One message |
| DELETE | `/channels/{channel}/messages/{message}` | `204`, or `403` without `MANAGE_MESSAGES` |
| POST | `/channels/{channel}/typing` | `204` |
| POST | `/interactions/{id}/{token}/callback` | `204` |

Anything else is `404` with Discord's shape, `{ "code": 0, "message": "404: Not Found" }`.

## Behaviour worth knowing

**Status codes are real.** `POST /channels/{ch}/messages` answers `403` (`50013 Missing
Permissions`) when the bot lacks `SEND_MESSAGES` in that channel, `400` (`50006`) for an empty
message, and `400` (`50109`) when the body is not valid JSON. That is what makes permission testing
meaningful — but it also means a 4xx never satisfies a suite expectation by default (see
[test suites](test-suites.md)).

**Created messages are echoed over the gateway.** A message the bot posts comes back as
`MESSAGE_CREATE` to every identified session, exactly as Discord does it. Without this, code that
relies on `message.reply()` and then waits for its own event would hang.

**Rate-limit headers are present but not enforced.** Every response carries
`X-RateLimit-Limit: 5`, `Remaining: 4`, `Reset-After: 1.000` and `Bucket: dislint`. There is no
throttling and no `429`; a rate-limit engine is future work (see [the roadmap](roadmap.md)).

**Message deletion is acknowledged but does not remove the message** from the world yet, and
attachments/uploads are recorded as raw bodies rather than modelled.

## Gateway operations

| Op | Name | Emulator behaviour |
|---|---|---|
| 10 | HELLO | Sent on connect with `heartbeat_interval: 45000` |
| 1 | HEARTBEAT | Replies `op 11` |
| 2 | IDENTIFY | Validates the token, then `READY` + one `GUILD_CREATE` per guild |
| 3 | PRESENCE_UPDATE | Accepted, not modelled |
| 6 | RESUME | `RESUMED` if the session identified, otherwise `op 9 d: false` |
| 8 | REQUEST_GUILD_MEMBERS | `GUILD_MEMBERS_CHUNK` with `chunk_index: 0`, `chunk_count: 1` |
| — | Dispatches | `MESSAGE_CREATE`, `INTERACTION_CREATE`, `GUILD_CREATE`, `MESSAGE_CREATE` echoes |

Close codes: `4004 Authentication failed` (bad token), `4005 Already authenticated` (second
`IDENTIFY` on one connection).

### READY and GUILD_CREATE ordering

`READY` lists each guild as `{ "id": ..., "unavailable": true }`, and each guild then arrives as its
own `GUILD_CREATE` dispatch with sequence numbers `2..N`.

Sending full guild objects inline in `READY` is legal per the spec, but `discord.js` waits for
`GUILD_CREATE` packets before it marks the shard ready and will drop events that arrive in between —
surfacing as `Shard did not receive any guild packets in 15000 ms`. Emitting `GUILD_CREATE` is
therefore the shape that both libraries accept, and it matches what a real reconnect looks like.

### Compression

If the client connects with `?compress=zlib-stream`, each payload is written as a binary frame
produced by a `zlib` stream flushed per message. Without that parameter, frames are plain JSON text.
`discord.js` only negotiates compression when `zlib-sync` is installed; `discord.py` uses it by
default. Both work.

## Control endpoints

These are for tooling, not for bots:

| Path | Returns |
|---|---|
| `GET /_dislint/health` | `{ "ready": bool, "clock": "virtual", "sessions": N }` |
| `GET /_dislint/world` | The current world snapshot (bot, guilds, messages) |

Neither requires authentication; the listener is loopback-only.

## Trace

`--trace trace.json` writes everything that crossed the boundary:

```json
{
  "started": "2026-11-30T19:26:03.421Z",
  "calls": [
    { "seq": 3, "method": "POST", "path": "/channels/200000000000000001/messages",
      "status": 200, "req_body": { "content": "pong" }, "duration_ms": 2,
      "at": "2026-11-30T19:26:03.876Z", "resp_body": { "id": "...", "content": "pong" } }
  ],
  "frames": [
    { "seq": 4, "direction": "out", "op": 0, "t": "MESSAGE_CREATE",
      "d": { "content": "pong" }, "at": "2026-11-30T19:26:03.877Z" }
  ]
}
```

Calls and frames share one monotonically increasing `seq`, so ordering between REST and gateway
traffic is unambiguous — which is what you need when a bug is "the bot fetched before the event
arrived".

`direction` is `out` for emulator → bot and `in` for bot → emulator. Unparseable request bodies are
kept verbatim in `raw_body` instead of being dropped.

## Inspecting a trace

```bash
./dislint inspect gateway trace.json
```

```
trace started 19:26:03.421 · 6 frames · 2 REST calls

  <<  op=2  IDENTIFY                       19:26:03.700
  >>  op=0  READY                          19:26:03.701
  >>  op=0  GUILD_CREATE                   19:26:03.702
  <<  op=1  HEARTBEAT                      19:26:03.780
  >>  op=11                                19:26:03.781
  >>  op=0  MESSAGE_CREATE                 19:26:03.876

REST calls:
  POST   /channels/200000000000000001/messages        → 200 (2ms)
```

## What the emulator does not do

No webhooks, threads, emoji, reactions, voice, stage channels, guild-join flows, multipart uploads,
or `429` rate limiting. Missing routes return `404`, and the failure is visible rather than silent —
which is the point of emulating the wire instead of mocking the library.
