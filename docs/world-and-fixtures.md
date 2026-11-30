# World and fixtures

The world is the state Dislint serves: guilds, channels, roles, members and messages. It is built
from one fixture file, which is the only thing you write to define your test environment.

## Fixture shape

```json
{
  "bot": {
    "id": "100000000000000001",
    "username": "DislintBot",
    "permissions": ["VIEW_CHANNEL", "SEND_MESSAGES", "READ_MESSAGE_HISTORY", "EMBED_LINKS", "ATTACH_FILES"]
  },
  "guilds": [
    {
      "id": "900000000000000001",
      "name": "Dislint Test Guild",
      "owner_id": "300000000000000001",
      "roles": [
        { "id": "900000000000000010", "name": "Moderator", "color": 3447003,
          "hoist": true, "position": 5, "permissions": "1099511627776", "mentionable": true }
      ],
      "channels": [
        { "id": "200000000000000001", "type": 0, "name": "general", "topic": "general chat" }
      ],
      "members": [
        { "user": { "id": "300000000000000001", "username": "owner", "discriminator": "0" },
          "nick": null, "roles": ["900000000000000010"],
          "joined_at": "2026-01-01T00:00:00.000000+00:00" }
      ],
      "messages": []
    }
  ]
}
```

### `bot`

| Key | Default | Meaning |
|---|---|---|
| `id` | `100000000000000001` | The bot's user ID; `@me` resolves to this |
| `username` | `DislintBot` | Display name |
| `token` | built-in token-shaped default | Token the emulator accepts |
| `role` | `DislintBot` | Name of the role created for the bot if it does not exist |
| `permissions` | view/send/read/attach/embed | Permissions granted to the bot's role |

`permissions` is the single most useful knob in a fixture: drop `SEND_MESSAGES` and the REST API
starts answering `403`, which is how you test that your bot handles being denied.

### `guilds[]`

Guilds may omit almost everything; the loader fills in what every real guild has.

| Key | Default |
|---|---|
| `id` | generated `10000000000000NNNN` |
| `name` | `Dislint Test Guild` |
| `owner_id` | the member named `@owner`, else the first member, else the bot |
| `roles[]` | `@everyone` is always added first |
| `channels[]` | IDs generated `20000000000000NNNN`, names `channel-N`, positions by index |
| `members[]` | IDs generated `30000000000000NNNN`, `joined_at` now |
| `messages[]` | empty |

The bot is always added as a member with a role carrying its permissions, so a fixture that lists no
members at all still has a working bot.

### Generated `@everyone`

Every guild gets an `@everyone` role whose ID equals the guild ID, granting `VIEW_CHANNEL`,
`SEND_MESSAGES`, `READ_MESSAGE_HISTORY`, `ADD_REACTIONS` and `EMBED_LINKS`. That is what makes a
minimal fixture usable without thinking about permissions.

## Referencing things

Suites, dispatches and paths refer to fixture objects by name or ID, interchangeably:

| Reference | Resolves |
|---|---|
| `#general` or `general` or `200000000000000001` | channel |
| `@user` or `user` or `300000000000000002` | member |
| `bot` | the bot's member |
| `900000000000000010` or `Moderator` | role |

`dislint inspect world --fixture path/to/fixture.json` prints the fully-built world as JSON, which is
the fastest way to see the IDs and defaults you actually got.

## Permissions

Permission values are Discord's documented bit positions:

| Name | Bit |
|---|---|
| `CREATE_INSTANT_INVITE` | 0 |
| `KICK_MEMBERS` | 1 |
| `BAN_MEMBERS` | 2 |
| `ADMINISTRATOR` | 3 |
| `MANAGE_CHANNELS` | 4 |
| `MANAGE_GUILD` | 5 |
| `ADD_REACTIONS` | 6 |
| `VIEW_AUDIT_LOG` | 7 |
| `VIEW_CHANNEL` | 10 |
| `SEND_MESSAGES` | 11 |
| `MANAGE_MESSAGES` | 13 |
| `EMBED_LINKS` | 14 |
| `ATTACH_FILES` | 15 |
| `READ_MESSAGE_HISTORY` | 16 |
| `MENTION_EVERYONE` | 17 |
| `MANAGE_ROLES` | 28 |
| `MANAGE_WEBHOOKS` | 29 |

Fixtures write these names; the loader converts them to the decimal string the API transmits.
Unknown names are ignored, so a fixture written for a newer Discord still loads.

### Effective permissions

`Effective(guild, channel, member)` follows Discord's precedence:

1. Union of `@everyone`'s permissions and the permissions of the member's roles.
2. **Owner or `ADMINISTRATOR` short-circuits** to all permissions.
3. Channel overwrites are applied in the order `@everyone` → roles → member, each as
   `deny` cleared then `allow` set.

Overwrite entries are matched by `type` (`0` role, `1` member) and ID, so a member-level overwrite
beats a role-level one, which beats `@everyone` — the same ordering that surprises people in
production, which is exactly why it is worth testing.

## IDs and snowflakes

IDs are decimal strings, as on the wire. The world's `Snowflake` type accepts **either** a string or
a JSON number when decoding, because `discord.py` sends nested IDs such as
`message_reference.channel_id` as numbers. Rejecting the numeric form would turn a valid client
request into a `50109 invalid JSON` error. Everything Dislint emits is a string.

New messages get a snowflake-shaped ID derived from the current clock plus a per-world sequence
counter, so IDs are unique and monotonic within a run. They are not yet derived from a virtual
clock — see [configuration](configuration.md#emulator) for the honest status of `clock`.

## Seeding messages

`messages[]` inside a guild accepts the same fields the API returns (`channel_id`, `author`,
`content`, `timestamp`, …). A message with only `channel_id` and `content` is valid; the loader fills
the ID, timestamp, empty mention/attachment/embed arrays, and the guild ID. `author.username` is
resolved against the guild's members when `author.id` is absent, so you can seed history with names
instead of snowflakes.
