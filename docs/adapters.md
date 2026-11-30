# Adapters

An adapter decides how a bot process is started and how its Discord library is pointed at the local
emulator. Dislint never patches your source code and never imports your bot.

There are three tiers, and the reporter always says which one was used:

| Tier | Name | How it works | Used for |
|---|---|---|---|
| **L0** | generic | Environment variables only; the bot or its config opts in | Any language or library |
| **L1** | patched | A language-level bootstrap shim redirects the library before user code runs | `python` (discord.py), `node` (discord.js) |
| **L2** | SDK | A native client driving the same live session | Not implemented (M3) |

## Environment contract

Every adapter launches the bot with these variables set:

| Variable | Example | Meaning |
|---|---|---|
| `DISLINT_API_BASE` | `http://127.0.0.1:41234/api` | REST base **without** a version |
| `DISLINT_API_VERSION` | `10` | Version the library should append |
| `DISLINT_EMULATOR_URL` | `http://127.0.0.1:41234` | Origin, no path |
| `DISLINT_GATEWAY_URL` | `ws://127.0.0.1:41234/gateway` | Gateway socket URL |
| `DISLINT_RUN_ID` | `run-1764526400123456789` | Identifies this run |
| `DISLINT_CLOCK` | `virtual` | Mirrors `[emulator].clock` |
| `DISCORD_TOKEN` | fixture token | Bot token to log in with |
| `DISCORD_BOT_TOKEN` | fixture token | Same value, for projects that read this name |

Why the base and the version are separate: `@discordjs/rest`'s `api` option must **exclude** the
version (it appends `/v10` itself), while discord.py's `Route.BASE` must **include** it. A single
combined variable could not satisfy both.

L1 adapters add:

| Adapter | Added |
|---|---|
| `python` | `PYTHONPATH` prefixed with the shim directory, `PYTHONUNBUFFERED=1` |
| `node` | `node --require <shim>/register.cjs`, `NODE_NO_WARNINGS=1` |

`PYTHONPATH` is prepended rather than replaced, so a project that already relies on it keeps
working. Existing environment variables are merged, with Dislint's values winning.

## L1: discord.py

Supported: **discord.py 2.x** (tested with 2.7.1).

The shim is a `sitecustomize.py` on `PYTHONPATH`, so Python imports it during start-up, before your
module. It applies two patches:

1. **`discord.http.Route.BASE`** → `DISLINT_API_BASE` + `/v{VERSION}`. Every REST call route builds
   now points at the emulator.
2. **`discord.gateway.DiscordWebSocket.DEFAULT_GATEWAY`** → `yarl.URL(DISLINT_GATEWAY_URL)`.

The second one is the non-obvious half. A non-sharded `discord.py` `Client` **never calls
`GET /gateway/bot`** — it connects to the hard-coded class constant. The sharded client fetches a
URL but still falls back to the constant. Patching only REST leaves the socket pointed at real
Discord, which then rejects the fake token with close code `4004`. So the constant is patched too.

Both patches are then **probed**: the shim builds a `Route` and checks it resolves to the expected
prefix, and checks the gateway URL round-trips. If either probe fails — because a future discord.py
moved its internals — the shim prints a specific error and exits `3`. A silently unpatched bot would
talk to real Discord and pass tests for the wrong reason, which is the worst outcome available.

## L1: discord.js

Supported: **discord.js 14.x** with **@discordjs/rest 2.x** (tested with 14.28.1 / 2.6.3).

The shim is loaded with `node --require`, before the bot's first `require`. It patches two layers
because a `Client` can be configured either way:

1. **`@discordjs/rest`'s `REST`** — subclassed so `api` defaults to `DISLINT_API_BASE`.
2. **`discord.js`'s `Client`** — subclassed so `options.rest.api` is injected.

Module resolution uses `createRequire(path.join(process.cwd(), "__dislint_resolve__.js"))`, i.e. it
resolves from the **bot's** directory, not from the shim's temp directory. A shim that resolved from
its own location would see no `node_modules`, patch nothing, and let the bot use real Discord.

Each patch is verified immediately by constructing the patched class and reading back its `api`
value. Failure is loud:

```
dislint: E_ADAPTER_PATCH_FAILED @discordjs/rest exports are not writable. Supported: discord.js 14.x
with @discordjs/rest 2.x. Fall back to adapter = "generic" and pass rest: { api } yourself.
```

Note that `discord.js` only negotiates `zlib-stream` compression if `zlib-sync` is installed;
without it the gateway runs uncompressed. Both are supported.

## L0: generic

`adapter = "generic"` starts your command unchanged and sets the environment contract above. You
point the library yourself, in whatever way your project already supports:

```python
# discord.py, no disable of the shim needed — just don't use adapter = "python"
client.run(os.environ["DISCORD_TOKEN"])  # and configure via the env vars below
```

```js
// discord.js
const client = new Client({ intents, rest: { api: process.env.DISLINT_API_BASE } });
```

Many libraries and frameworks accept a REST base and gateway URL from configuration or environment;
that is exactly what `DISLINT_API_BASE` and `DISLINT_GATEWAY_URL` are for.

## Failure codes

| Message | Meaning |
|---|---|
| `E_ADAPTER_PATCH_FAILED` | The library is present but the shim could not redirect it, or a probe failed. Almost always an unsupported version. |
| `E_ADAPTER_ENV` | `DISLINT_API_BASE` was missing from the child environment (an internal wiring error). |

Both exit with code `3` from the bot process, which the runner reports as an adapter/environment
error, not a test failure.

## Adding another library

1. Use `adapter = "generic"` and confirm the library can be aimed with the environment contract.
2. If it cannot, the L1 pattern generalises: a file loaded before user code that rewrites the
   library's base URL and gateway constant, plus a probe that fails loudly. Add a shim under
   `internal/adapter/shims/`, embed it, and extend `Prepare`.
3. Add an entry to the version matrix above and an end-to-end example, because the only proof an
   adapter works is a real library passing a real suite.

## Version matrix

| Adapter | Tested | Range | Notes |
|---|---|---|---|
| `python` | discord.py 2.7.1 | 2.x | `sitecustomize.py`; needs `yarl` (a discord.py dependency) |
| `node` | discord.js 14.28.1, @discordjs/rest 2.6.3 | 14.x / 2.x | `--require` shim; ESM projects need a `--require`-compatible entry |
| `generic` | — | any | Env contract only |
