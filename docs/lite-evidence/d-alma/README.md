# D-Alma shared-server desktop evidence

These are captures of the actual Go/Mygo native renderer, not design mockups.
The backend and UI used isolated temporary directories; the project, model name,
and transcript are synthetic. No model/API account, real user database, phone,
external Relay or MCP process was accessed.

- [Waiting for shared server](waiting-for-shared-server.png): the client does not
  start a second backend when the configured server is unavailable.
- [Connected shared chat](d-alma-connected-shared-chat.png): two independent
  D-Alma native App connection states attach to the same running Go backend via
  the normal HTTP and WebSocket APIs, load one persisted project and conversation,
  then close one client. The other still reads the two messages and renders the
  normal composer, which was not used to invoke a model.

Reproduce on a Go/native development machine with
`bash scripts/d-alma-renderer-fixture.sh /tmp/d-alma-shots`. The fixture migrates
only its own temporary SQLite database. It uses the ordinary Go health, workspace,
thread and history APIs, with an unavailable Node process and a loopback-only
account/capability fixture; no claim is made about Node-only features here.
`TestDAlmaServerSharedSessions` separately tests both Full and Lite server
profiles through two HTTP clients against real migrated SQLite data.

This demonstrates independent connected native state machines, not simultaneous
installation of the macOS, Windows, Linux or Android packages. The Full UI
comparison could not complete against the intentionally Node-less fixture's
second connection. Full upstream desktop's daemon management and mobile Relay
over the internet are not exercised.
