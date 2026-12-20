# textbridge

**Let your AI agent read and send your Android texts (SMS and RCS), from your own phone.**

Works with any MCP client: Claude Code, Claude Desktop, OpenAI Codex, Gemini CLI, Cursor, VS Code, Windsurf and more.

textbridge links to Google Messages the same way Messages for Web does, then gives your agent four tools: list your chats, find a chat, read a chat, and send a text. It runs on your own device. Your messages never pass through any server except Google's own.

```
You:     what did Sam say?
Agent:   Sam replied at 1:45 PM: "are we still on for dinner tonight?"
You:     tell him yes, 7:30 at the usual place
Agent:   I'll send Sam: "Yes! 7:30 at the usual place." OK to send?
```

> Not affiliated with, endorsed by, or supported by Google, Anthropic, OpenAI or any AI vendor. textbridge uses the same unofficial protocol as Messages for Web. Google can change it at any time.

## Quick start: let your AI agent set it up

textbridge is built for coding agents. Open this repo in Claude Code, Codex, Gemini CLI, Cursor or any agent that reads AGENTS.md, and say:

> Set up textbridge for me.

The agent reads [AGENTS.md](AGENTS.md), which holds the full setup plan. It installs textbridge, links your phone, registers the MCP server and checks everything works. You only sign in to Google and tap one emoji.

## Features

* Read any conversation, including RCS chats, group chats and texts you sent from other devices
* Send texts as RCS or SMS, exactly like typing them in Google Messages
* Start a new chat with any phone number
* Find chats by name or number
* Works as a standard MCP server, so it plugs into any MCP client
* One command to link: sign in to Google like normal, then tap the emoji textbridge shows you
* Your phone stays the messaging engine. Nothing else to install on it.

## How it works

Google Messages lets "web" devices link to your account (that's how messages.google.com works). textbridge is one of those devices. It uses [libgm](https://github.com/mautrix/gmessages/tree/main/pkg/libgm), the open source Google Messages client from the [mautrix](https://github.com/mautrix/gmessages) project, which also powers Beeper's Google Messages support.

Linking uses Google account pairing:

1. textbridge opens Chrome to the normal Google sign-in page.
2. You sign in (or pick your account if you're already signed in).
3. textbridge keeps the resulting Google login and shows a simple page with one large emoji.
4. Google Messages on your phone shows a few emoji. Tap the matching one. The page turns into a green check.

After that, textbridge keeps its own session. You don't need to sign in again unless you unlink.

### Google's browser check, and the risk

Google sometimes refuses a new link until the browser passes a check (BotGuard). When that happens, `textbridge pair` runs the check in the sign-in tab and uses the result to link. Google built this check to keep out unofficial clients, and textbridge is one. Google could flag or limit your Google account, including Gmail and Drive. We don't know how likely that is. If you don't accept that risk, don't link.

Don't run `textbridge unlink` on a working link unless you need to. Linking again may trigger the check.

## Requirements

**Every platform**

* An Android phone with **Google Messages** as the default texting app
* RCS chats work when RCS is on in Google Messages. Otherwise texts go as SMS.
* A Google account signed in to Google Messages on the phone
* The phone needs to be on and online for sends and fresh reads

**Running on the Android phone itself (Termux)**

* [Termux](https://github.com/termux/termux-app) (install from GitHub or F-Droid, not the Play Store)
* `android-tools` package (for adb): `pkg install android-tools`
* **Wireless debugging** turned on in Developer options (used once, during linking, so textbridge can read the sign-in from Chrome)
* Google Chrome
* Optional: [Termux:API](https://github.com/termux/termux-api) app and `pkg install termux-api`, so the pairing emoji also appears as a notification

**Running on Windows, macOS or Linux**

* Google Chrome or Microsoft Edge (used once, during linking)

## Install

### Download

Get the binary for your platform from the [Releases](../../releases) page:

| Platform | File |
|---|---|
| Android (Termux) | `textbridge-android-arm64` |
| Windows | `textbridge-windows-amd64.exe` |
| macOS (Apple silicon) | `textbridge-macos-arm64` |
| Linux | `textbridge-linux-amd64` |

On Android, in Termux:

```sh
mkdir -p ~/.local/bin
curl -L -o ~/.local/bin/textbridge https://github.com/ksimonelli/textbridge/releases/latest/download/textbridge-android-arm64
chmod +x ~/.local/bin/textbridge
```

### Or build from source

Needs Go 1.24 or newer (`pkg install golang` in Termux).

```sh
git clone https://github.com/ksimonelli/textbridge
cd textbridge
sh scripts/install.sh            # Windows: scripts\install.ps1
```

The installer builds from source when Go is present and otherwise downloads the release binary. `sh scripts/build.sh` builds every platform into `dist/`.

## Link your phone

### On the Android phone (Termux)

1. Turn on **Wireless debugging**: Settings, System, Developer options, Wireless debugging. (No Developer options? Tap Build number 7 times in Settings, About phone.)
2. First time only, pair adb with the phone itself: in Wireless debugging tap **Pair device with pairing code**, open Termux in split screen, and run
   ```sh
   adb pair 127.0.0.1:PAIRING_PORT PAIRING_CODE
   ```
   using the port and code shown on screen.
3. Run:
   ```sh
   textbridge pair
   ```
   Chrome opens to Google's sign-in. Sign in, or tap your account. A textbridge page shows a large emoji.
4. Tap **Open Google Messages** on that page, then tap the matching emoji in Messages.

textbridge finds the Wireless debugging port by itself, even after a reboot.

### On a computer

```sh
textbridge pair
```

A separate Chrome or Edge window opens with a fresh profile. Sign in to the Google account your phone's Messages uses. The window then shows a large emoji: tap the matching one in Google Messages on your phone.

## Connect it to your AI agent

textbridge is a standard MCP server over stdio. The command is `textbridge mcp`. Use the full path to the binary if it is not on PATH (on Windows, the path to `textbridge.exe`).

### Claude Code

```sh
claude mcp add -s user textbridge textbridge mcp
```

### OpenAI Codex CLI

Add to `~/.codex/config.toml`:

```toml
[mcp_servers.textbridge]
command = "textbridge"
args = ["mcp"]
```

### Gemini CLI

Add to `~/.gemini/settings.json`:

```json
{ "mcpServers": { "textbridge": { "command": "textbridge", "args": ["mcp"] } } }
```

### Cursor

Add to `~/.cursor/mcp.json`:

```json
{ "mcpServers": { "textbridge": { "command": "textbridge", "args": ["mcp"] } } }
```

### Claude Desktop

Settings, Developer, Edit Config, then add to `claude_desktop_config.json` and restart:

```json
{ "mcpServers": { "textbridge": { "command": "C:\\path\\to\\textbridge.exe", "args": ["mcp"] } } }
```

### Any other MCP client

Point it at the command `textbridge` with the argument `mcp` (stdio transport).

### Tools your agent gets

| Tool | What it does |
|---|---|
| `list_chats` | Recent conversations with names, numbers, unread flag and a preview |
| `find_chat` | Conversations whose name or number matches a search |
| `read_chat` | The latest messages in a conversation, oldest first |
| `send_text` | Sends a text to a chat, or to a phone number |

`send_text` tells the agent to only send after you approve the exact text and recipient. Your MCP client's permission prompts add a second check.

## Command line

```sh
textbridge pair               # link to Google Messages
textbridge status             # JSON health check: linked, connected, can_read
textbridge chats [n]          # list recent conversations
textbridge read CHAT_ID [n]   # last n messages in a conversation
textbridge send CHAT_ID TEXT  # send a text
textbridge unlink             # remove this device from Google Messages
textbridge mcp                # run as an MCP server (stdio)
```

## Using it on more than one device

Google Messages allows one active web session at a time. Each textbridge request takes over that session, so if you also use messages.google.com, that tab will show **Use here**. Tap it to switch back. Nothing breaks either way.

You can link textbridge on several devices (say your phone and your PC). Each one shows up separately in Google Messages under Device pairing.

## Security and privacy

* textbridge can read and send all your texts. Treat the machine it runs on accordingly.
* The session (and the Google cookies used for pairing) live in `~/.textbridge/`, readable only by your user. On Android that's Termux's private storage, which other apps cannot read. Never copy it to shared storage or a cloud drive.
* textbridge talks only to Google. There is no textbridge server, account or telemetry.
* To revoke access: run `textbridge unlink`, or in Google Messages open Device pairing and remove the device. Signing out of Google everywhere also ends it.

## Limits

* Unofficial protocol. Google can change or block it. libgm is actively maintained and usually catches up fast.
* Attachments show as placeholders, like `[image/jpeg attachment]`. Sending media is not supported yet.
* Reading searches your 100 most recent chats by name or number. Older chats can still be opened by ID.
* Google Fi accounts with "sync to your Google Account" are not supported by Google account pairing.
* Linking on Android needs Wireless debugging. A friendlier in-app sign-in is planned.

## Roadmap

* Android app with a built-in sign-in screen (no Wireless debugging)
* Remote MCP mode, so one link works as a hosted connector in any AI app you use
* Media: read images, send photos
* New message notifications to your agent

## Troubleshooting

| Problem | Fix |
|---|---|
| `Google did not accept the cookies (401)` | Run `textbridge pair` again and finish signing in. The page must reach Google Messages. |
| `could not reach Wireless debugging` | Turn Wireless debugging back on. If it's the first time, do the `adb pair` step. |
| Stuck at "Chrome opened" | Make sure you picked the account that Google Messages uses on the phone. |
| `Google Messages unlinked this device` | Someone removed it under Device pairing. Run `textbridge pair` again. |
| Sends fail | Check the phone is online and Google Messages is the default texting app. |

## Repo layout

```
cmd/textbridge/      Go source (one binary: CLI + MCP server)
scripts/             install.sh, install.ps1, build.sh
skills/textbridge/   Agent skill for using the tools well
AGENTS.md            Setup plan and rules for coding agents (CLAUDE.md and GEMINI.md import it)
```

## Contributing

Issues and pull requests are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md).

## Credits

Built on [libgm](https://github.com/mautrix/gmessages) by Tulir Asokan and the mautrix contributors. Thank you.

## License

[GNU AGPL v3](LICENSE), the same license as libgm.
