# Lite: Team and People

This stage removes the shared Team workspace and People directory from the Lite app; it does **not** replace the phone's Remote access/Relay or ACP. No schema migration, saved preference rewrite, credential reset or data deletion is required.

| Interaction | Lite (default) | Full (`ALMA_LITE=0`, then restart) |
| --- | --- | --- |
| Desktop → Settings → More → Connect | No People or Team. Searching settings, the command palette, and “Features shown” can't bring them back. | People and Team are shown. |
| Open a saved Team view or Team invite | No Team view or Team connection; restoring a saved Team page falls back to Chat. | Existing Team navigation. |
| Request `/api/team/…`, `/api/people/…` or try the Team socket | Go responds 404 before its Node fallback. Direct Node HTTP returns 404; direct Node websocket closes with 1008 before subscribing. | Normal handler registration and dispatch. |
| Restart with old Team membership/host settings or saved channel tokens | No Team listener/tunnel/member runtime; old bot preferences alone no longer demand a Node sidecar. | Original startup rules apply. |
| Open ordinary Chat, Agents, MCP client settings or Remote access | Remain available. Team destinations aren't returned by the Go bot target list, including to Android. | Remain available. |

**Screenshots** (same code, Linux native MyGo SettingsView; synthetic settings and loopback HTTP, not a traced or redrawn mockup). Open the full-size images and compare **More → Connect**. Other items, such as Voice and Personal agent, are intentionally still visible at this stage.

| Full | Lite |
| --- | --- |
| [![Full native settings](lite-evidence/phase2-full.png)](lite-evidence/phase2-full.png) | [![Lite native settings](lite-evidence/phase2-lite.png)](lite-evidence/phase2-lite.png) |

**Repeat the local checks** without an account or external network service:

```sh
(cd server-go && go test -count=1 ./internal/liteprofile ./internal/server -run 'TestCollaborationPath|TestLiteCollaboration|TestNodeServiceReason')
pnpm exec vitest run electron/lite-profile.test.ts
shots="$(mktemp -d)"
(cd desktop-native && ALMA_LITE_UI_SHOTS="$shots" go test -count=1 ./internal/app -run '^TestLiteCollaboration(Settings|LegacyRestore)$')
```

The desktop harness drives the real native components; Go tests call the public handler and inspect runtime/route registration; Node tests exercise the actual Express middleware using a loopback socket. None prove real provider streaming, Android off-LAN pairing/reconnect, or locked-screen FCM. These need a separately authorized test profile/device. Existing Android launch settings (including an explicit Personal preference) and mobile Relay registration, transport, app ID and credentials are unchanged.

Next slices: remaining Channels and Voice UI/API/runtime, the **outgoing** Alma MCP server (without disabling MCP clients), Personal/Bot Rooms and Herdr surfaces. Historical records stay on disk when a surface is hidden.
