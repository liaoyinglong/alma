# Alma Lite for VS Code

Local UI client of the Alma server you already run. Not a new agent, daemon, ACP adapter or chat database. The sidebar loads one instance of the existing Go/MyGo chat UI compiled to WebAssembly, not multiple renderer copies per chat.

## Build and install

From the repository root with Alma's build dependencies installed:

    pnpm build:web
    node apps/vscode/package.cjs
    code --install-extension apps/vscode/alma-lite.vsix

For extension development, copy desktop-native/build/web into apps/vscode/web, then run VS Code's Extension Development Host with apps/vscode as the extension development path.

1. Start Alma Lite normally (on Windows, scripts/dev-lite.ps1); default port 23001. Adjust alma.port only if Alma is running on another local port.
2. Open the matching exact Git checkout as a VS Code folder. Open Alma in the Activity Bar and select an existing project and conversation. Folder+ registers an existing VS Code workspace explicitly; + starts a new Alma conversation in the selected project.
3. A code/file link opens native VS Code. Right-click code: Add Selection to Chat inserts path, line range and selected content into your draft. Images can be pasted/dropped in the existing Alma composer or selected from Explorer. Other selected files insert their path. Markdown, thinking, tools, attachments and approvals use the existing renderer and protocol.
4. Select one or more lines in a file or Alma Diff, right-click: Alma: Add Review Comment. Review Center groups by file and conversation. Selected review lines display native editor markings; the VS Code comment widget can add a comment as well. Edit/remove a comment or insert one/all into that conversation's existing unsent draft. This does not send or create a new thread.
5. File Changes uses native VS Code diff: Git HEAD against current file. In Alma’s recorded Changes panel, Open tool change in VS Code instead opens the actual recorded old/new edit excerpts (or previous/current writes) as read-only virtual documents. An edit excerpt has excerpt-relative line numbers, not whole-file positions. A write with no previous recorded content opens read-only without fabricating a before side. Review labels preserve these distinctions.

## Security and boundaries

- Desktop and Android see the same server messages. The existing renderer uses its optimistic ID, WS reconnect and message snapshot/rebase code; no duplicate Agent store.
- Local UI extension host only; no automatic server launch, Relay pairing, port exposure or CORS changes. Direct packaged WASM resources are resolved with VS Code's asWebviewUri; the Webview's CSP does not permit connections to Alma, arbitrary network URLs or a local listener. Only tightly scoped HTTP/WS messages are forwarded by the extension host to configured 127.0.0.1. A bounded chunk protocol preserves the existing Go client request and WebSocket message semantics. The extension uses no local proxy listener. The embedded mode suppresses standalone welcome/music and desktop updater overlays without changing Alma settings.
- Editor file commands use canonical paths constrained to the active Alma checkout and exact VS Code workspace root. SSH/WSL editor URI mapping is disabled rather than guessed.
- The regular standalone Web and native desktop modes are unchanged. Per-desktop Herdr visibility/archives are not persisted in the extension; it uses server Workspace records.
- WASM remains the full optimized MyGo build (about 103 MB uncompressed / 25.1 MB gzip in the embedded build) plus fonts. Loading is lazy on first open, one instance retained per VS Code window. The measured VSIX is about 31.9 MB. This is full-UI reuse, not a lightweight DOM renderer. Native offscreen tests are not a VS Code/Electron Webview run.

## Verification

Run the isolated contract suite: node --test apps/vscode/test/core.test.cjs. Native renderer regression: cd desktop-native && go test ./internal/app -run TestVSCodeEmbeddedDraft. For this fixture, ALMA_VSCODE_SHOTS may point to an empty screenshot directory. The PR-only VS Code client workflow uses the official VS Code Linux binary with Xvfb, a synthetic backend, and a disposable Git project. See that workflow's actual result for Webview tests and screenshots; no real provider/account is used.
