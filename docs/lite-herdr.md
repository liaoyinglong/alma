# Lite: Herdr agent dashboard

Herdr is a distinct terminal/pane and coding-agent dashboard. It is not the built-in Chat's ACP adapter. However, the actual remembered-computer transport is historically named herdr-remote, and native Remote Desktop/Chat use that transport. A broad removal of all similarly named routes would break them.

## Boundaries

- Desktop and Android always use Alma Chat rather than restoring the standalone Herdr agent pane dashboard in Lite. General settings hide Herdr-only choices, notifications, agent-skill management and sleep settings. Existing preferences remain on disk. Remote Desktop's screen route and independent Boards/Legion navigation are not silently removed.
- Go does not construct the Herdr runtime in Lite. Node does not instantiate its second service or reconnect its Go agent hub. Existing boot-needed checks and saved settings writes cannot install/remove Alma's copies of external coding-agent skills or start Herdr. Existing managed files and user-owned skills are left untouched.
- Agent-only /api/herdr and /ws/herdr operations are 404 before cache/Node forwarding (Node socket closes before subscribing). The remembered-computer check uses GET /api/herdr/info, so Lite returns valid offline JSON with the computer name, without reading or probing Herdr.
- The public Go server still exposes its original shared transport/file compatibility paths: /api/herdr-remote, /api/alma-remote, /api/herdr/computers, sysinfo, legacy file/image helpers, directories, URL opener, recorded artifacts, normal health, /ws/threads, screen/Chrome, mobile Relay and ACP. No auth, protocol or pairing edits. An older Herdr-specific transcript may require its full-mode renderer; no data loss is implied.
- The desktop registry remains (required for Remote Chat), but its Lite agent store reads /api/health for display capability only and never opens /ws/herdr. Android's AgentsModel stops its agent polling loop; AppModel's existing peer pairing, Chat sockets and push registration stay unchanged.

## Evidence

Real Linux native General settings (same synthetic fixture and executable):

| Full | Lite |
| --- | --- |
| [![Full](lite-evidence/phase6-full.png)](lite-evidence/phase6-full.png) | [![Lite](lite-evidence/phase6-lite.png)](lite-evidence/phase6-lite.png) |

Locally verify the public Go handler, the offline compatibility response, herdrremote's existing token/path validation fixtures, the nil-receiver startup/settings skill guards, Express route profiles, and native General settings/display-health tests. Android adds a profile and old Herdr pane navigation JVM regression in CI; no local SDK or physical phone. No external agent account, real remembered-computer pairing, Relay server or live display was used.

## P2 residuals / P3

- The first pass already disabled automatic memory retrieval/sleep/extraction and companion prompt injection. Their old explicit settings and maintenance surfaces still need a separate decision/audit (including activity recorder; this is not ordinary thread history).
- Boards/Legion/Lead have independent Alma workflows as well as Herdr-dependent ones. They are not silently deleted based on their former location in the Agent dashboard. Their Herdr actions are unavailable through the disabled runtime. Audit these features separately against the chosen product scope.
- P3 must exercise ordinary Chat, ACP session reuse/streaming, attachment, approval/cancellation/history and synthetic Relay checks before P4 physically removes code/data formats/dependencies.
