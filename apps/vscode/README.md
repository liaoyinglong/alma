# Alma Lite for VS Code

Local, lightweight client of the Alma server already running. Uses the same project/worktree IDs, conversation IDs, REST and WebSocket protocol as native desktop and Android. No new agent, daemon, ACP adapter, chat database or server.

## Build and install

From the repository root:

    node apps/vscode/package.cjs
    code --install-extension apps/vscode/alma-lite.vsix

Requires Node 22+, npm and pnpm. The build uses the lockfile-pinned Solid 2.0.6 / @solidjs/web 2.0.6, Vite 8.4.2 and marked 16.4.2. It type-checks and bundles a single browser entry, includes runtime licenses and packages the extension with vsce. No Go, WASM, Electron renderer or native Alma build is needed. For extension development, run the package build once, then set apps/vscode as your Extension Development Host extension path.

1. Start Alma Lite normally (on Windows, scripts/dev-lite.ps1); default port 23001. Adjust alma.port only if your existing server uses another local port.
2. Open the matching exact Git checkout as a VS Code folder. Open Alma in the Activity Bar. The compact toolbar contains session history (including project/worktree selection), copy session ID, new chat, and a more menu. Add VS Code workspace registers the current VS Code folder explicitly.
3. Use the chat normally: select model/reasoning from the single composer popup, compose, paste/drop images or files. The input grows with normal text; only a deliberately long draft scrolls inside the field. At most two attachment thumbnails are shown; +N opens the full editable attachment list and every image can be previewed and removed. Continue to, quote selected message text, send/steer/stop/retry. Images upload to Alma as file parts; ordinary uploaded files insert the persisted server path, while files chosen from the local Explorer insert their path directly. Markdown including code blocks, lists, tables and local file links is rendered in DOM; reasoning/tool output can be expanded. The approval and question controls act only on pending requests in your selected conversation.
4. A local file link opens the native VS Code editor. Right-click code to Add Selection to Chat. For review, use the editor's native comment gutter or Alma: Add Review Comment; notes are normal native VS Code CommentThreads shown in its built-in Comments panel. There is **no custom Review Center view**. Edit/delete notes directly in native comment widgets. Add a native comment to the draft with its action, select all pending notes from the Command Palette, or click the small Reviews chip in the composer to choose notes in a native multiselect QuickPick. Selected notes stay as references; the existing editable text is untouched. On explicit Send, the exact code locations, snippets and comments are included once. A note becomes Sent only after Alma returns the acknowledged message; removing selected references never deletes comments.
5. Git HEAD diff opens native VS Code diff for the current file against HEAD. The chat's Diff button lists actual recorded tool changes returned by Alma. Recorded old/new edit excerpts (or previous/current writes) open as read-only virtual documents. Excerpt line numbers are excerpt-relative; a write with no recorded previous content opens read-only, not a fabricated before side.

## Security and boundaries

- The server is the source of truth; drafts are retained in memory per chat within one VS Code window. The extension loads a bounded message tail, follows versioned incremental deltas, requests a fresh server snapshot on sequence gaps and reconnects. Sends use optimistic IDs; ambiguous sends are not retried automatically. A restore-draft action allows deliberate recovery after checking the server conversation.
- Local UI extension host only; no automatic server launch, Relay pairing, port exposure, arbitrary CORS settings or proxy listener. The Webview CSP permits only packaged script/assets and safe local image blobs; no network connections. A bounded, allowlisted host HTTP/WS transport connects only to configured 127.0.0.1. Markdown is tokenized into DOM nodes without raw HTML or executable links. Local file commands use canonical paths constrained to the active Alma checkout and exact VS Code folder. SSH/WSL file mapping is deliberately disabled.
- The desktop and standalone Web modes are unchanged. Per-desktop Herdr view/archive state is not duplicated by the extension; it uses server workspace records.
- This first version focuses on the chat/review workflow; no terminal, sidebar workbench or desktop-specific widgets. Unsupported rich message types are shown as ordinary data, not silently executed. Full historical subagent tree/preview and Relay are not supported here.
- Initial experiment reused Alma's full 103 MB Go/MyGo WASM renderer (31.9 MiB VSIX). Actual VS Code runner hit recurring focus/resize freezes even after CSP and event fixes. The Solid 2 DOM renderer avoids that native runtime while keeping the same backend and native editor integrations. It separates the protocol controller from typed reactive ProjectPicker, ChatTimeline, Markdown, ToolPart, Handoffs and Composer components.

## Verification

Run `node --test apps/vscode/test/core.test.cjs`. The PR-only workflow runs the official VS Code binary with Xvfb, a synthetic Alma protocol server and disposable Git checkout. Its screenshots and tests distinguish actual VS Code rendering and native editor interactions from synthetic model/provider responses. No real provider/account is used.
