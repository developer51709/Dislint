"use strict";
/**
 * Dislint L1 shim for discord.js.
 *
 * Loaded with `node --require` before the bot, so it can replace the exported
 * REST and Client classes while both are still unimported. Two patches are
 * applied because discord.js may build its REST client either way:
 *
 *   1. @discordjs/rest's REST subclass that defaults `api` to the emulator.
 *   2. discord.js's Client subclass that injects `rest.api` into options.
 *
 * Modules are resolved from the *bot's* working directory, not from this
 * shim's temp directory: resolution is relative to the importing file, and a
 * shim that cannot see the bot's node_modules would otherwise patch nothing
 * and let the bot talk to real Discord.
 *
 * Each patch is probed immediately. A patch that silently stops applying is
 * the worst failure mode this product can have, so it exits loudly instead.
 */

const path = require("path");
const { createRequire } = require("module");

const apiBase = process.env.DISLINT_API_BASE;
if (!apiBase) {
  console.error("dislint: E_ADAPTER_ENV DISLINT_API_BASE is not set");
  process.exit(3);
}

function fail(detail) {
  console.error(
    "dislint: E_ADAPTER_PATCH_FAILED " +
      detail +
      ". Supported: discord.js 14.x with @discordjs/rest 2.x. " +
      'Fall back to adapter = "generic" and pass rest: { api } yourself.'
  );
  process.exit(3);
}

// Resolve from the project directory, which is the bot's cwd.
const botRequire = createRequire(path.join(process.cwd(), "__dislint_resolve__.js"));

// --- 1. @discordjs/rest -------------------------------------------------
let restPath;
try {
  restPath = botRequire.resolve("@discordjs/rest");
} catch (_) {
  fail("@discordjs/rest is not installed next to " + process.cwd());
}

{
  const rest = require(restPath);
  const BaseREST = rest.REST;
  if (typeof BaseREST !== "function") {
    fail("@discordjs/rest does not export REST");
  }

  class DislintREST extends BaseREST {
    constructor(options) {
      const opts = { ...(options || {}) };
      if (!opts.api) opts.api = apiBase;
      super(opts);
    }
  }

  let patched = false;
  try {
    rest.REST = DislintREST;
    patched = rest.REST === DislintREST;
  } catch (_) {
    patched = false;
  }
  if (!patched && require.cache[restPath]) {
    require.cache[restPath].exports = Object.assign({}, rest, { REST: DislintREST });
    patched = require.cache[restPath].exports.REST === DislintREST;
  }
  if (!patched) fail("@discordjs/rest exports are not writable");

  const probe = new require.cache[restPath].exports.REST({});
  const api = probe && probe.options && probe.options.api;
  if (!String(api).startsWith(apiBase)) {
    fail("@discordjs/rest ignored the patched api base (got " + api + ")");
  }
}

// --- 2. discord.js Client ----------------------------------------------
let djPath;
try {
  djPath = botRequire.resolve("discord.js");
} catch (_) {
  fail("discord.js is not installed next to " + process.cwd());
}

{
  const dj = require(djPath);
  const BaseClient = dj.Client;
  if (typeof BaseClient !== "function") {
    fail("discord.js does not export Client");
  }

  class DislintClient extends BaseClient {
    constructor(options) {
      const opts = { ...(options || {}) };
      opts.rest = { api: apiBase, ...(opts.rest || {}) };
      super(opts);
    }
  }

  let patched = false;
  try {
    dj.Client = DislintClient;
    patched = dj.Client === DislintClient;
  } catch (_) {
    patched = false;
  }
  if (!patched && require.cache[djPath]) {
    require.cache[djPath].exports = Object.assign({}, dj, { Client: DislintClient });
    patched = require.cache[djPath].exports.Client === DislintClient;
  }
  if (!patched) fail("discord.js Client export is not writable");

  const ClientNow = require.cache[djPath].exports.Client;
  const probe = new ClientNow({ intents: 1 });
  const api = probe && probe.rest && probe.rest.options && probe.rest.options.api;
  if (!String(api).startsWith(apiBase)) {
    fail("discord.js Client rest api did not take effect (got " + api + ")");
  }
  probe.destroy();
}
