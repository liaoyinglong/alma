# D-Alma

D-Alma is an **unofficial fork** of [yetone/Alma](https://github.com/yetone/alma), maintained for a lightweight everyday Chat and ACP workflow. Original Alma, its MIT license and author attribution remain intact. [alma.now](https://alma.now/) is the upstream project's website, not a D-Alma download or support channel.

**Thank you to yetone, the Alma maintainers and every contributor** for making Alma, its native clients, Agent infrastructure, Relay, protocol and artwork available as open source. D-Alma builds on that work and preserves the original MIT license and attribution, with no claim of official affiliation.

## What we keep

- Native desktop (macOS, Windows, Linux), Android and the project-scoped [D-Alma VS Code extension](apps/vscode/README.md) for Chat, provider preferences and built-in Agent, streaming Markdown/tool results, history, attachments, approvals.
- External Agents through ACP and ordinary user-configured **MCP Client** connections; no new Agent harness.
- Existing HTTP/WebSocket API, database schema, Relay and phone file/screen access. Server-side capabilities depend on the actual running server. The new upstream Inbox is available for ordinary chat unread replies, questions and approvals only in Lite; it does not restore Bot/Herdr/Board/Legion entries or run automatic extra model calls to classify replies. The broad upstream Inbox skill is not bundled in Lite. Questions now wait up to 24 hours (previously 10 minutes by default, 30 minutes at most).
- A much smaller Lite model context and bundled skill/tool catalog: 13 installed bundled skills, 8 enabled by default, 5 optional. Existing user/project skills remain yours.

Lite excludes the bundled companion/memory stack, Personal Agent/Bot Rooms, People/Teams/Channels, Herdr orchestration, Voice, agent-driven in-app Browser/Computer Use (Chrome Relay is retained), many bundled skills and tools. This is a staged reduction; shared dependencies and upstream Full source remain where needed. See [roadmap](LITE_ROADMAP.md), [maintainer guide](docs/lite-maintainer.md) and [compiled boundaries](docs/lite-code-boundaries.md). Ordinary web search/fetch, file previews, remote screen transport and external MCP are separate from built-in browser automation.

## What D-Alma adds

- Optional [local Deja history search](docs/lite-deja-history.md): backfill native chat from Desktop settings, or opt into incremental indexing of future turns. Off by default; ACP history stays with its own agent.
- Workspace/worktree trees and Herdr workspace import without mirroring terminal tabs; native desktop side-by-side file comparisons and a physically smaller Lite Android APK.
- A project-scoped VS Code client using the existing backend: current-worktree history, model/ACP controls, attachments, streamed Markdown/tool calls, native editor links/diffs and native VS Code Comments sent as chat references. The extension does not duplicate the Agent harness or start another server.
- Independent D-Alma app identities, narrower routine CI and staged upstream merges. See the [roadmap](LITE_ROADMAP.md) for precise scope and status.

To install the VS Code client from source, run `pnpm package:vscode` from the repository root and install `apps/vscode/alma-lite.vsix` in VS Code. The display name is **D-Alma**, but the extension ID and `alma.*` settings stay unchanged for existing installations. See [the extension README](apps/vscode/README.md) for setup and usage.

## Install beside Alma; use one shared server

**D-Alma is a separate client, not a separate database.** Its OS identifiers, application names, shortcuts, local UI preferences and logs are separate. The existing backend still uses port `23001`, the Alma data directory, `alma://` references and the same schema, Relay device/pairing and credential meanings. D-Alma registers the OS scheme `d-alma://` only; stored/thread links stay `alma://`. On Android, scan or paste the original Alma pairing link inside D-Alma.

D-Alma's desktop window attaches to the compatible running local server; it never starts a second backend on a different port, stops/reaps another server, migrates the original app, upgrades its daemon, installs its CLI, or replaces its updater. It verifies the same server version and the device ID in the expected data directory. If no compatible server is running, open the correct one or explicitly start the matching D-Alma server, then Retry. It does not open SQLite directly; server-owned settings and chats are shared through the existing API. Closing D-Alma does not stop the server.

Choose **one backend owner**:

1. Launch matching original Alma if you want to compare the two interfaces against its Full backend. Start D-Alma afterward; features supported/hidden by the client can differ, but Full backend tools/prompts still follow Full behavior. Quitting original Alma may stop its own sidecar.
2. For everyday Lite, first stop the original backend using its own controls (including any installed background service); back up the existing database before changing server version or profile. Start the D-Alma packaged executable explicitly as a foreground server:
   - macOS: `/Applications/D-Alma.app/Contents/MacOS/D-Alma --serve-shared`
   - Windows PowerShell: `& "$env:LOCALAPPDATA\Programs\D-Alma\D-Alma.exe" --serve-shared`
   - Linux: `d-alma --serve-shared` (or the unpacked executable path)

   Open D-Alma separately. The server uses the existing Go strict-port mode and original Alma data path; if port 23001 is occupied it refuses to start. It does not install a persistent daemon. Ctrl+C in the server terminal stops it; closing either client is independent. **Do not start another server against the same data directory, even on a different port.** An unmodified original Alma executable manages its own backend; it may upgrade/reap an installed daemon and is not guaranteed to be a passive viewer of a Lite server. Do not launch it against production data until you have verified its version and daemon lifecycle. Close all attached clients before replacing the shared backend with a different version/data directory; the initial attach checks are not a cross-version migration mechanism. For comparing Full UI with Lite server, use the D-Alma Full runtime comparator or a separate isolated test data directory.
3. A test-only separate backend is possible by explicitly setting the same `ALMA_DATA_DIR` (a fresh temporary directory) and `ALMA_PORT` in both server and client processes. Never use a second port with the production directory. No database copy or migration is automatic.

The desktop client doesn't replace the original's exclusive updater, in-app browser automation host, global hotkeys and background service. Chrome Relay uses the shared server's existing extension pairing. Core Chat/ACP/MCP Client/attachments/Relay are server-owned and do not rely on those exclusive hosts. UI drafts/local preference files are per client; backend-stored settings are shared. When the backend is explicitly launched by D-Alma, it provides a dedicated fallback screen/capture/power lease: original native host takes precedence and the D client never overwrites a live owner. A stock backend does not expose these routes, so D-Alma behaves only as its viewer; this is not a promise of cross-version compatibility or simultaneous migration.

### Build from source

For the **D-Alma Lite fork only**, use mise from the repository root:

```sh
mise trust                        # once, after reviewing this checkout's mise.toml
mise install                      # repo-pinned tool versions
mise exec -- pnpm install --frozen-lockfile
mise run dev --desktop-only       # attach UI to an already-running matching server
mise run dev                      # start the Lite dev server + desktop together
mise run build --no-install       # make a local package, do not install it
```

Choose **one** dev command. The combined command has the same port ownership behavior as `pnpm dev:lite`: it can stop the process on the configured port; use `--desktop-only` if a server you want to keep is running. For an isolated dev server, set `ALMA_DATA_DIR` to a fresh directory and pass `--port 23011`. The effective syntax for wrapper help is `mise run dev -- --help` / `mise run build -- --help`.

`mise run build` without `--no-install` keeps the existing platform behavior: install on macOS/Windows outside CI. For a macOS disk image, run `mise run build --dmg --no-install`. Output: `desktop-native/build/package-lite/`. The upstream `pnpm dev` / `pnpm build`, and fork `pnpm dev:lite` / `pnpm build:lite`, still work without mise and keep their own behavior.

For the other fork clients, `mise run build:android` builds the release APK (or add `--debug`); `mise run package:vscode` writes `apps/vscode/alma-lite.vsix`. These call the existing packagers and do not install the APK or extension. Android still requires the Android SDK and uses Gradle's own cache.

**What's reused:** `mise run lite:server` builds only the JS server bundle and required Lite workers (not Whisper, Web/WASM, or TUI), with [local content-based freshness](https://mise.jdx.dev/tasks/caching.html) (tested with mise 2026.12.23). No remote cache or extra CI. Changed app code, shared types, Lite profile JSON, tool/lockfile or the postinstall-patched AI SDK invalidate this step; deleting an output also rebuilds it. Dependencies are expected to match the lockfile. If you have edited other installed packages by hand, use `mise run --force lite:server`. Go retains its normal Go build cache. Final staging, native/runtime dependencies, signing, installation and dev processes are **not** cached as a whole.

Requirements: Go (version in `desktop-native/go.mod`), Node.js 22+, pnpm 10. Use the version stamped in `package.json`; native desktop and server must match. This is a local build, not a release.

```sh
pnpm install
pnpm build:server
# Terminal 1: isolated development server (set the same values in terminal 2).
export ALMA_DATA_DIR="/absolute/path/to/fresh-test-data"
export ALMA_PORT=23011 ALMA_LITE=1
export ALMA_VERSION="$(node -p "require('./package.json').version")"
export D_ALMA_SERVER_VERSION="$ALMA_VERSION"
export ALMA_NODE_SERVER="$PWD/bin/server.mjs" ALMA_NODE_BIN="$(command -v node)"
export ALMA_TOOL_APPROVAL=ask ALMA_KEYCHAIN_SERVICE=com.yetone.alma D_ALMA_SERVER=1
(cd server-go && go build -ldflags="-X main.buildVersion=$ALMA_VERSION" -o ../bin/d-alma-server ./cmd/alma-server)
./bin/d-alma-server serve --daemon --port "$ALMA_PORT" --data-dir "$ALMA_DATA_DIR"
```

```sh
# Terminal 2, repo root; use the same data directory / port / version.
export ALMA_DATA_DIR="/absolute/path/to/fresh-test-data"
export ALMA_PORT=23011 ALMA_LITE=1
export D_ALMA_SERVER_VERSION="$(node -p "require('./package.json').version")"
cd desktop-native && go run .
```

Cross-platform (macOS / Linux / Windows): run `pnpm dev:lite` to build and start both server and desktop together (`Ctrl+C` or closing the desktop stops the server). To run them separately in two terminals, use `pnpm dev:lite:server` and `pnpm dev:lite:desktop`; set a fresh common `ALMA_DATA_DIR` and pass `-- --port 23011` for an isolated test. When starting the server, the script stops any existing listener on that port first. Pass `-- --full` to compare the Full runtime without changing D-Alma's client identity.

For local installable packages, from `desktop-native`:

```sh
go run ./cmd/almapack -profile lite -skip-feed -self-test
```

Lite packaging uses D-Alma name/ID and disables Electron takeover and official update feeds. The Windows app exposes `--self-test --aumid` (expected process AppUserModelID `com.liaoyinglong.dalma`; set `ALMA_SELFTEST_REPORT` to a fresh path for a GUI executable). On macOS inspect the D-Alma.app Info.plist for the same identifier and the distinct URL scheme. Linux package name, executable and registered desktop entry use d-alma. Full packaging is an upstream comparator, **not safe to install alongside original Alma**, so use isolated fixtures rather than install it.

Android:

```sh
cd android-native && ./gradlew :app:assembleDebug
```

The D-Alma application ID is `com.liaoyinglong.dalma`, separate from `me.yetone.alma`. Android's application sandbox, pairing records, APK updates and signing are independent. The existing Relay and live WebSocket notifications work with the same paired backend. D-Alma deliberately does **not** use the upstream Firebase registration/signing or automatic APK updater; cloud background FCM requires a real dedicated project and matching Relay configuration, not a fabricated token. Local builds don't publish.

## Upstream synchronization

Keep upstream as a separate remote and use a dedicated sync branch based on `lite`. Never rebase/squash the upstream merge; review and test the exact merge commit so the next sync only imports new ancestors.

```sh
git remote add upstream https://github.com/yetone/alma.git # once
git fetch upstream main
git switch lite
git pull --ff-only origin lite
git switch -c sync/upstream-YYYYMMDD
git merge --no-ff upstream/main
# Reconcile Lite fences and package identity; run tests. Open PR into lite.
```

Review incoming API/Relay/Chat/ACP and Android changes, preserve Lite gates and the app identity, compare Full and Lite fixtures, and **Create a merge commit** when merging. Do not publish upstream-branded artifacts or merge upstream release/deployment changes blindly. Keep the fork explicitly attributed even if the repository is renamed later.

## Repository layout / tests

| Path | Purpose |
| --- | --- |
| `desktop-native/` | Native Go + Mygo desktop client |
| `apps/vscode/` | D-Alma VS Code webview, native editor integration and local VSIX |
| `server-go/`, `electron/` | Existing Go and Node backend, shared SQLite/API |
| `android-native/` | Native Kotlin/Compose phone client |
| `relay-server/`, `shared/` | Relay transport and shared contracts |
| `ios-native/`, `website/` | Retained upstream source; not D-Alma deployment targets |

```sh
bash scripts/lite-core-regressions.sh
(cd desktop-native && go test ./...)
(cd server-go && go test ./...)
pnpm exec vitest run
(cd android-native && ./gradlew :app:testDebugUnitTest)
```

## License and attribution

[MIT](LICENSE), derived from [yetone/alma](https://github.com/yetone/alma). The original authors, copyright notices, assets and third-party licenses are preserved. See [desktop third-party notices](desktop-native/THIRD_PARTY_NOTICES.md). D-Alma is not endorsed by or affiliated with upstream Alma.

### Repository package-manager policy

Use the pinned **pnpm 10.14.0** for first-party development, builds and CI. Use `pnpm install --frozen-lockfile`, `pnpm run` or `pnpm exec`; do not introduce npm/npx, Yarn or Bun package-install commands for this repository. Run `pnpm lint:package-manager` (real ast-grep rules plus structured checks for package scripts/workflows); `pnpm exec ast-grep test --config sgconfig.yml --skip-snapshot-tests` verifies positive and negative cases.

VS Code UI, Relay, and website docs keep independent pnpm lockfiles to avoid installing the heavy server/native tree in their isolated jobs; the deployment-only and compatibility fixtures remain independent packages. Native and standalone packaging both derive a production importer from the root frozen lock, stage hoisted copied modules, and check that no link escapes the package. The target's Node ABI and platform remain the same. Existing runtime tools may still run a user/project's selected package manager or launch an externally managed ACP/MCP agent; this rule is for our own repository tooling, not arbitrary user commands or npm registry metadata.

For the standalone Chrome extension ZIP, run `pnpm build:chrome-extension` (optional output directory). It uses the root pinned pnpm, Node's built-ins and system `zip`; neither extension folder has its own dependencies or needs a separate install. The package audit invokes the same entry point for Chrome-specific changes without publishing anything.
