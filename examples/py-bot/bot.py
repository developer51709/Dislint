"""A minimal, ordinary discord.py bot.

Nothing in here knows about Dislint: the adapter redirects the library at the
local emulator and supplies DISCORD_TOKEN, exactly as a normal deployment
would supply a real token.
"""

import os

import discord

intents = discord.Intents.default()
intents.message_content = True

client = discord.Client(intents=intents)


@client.event
async def on_ready() -> None:
    print(f"logged in as {client.user} in {len(client.guilds)} guild(s)", flush=True)


@client.event
async def on_message(message: discord.Message) -> None:
    if message.author.bot:
        return
    if message.content.strip() == "!ping":
        await message.reply("pong")


client.run(os.environ["DISCORD_TOKEN"])
