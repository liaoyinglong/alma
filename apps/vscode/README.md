# Alma Lite for VS Code

A JS/Solid 2 client of the running Alma server. Your desktop and VS Code use the same workspace records, conversation IDs, model/ACP configuration, SQLite history and HTTP/WebSocket protocol. No separate Agent, harness, daemon, local chat database or model API.

## Build and install

From the repository root:

```sh
pnpm link:vscode           # link development extension (installs UI deps if missing)
pnpm build:vscode          # rebuild the linked webview after source changes
# Reload VS Code with Developer: Reload Window
pnpm package:vscode        # or build a standalone VSIX
code --install-extension apps/vscode/alma-lite.vsix
```

The package build uses pinned Solid 2, marked, Vite and the small ws fallback for older supported extension hosts. No native renderer or WASM bundle. Starts no server itself: open the compatible Alma desktop/server, default port 23001, or set `alma.port` to its actual loopback port.

## Your workspace, not another project picker

Open the folder or Git worktree you are developing in VS Code, then click Alma in the Activity Bar. The extension matches only its canonical local path against Alma's workspace/worktree records. If that folder has no Alma record, **New chat** registers that folder and creates its chat, not some other project. History contains only sessions associated with that opened folder, never unassigned/global, sibling-worktree or remote project sessions. In multi-root VS Code windows, the active local editor's folder is used; if focus leaves the editor, the last valid folder is retained (or the first folder on initial open). The title shows the active workspace; no independent Alma project chooser.

## What works

| Area | Interaction and actual backend |
| --- | --- |
| History | Current-workspace search, switch, new, rename, copy ID and explicitly confirmed delete. Native Comments remain scoped to their original conversation. |
| Composer | Alma-style rounded input, native-style compact model picker: search, provider groups, favorites, advertised capability icons/context window and model ID; separate reasoning/ACP effort menu, server-reported context usage and Fast switch when supported. Attach image/file, paste/drag, @ search in the current workspace, / skills/external ACP commands/saved prompts and /compact. Native-style grouped completion with arrow/Tab selection, exact ACP priority, and blue removable skill references. Skill chips are composer-prefix references; the actual prompt still contains Alma's literal `<name>` and the selected skill IDs. Plain textarea keyboard/IME behavior is retained. |
| Tools and approvals | Auto or no tools, actual enabled MCP server selection, server-reported permission mode, tool approvals and user questions. No assumption that an unavailable model capability is supported. |
| Follow-up | Send / queue / steer (Ctrl/⌘+Enter) / stop / retry. Queued items can be restored, removed or sent now; queues in this VS Code window wait for an authoritative idle state. Unconfirmed sends are never automatically repeated. |
| Conversation | Streaming rich Markdown, code and tables, copy code/tool details, grouped collapsible thinking/tool output, image previews, attachment overflow, selected-text quote, local file links and recorded native VS Code diff. HTTP(S) links open explicitly via VS Code; no executable command URI or raw HTML rendering. |
| Review | VS Code native CommentController for regular files and historical diff documents. Add/edit/delete native comments and queue references to the active composer; exactly-once reference acknowledgement. The native line gutter is registered at startup for local project files even before opening the Alma view; saving a comment binds the current workspace conversation. VS Code controls hover visibility and its comments setting. No second Review Center or project-specific review panel. |

The layout/interaction reference is the owner's [VSCode Chat](https://github.com/liaoyinglong/vscode-chat) (`3bc6f287`, compact header, timeline/tool groups, composer and history); the provider-grouped model selector, settings and wire semantics follow Alma's actual native composer. The source implementation uses the existing Solid 2 view/controller split and Alma backend instead of copying the other Agent daemon or introducing a second schema.

## Intentional limits and safety

- Local VS Code UI host + local Alma server only; do not map remote SSH/WSL/containers to an unrelated local directory. Canonical file paths, history, REST thread reads/writes, WebSocket messages and handoff responses remain scoped to current workspace IDs. No arbitrary webview network, model credential transfer, proxy listener or auto-starting/configuring another server.
- The backend is authoritative. Drafts/queued sends are this window's in-memory state, not a second persisted queue/database. Closing the window does not stop the server. Automatic follow-ups run only for the active conversation with confirmed idle state; stop/error pauses them rather than silently sending the next message.
- The desktop's dedicated Project tree, side-chat/workbench, Relay pairing, terminal, voice, browser, unsupported widgets, deep subagent trees and provider-account management are not duplicated in the plugin. Full per-tool custom catalog editor, provider-specific quota popovers and desktop multi-pane arrangements are not exposed as fake buttons; use Alma for those. Lite built-in slash policy is generated from the shared profile; disabled/excluded bundled skills cannot be reintroduced by an old server.
- External ACP commands are supplied by the real agent/backend, not guessed. Local file insertion is always an actual path and review references remain native. Non-image clipboard files that have no OS path are uploaded to the backend and insert its persisted path.

## Verification

After building the VSIX or installing the UI dependencies, `node --test apps/vscode/test/core.test.cjs` covers protocol, project isolation, Markdown/link security and streaming dedupe. `pnpm build:vscode` runs Solid 2 typecheck and bundle generation. Routine scoped PR checks build the VSIX and run the Node contracts; they do not download VS Code or start Xvfb. On an explicit full run (`ci:full` on the PR before the next push, or manual dispatch when available; see [CI scope](https://github.com/liaoyinglong/alma/blob/lite/docs/ci-scope.md)), CI also runs:

1. Actual VS Code/Xvfb + an isolated synthetic Alma protocol fixture, real Editor/Comments/QuickPick interactions, grouped model changes, permission API, current-project history and New chat, streamed deltas, attachments, narrow/wide layouts and screenshots.
2. Actual VS Code/Xvfb + Alma's own temporary Go/SQLite fixture in a loopback-only CI network namespace: real persisted history/model catalog, workspace mapping and newly written thread. The backend deliberately has an unavailable Node and no provider/agent prompt; these are real Go/SQLite/HTTP/WS operations, not live model/account testing.

Composer popovers use viewport-clamped placement with scrolling for long menus, including in short split panes. Actual CI artifacts distinguish synthetic model responses from the shared-server smoke. No publish/release step.

### File and Jira links in replies
Click a project file in a reply to open it in the current VS Code window. Markdown links and inline code accept relative paths, local file URLs, percent-encoded spaces and locations such as `src/app.ts:12:4` and `src/app.ts#L12C4-L15C8`. Ranges select text in the editor. The extension still checks the active worktree and the resolved file; it does not open arbitrary files outside that worktree.

A linked Jira issue opens its supplied HTTP(S) URL. To link **bare** issue keys such as `DAC-3903`, set `alma.jiraBaseUrl` in your VS Code user settings to your Jira site (including any context path), then reload the window. Without that setting the key stays plain text. No Jira lookup, credentials or write action is involved.
