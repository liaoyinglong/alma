# Lite: built-in long-term Memory and screen Activity Recorder

The earlier Lite profile stopped automatic memory retrieval, extraction, sleep and
companion injection. But independently enabled screen capture had its own native
and Node startup paths, and old Settings and API entry points still offered these
features. This pass closes that gap.

- Desktop omits Memory and Activity Recorder in Settings, search, direct settings
  restoration and command-palette toggles. General Chat history and background
  model settings are separate; ordinary chat and external MCP remain enabled.
- Go does not instantiate the Activity service or elect a native recording owner
  while Lite is active. Saved recorder configuration (including legacy enabled
  state) cannot wake Node merely to capture/analyze or upgrade its settings.
- Node does not initialize/prime the Activity Recorder stack, save inferred
  opt-ins, generate activity-derived new-chat suggestions, or accept recorder
  bridge operations. Disabled routes and the memory socket are fenced before
  forwarding/idempotency. Go does not register built-in Memory maintenance
  or Activity Recorder routes in Lite.
- Stored settings, memory rows, old activity data, files and transcript history
  remain as-is. Compatibility code for old explicit memory references and their
  data/table access remains for now; the Full profile remains a path to manage
  or independently export old records. No schema cleanup is attempted.
- Ordinary MCP tools (including the user's independent memory tools), ACP
  configurations, screen/remote helpers, paired-device connections, ordinary
  thread history, skills and Relay are not disabled.

The Go tests verify that previously enabled recorder preferences do not start
its runtime or wake the sidecar; the two profile routes are tested through the
public HTTP handler. Node tests run the real Express middleware against a
loopback listener. These fixtures do not capture any real desktop or query a
model/provider account.

See also [Android acceptance](android-lite-acceptance.md) for local isolated
Chat, debug APK and the Android CI path. This pass did not change mobile
pairing, notification registration, schema, or app identity.

## Native desktop evidence

Actual Linux MyGo SettingsView test-renderer screenshots at the same revision,
using an isolated HTTP fixture and the expanded More navigation. Both screenshots
show the same core Chat configuration: streaming, model, context compaction,
ACP provider entry, MCP client and remote access. Lite removes Memory and
Activity Recorder along with the previously disabled product pages.

| Full | Lite |
| --- | --- |
| [![Full Settings](lite-evidence/phase8-full.png)](lite-evidence/phase8-full.png) | [![Lite Settings](lite-evidence/phase8-lite.png)](lite-evidence/phase8-lite.png) |

The native test additionally checks stale settings navigation, saved enabled
flags, settings-search results and preservation of core tabs. Both profiles
passed locally. These are actual native component renders, not generated
mock-ups; no production screen recording or user data was involved.
