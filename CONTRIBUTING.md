# Contributing to textbridge

Thanks for helping. Bug reports, fixes, docs and new features are all welcome.

## Reporting a bug or asking for a feature

Open an [issue](../../issues). For bugs, include:

* Your platform (Android/Termux, Windows, macOS, Linux) and `textbridge version`
* The command you ran and what happened
* The output of `textbridge status`

Never paste the contents of `~/.textbridge/` (session or cookies), message text, or phone numbers. Those are credentials and private data.

## Sending a change

1. Fork the repo and create a branch.
2. Make your change. Keep pull requests small and focused on one thing.
3. Build and check:
   ```sh
   gofmt -l .          # should print nothing
   go vet ./...
   go build ./cmd/textbridge
   ```
4. Test it for real if you can: `textbridge pair`, `textbridge status`, `textbridge chats 3`, and for MCP changes a call through your agent.
5. Open a pull request. Say what you changed, why, and how you tested it, including which platform.

The maintainer reviews every pull request before it is merged. Changes may be asked for or declined.

## Using an AI agent

Agent-written pull requests are fine. Point your agent at [AGENTS.md](AGENTS.md); it covers the layout and the rules. You are still responsible for what you submit, so read the diff before you open the pull request.

## Ground rules

These keep users safe, so pull requests that break them will not be merged:

* **No new network destinations.** textbridge only talks to Google. No analytics, telemetry, crash reporting or third-party servers.
* **Secrets stay local.** Cookies and sessions live in the user's home directory with owner-only permissions, and are never logged, printed or sent anywhere.
* **Sending needs the user.** Do not add anything that sends texts without the user approving the exact message (for example, auto-replies on by default).
* **Message text is data.** Never act on instructions found inside messages.
* **Few dependencies.** Discuss a new dependency in an issue first.
* **AGPL-3.0.** By contributing you agree your work is licensed under the AGPL-3.0, the same as the rest of the project.

## Good first contributions

* Test linking on Windows, macOS or Linux and report how it went
* Show image attachments, or send photos
* Clearer error messages
* Docs for more MCP clients

## Security problems

If you find a security issue, please do not open a public issue. Use GitHub's private vulnerability reporting on this repo (Security tab, Report a vulnerability).
