# Lite: Channels

The external messenger and plugin channel products are unavailable. This is separate from the Android/Desktop Remote access transport.

- Desktop Settings no longer lists Channels; the settings search and command palette match the profile. Bot profile channel/group binding controls are hidden; ordinary chat and its MCP tools remain.
- Existing routine destinations are preserved. External delivery cannot run in either Go or Node. A routine can still keep results locally; the delivery picker offers Alma rather than an external target. A saved external destination is shown as disabled until deliberately changed, not silently deleted.
- Go's channel brains are absent (Telegram, Discord, Feishu/Lark, Weixin, Raft and plugin channel service). Legacy settings writes and restart methods cannot initialize these bots or the DingTalk bridge. Core plugin host remains available; a plugin's attempted chat registration receives an inert handle without bridge, file fetch or delivery.
- The HTTP gate blocks public channel configuration, test, login, send and bind routes before caching/fallback, not /api/chat/completions, /api/settings, ordinary files, ACP, mobile Relay or MCP. Existing channel messages and mappings are not deleted.
- Android does not expose a standalone channel settings page; its bot profile binding/membership and routine destination choices now follow the same Lite build profile. Historical data remains stored.
- Residual Herdr boot and settings-change paths no longer start its runtime or install its helper skills in Lite. Its broader API/UI/remote transport and Personal/Bot Rooms remain separate work; no remote-access transport has been cut.
- The user explicitly chose to **keep** the Alma MCP client and ACP MCP configuration. Computer Use and internal tool proxies have not been touched.

## Evidence

Real Linux native SettingsView (synthetic local profile; no personal data or actual channel service).

| Full | Lite |
| --- | --- |
| [![Full](lite-evidence/phase4-full.png)](lite-evidence/phase4-full.png) | [![Lite](lite-evidence/phase4-lite.png)](lite-evidence/phase4-lite.png) |

Go tests drive public ServeHTTP, assert absent brains, and call nil runtime restart/settings callbacks and cron delivery to prove they short-circuit before even reading tokens. Vitest tests drive the real Express gate and plugin bridge with network/file fetch explicitly forbidden. Native settings test opens More and checks settings/search. Android compile and JVM checks are delegated to CI (SDK/device not available here). No live bot, login, production pairing, mobile data network or locked-screen push was exercised.
