"use strict";
// A minimal, ordinary discord.js bot. Nothing here knows about Dislint: the
// adapter's --require shim redirects @discordjs/rest and discord.js's Client,
// and DISCORD_TOKEN comes from the emulator's fixture.

const { Client, Events, GatewayIntentBits } = require("discord.js");

const client = new Client({
  intents: [
    GatewayIntentBits.Guilds,
    GatewayIntentBits.GuildMessages,
    GatewayIntentBits.MessageContent,
  ],
});

client.once(Events.ClientReady, (ready) => {
  console.log(`logged in as ${ready.user.tag} in ${ready.guilds.cache.size} guild(s)`);
});

client.on(Events.MessageCreate, async (message) => {
  if (message.author.bot) return;
  if (message.content.trim() === "!ping") {
    await message.reply("pong");
  }
});

client.login(process.env.DISCORD_TOKEN);
