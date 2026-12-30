# Lite: Personal agent and Bots & rooms

This stage switches off the persistent Personal and multi-bot orchestration products. Ordinary Chat, local scheduled jobs and externally configured native ACP sessions remain. No conversation, personal state file, old bot profile, room membership, or routine definition is deleted.

- Desktop: Personal agent and Bots & rooms settings, search and feature entries disappear. The Alma sidebar card and “Make Alma's main chat” are unavailable. Old cached Personal/room cards cannot hide the underlying ordinary chat rows or turn them into group chat views.
- Android: a saved Personal-home preference remains on disk but cannot replace the normal Lite chat list. Restoring an old Personal route removes only that product route from the current navigation stack and retains ordinary chat IDs. The old Bots/Rooms cache is not loaded and doesn't suppress ordinary chat rows. Full builds still use the old settings.
- Go: public Personal, Bot, Room and group directory routes are gated before the Node fallback. No bot orchestrator is installed. The lightweight Personal host object remains for shared thread-targeted webhook handling, but no Personal runtime attaches, no state-file wake, no personal startup cron hooks or internal Personal bridge traffic. Node's Personal initialization also returns immediately. Thread-targeted webhooks retain their existing path; personal inbox/dispatch webhooks fail as unavailable.
- A saved proactive check-in, via-agent job or job targeting an explicit non-default bot cannot schedule new execution or run as a plain chat. Ordinary routine jobs still schedule normally. Definitions and run histories are not removed.
- MCP client and ACP configuration, mobile Relay/FCM, and application identity remain unchanged.

## Evidence

Real Linux native SettingsView with the same local synthetic profile in Full and Lite.

| Full | Lite |
| --- | --- |
| [![Full](lite-evidence/phase5-full.png)](lite-evidence/phase5-full.png) | [![Lite](lite-evidence/phase5-lite.png)](lite-evidence/phase5-lite.png) |

Tests exercise real HTTP boundaries, prior Personal boot suppression and ordinary vs Personal schedule fixtures, real Express requests and native settings/legacy card handling. Existing threadshttp and acpsession package tests also run in Lite. Android CI checks the same product profile and saved navigation route, but no local SDK or physical Android device was used. Physical mobile Relay and push remain separate validation.

Remaining independent work: the Herdr-specific UI/service paths and legacy memory/activity companion feature surfaces. No physical dependency removal or production deployment yet.
