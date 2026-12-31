# D-Alma for VS Code

**Your existing D-Alma chats, inside the project you already have open.** Share conversations, models, ACP agents and history with the desktop client, while reviewing code directly in the editor.

D-Alma is an independent, personal MIT-licensed fork of [Alma by yetone](https://github.com/yetone/alma). Many thanks to yetone, the Alma maintainers and all contributors for open-sourcing the original app, Agent infrastructure, protocol and artwork. This is not an official Alma extension; the extension portrait and monochrome activity icon are based on the original Alma artwork. Original copyright and license notices are preserved. [About this fork](https://github.com/liaoyinglong/alma/tree/lite#d-alma).

## Get started

1. Start **one** compatible D-Alma or original Alma backend. The extension connects over loopback (default port `23001`); it never launches another daemon or opens the SQLite database. Use the desktop client to configure providers, models, ACP and MCP.
2. Build and install the VSIX from the D-Alma repository root (Node.js 22+, pnpm 10):
   ```sh
   pnpm package:vscode
   code --install-extension apps/vscode/alma-lite.vsix
   ```
3. Open your local project or Git worktree in VS Code. Click **D-Alma** in the Activity Bar, then open a conversation from History or create a **New chat**.

If you are developing the extension itself:

```sh
pnpm link:vscode           # link development extension
pnpm build:vscode          # typecheck and rebuild after edits
# Developer: Reload Window in VS Code
```

Install the VSIX using **Extensions → … → Install from VSIX…** if the `code` command is unavailable. The package includes its own README, icon and built webview; it does not include the desktop app or backend. No Marketplace publication is required. Existing installs keep the same extension ID `alma-local.alma-lite`, existing `alma.*` settings and command identifiers. If the older display name or assets remain visible, rebuild/reinstall the VSIX or rebuild the linked checkout, then reload the window.

## Chat and code review

| In VS Code | What it does |
| --- | --- |
| **Project history** | New, search, switch, rename, copy session ID and confirmed delete for the opened project/worktree only. New chat registers the folder if necessary; no separate project picker. |
| **Agent and model** | Search models, provider groups and favorites; reasoning/ACP effort, capability indicators, Fast switch and context usage when the backend advertises them. Use built-in Chat or ACP agents configured in D-Alma. |
| **Composer** | Paste or drag images/files, numbered inline image references (`[#image1]`), add file/selection from the editor, workspace `@` references and grouped `/` skills/ACP commands/prompts. Arrow keys/Tab select suggestions; send, queue, steer (Ctrl/⌘+Enter), stop and retry. |
| **Responses** | Streaming Markdown, tables, code blocks, collapsible thinking/tool results, copying, image previews and selected-text quotes. Tool permissions, approval/questions and configured MCP selection use server state. |
| **Code changes** | Click local file/line references in replies or inspect actual Git/recorded tool changes with VS Code's native editor/diff. External HTTP(S) links open explicitly. |
| **Native reviews** | Use **D-Alma: Add Review Comment** or the editor's Comments gutter, including historical diff documents. Save, edit or delete comments using VS Code's own Comments UI. New comments are selected for the current draft; use the review picker to include/exclude them. They are not sent until you submit the draft. |

### File links and Jira

File links stay inside the active local worktree. A reply such as `src/app.ts:12:4` opens the editor at that location; `src/app.ts#L12C4-L15C8` selects the range. Quoted paths and encoded spaces are supported. To turn bare issue keys such as `DAC-3903` into links, set your Jira site URL (including any context path) and reload the window:

```json
{
  "alma.port": 23001,
  "alma.jiraBaseUrl": "https://your-team.example.com/jira"
}
```

Without a configured Jira URL, bare keys are plain text. Supplied HTTP(S) links can still be opened; the extension does not look up Jira tickets or request credentials.

[Real editor verification screenshots](https://github.com/liaoyinglong/alma/tree/lite/docs/vscode-client) show the earlier extension branding and synthetic chat fixtures, not real account/model responses.

## What this fork changes / limits

- **Shared backend, no duplicate harness.** This lightweight Solid 2 webview is a project-scoped third client of the original HTTP/WebSocket API and existing SQLite schema (desktop and Android use the same backend). Closing VS Code does not stop the running server; drafts and queued sends are local to this window, while saved conversations are server-owned.
- **Lite workflow.** D-Alma removes the bundled companion/memory, Personal Agent/Bot Rooms, team/channel, voice, built-in browser/computer-use and other non-core surfaces. The shared Lite skill policy excludes unused bundled skills while preserving user/project skills and ACP commands. These are fork profile changes, not changes to the upstream project. Original Full server capabilities may differ.
- **Local workspace only.** Remote SSH, WSL and container paths cannot be mapped to an unrelated local server. Multi-root windows follow the active local editor folder (last valid or initial first folder when no editor is focused); global, sibling-worktree and remote chats are not surfaced.
- **Desktop remains the configuration and Relay hub.** No separate provider credentials or database, Relay pairing, terminal, remote screen, full Project tree or all desktop tool surfaces in the extension. Availability depends on the running server/model; it does not invent unsupported model capabilities. Existing settings/IDs remain compatible.

## Development and verification

`pnpm build:vscode` typechecks and builds the Solid 2 UI. `pnpm package:vscode` builds the standalone VSIX. After building, run `node --test apps/vscode/test/core.test.cjs` for the core contracts. Normal scoped PRs run those lightweight checks, not an editor instance. Native Comments/QuickPick and actual VS Code + temporary Go/SQLite fixture checks remain explicit opt-in with [`ci:full` or workflow dispatch](https://github.com/liaoyinglong/alma/blob/lite/docs/ci-scope.md).

[Source and issue tracker](https://github.com/liaoyinglong/alma/tree/lite/apps/vscode) · [Fork roadmap](https://github.com/liaoyinglong/alma/blob/lite/LITE_ROADMAP.md) · [MIT license](https://github.com/liaoyinglong/alma/blob/lite/LICENSE) · [Upstream Alma](https://github.com/yetone/alma)
