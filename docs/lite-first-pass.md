# Lite profile — first pass

This is a reversible runtime reduction, not a mass source or database deletion.

## What changes

* Built-in Chat: compact core prompt, no automatic companion persona, persona growth, selfie/travel/mood instructions, onboarding for external channels, automatic memory, cross-chat task/memory injection, or music/infographic prompt. Explicit USER.md and SECURITY.md, date, working directory, permissions, read-only authority, Markdown links, ordinary history and notification protocol remain.
* ACP: keep its existing native transport, session lifecycle and short head; remove Alma-specific automatic file/retrieved memory and persona sections. No modification of the external agent's own instructions or stored session.
* Go and Node: no automatic memory retrieval/extraction, memory sleep scheduler or Go soul growth; no automatic product channel bot Boot (Telegram, Discord, Feishu/Lark, Weixin, Raft, DingTalk). Existing routes and stored data are intentionally retained. Explicit historical data management is not removed.
* 14 bundled product skills are not offered, injected, or callable via the normal Skill tool in Lite (board, bots, discord, herdr, legion, memory-management, personal-agent, self-management, self-reflection, selfie, team, telegram, travel, voice). Personal/project skills are not silently disabled or deleted. Normal file, web, thread and relay-setup skills remain. This is a product capability filter, not a new security sandbox for arbitrary Bash or external agents.
* Desktop: ordinary chat sidebar by default, no companion toggle or Herdr side in Lite. Android defaults to Chats and Alma only; explicit phone settings remain respected. Pairing, app identity, Relay transport and notifications are unchanged.

Lite is on by default on this branch. Launch both desktop and backend with `ALMA_LITE=0` to compare the upstream runtime (does not change the Android app's default launch preference). No persisted user settings are overwritten. Old stored prompt context remains replayable for existing threads; a fresh chat is recommended for clean measurement. Reusing a previous native ACP session may retain its earlier prompt until that session naturally reopens. Do not clear the user's session or memory files.

## Reproducible prompt measurements

Run `ALMA_LITE=0 pnpm exec vitest run electron/turn-prompt.golden.test.ts`. Go's mirrored test validates exact SHA-256 of the system prompt and dynamic/once blocks against the same fixtures. The test logs the project's existing estimated tokens, split by stable system / dynamic / once-only blocks. These are **synthetic fixtures, estimates of base prompt only**, not provider-reported costs or total request tokens (tool schemas, selected skill contents, guide additions, transcript, provider/Agent-native system prompt and cache usage are excluded).

| Fixture | Full system/dynamic/once | Lite system/dynamic/once | Total estimate |
| --- | ---: | ---: | ---: |
| macOS busy built-in chat | 8687 / 86 / 21 | 2024 / 81 / 0 | 8794 → 2105 (−76.1%) |
| Windows Git Bash built-in chat | 8089 / 81 / 26 | 1318 / 75 / 0 | 8196 → 1393 (−83.0%) |
| macOS ACP | 460 / 86 / 12 | 444 / 81 / 0 | 558 → 525 (−5.9%) |
| Windows plain/tool-off | 257 / 73 / 0 | 214 / 47 / 0 | 330 → 261 (−20.9%) |

The larger gains are in built-in Chat, not ACP whose base prompt was already short. Actual total provider costs vary and must be measured with the same model and a fresh test conversation.

## Verification and remaining work

* Use the full-mode upstream regression suite with `ALMA_LITE=0`; new Lite tests explicitly cover the default profile, prompt parity and forbidden built-in skill invocation, and automatic memory no-op. Run Go prompt/persona/mood/memories/liteprofile/turnprep tests and the original thread ledger, ACP prompt, mobile relay key/status unit tests.
* Native Desktop/Android build and real off-LAN relay interaction are release gates, not proven by this fixture. Use a disposable desktop data directory and test pairing. Keep production pairing, connection credentials, E2EE, app signing/Firebase and Relay deployment untouched. Verify live/reconnect separately from locked-screen push.
* Next: isolate/hide remaining Voice controls, Alma-exported MCP Server (MCP client decision deferred), People/Team/Personal/Bot Rooms/Channels and other routes/background processes. Remove code/dependencies module by module only after core user journeys pass. No automatic update of a production installation, release, migration or deletion here.
