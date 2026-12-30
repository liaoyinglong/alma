# Lite: Voice

The next slice disables *new* voice activity. It deliberately does not erase previously recorded audio, remove attachment support, alter the App ID, change push/Relay or discard saved voice preferences.

- **Desktop**: Voice settings and their search/palette entries are unavailable. Old settings cannot start mic capture, read replies automatically, or read notifications. Read-aloud controls no longer appear on text replies. Historical audio notes remain playable.
- **Android**: the app's default Lite build hides Voice settings, chat/ACP microphone and hold-to-talk affordances, and read-aloud; its capture and speech entry points also reject new activity. A full comparator can be built using ALMA_LITE=0; existing preferences are not reset. Ordinary keyboard input and external OS accessibility features are not altered.
- **Server**: the public Go and direct Node HTTP entry points reject TTS, STT, voice-note upload/new voice send and dictation paths before fallback/cache. Normal chat, mobile relay, general files including previously saved audio, configured remote MCP/ACP and provider routes remain unaffected. Go omits the standalone voice service route registrations. This is a runtime profile gate, not deleting the voice implementation.

## Evidence

The two images below are captured from the real Linux native SettingsView using a synthetic local profile:

| Full | Lite |
| --- | --- |
| [![Full](lite-evidence/phase3-full.png)](lite-evidence/phase3-full.png) | [![Lite](lite-evidence/phase3-lite.png)](lite-evidence/phase3-lite.png) |

Checks: Go public handler plus profile tests, Express middleware loopback request tests, native Settings and legacy preference tests. Android adds a CI compile/test of the Lite build and historical voice-note model; no Android SDK/device was available in the local environment. No claims of physical microphone, real provider, mobile-data Relay or FCM verification.

## MCP boundary

The settings label “MCP servers” is a tool configuration UI; it is also used for ACP. It is not the export of Alma's chat as an MCP endpoint. The Computer Use helper's MCP stdio endpoint and ACP tool proxy also have internal callers. No MCP routes, clients, bridge, helpers or existing configuration are changed here. Any separate decision on those integrations belongs in a distinct change.
