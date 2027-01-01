# Maintaining this fork

## Branch and package roles

- Leave the upstream mirror alone. `lite` is the review/integration branch. Every change lands through Leon’s review; merging the next stacked PR into its predecessor is **not** merging it into `lite`.
- Build scope is explicit. `ALMA_LITE` selects runtime behavior; `ALMA_BUILD_PROFILE=lite|full` selects bytes. The packaging default is Full for upstream compatibility. The physical Lite Go server uses the `alma_lite` build tag to drop unreachable features; see [compiled and residual code](lite-code-boundaries.md). Verify the installed payload’s `resources/ALMA_BUILD_PROFILE` rather than guessing from hidden controls.
- Lite builds in this phase are **local/manual updates**. A native Lite build will not check/download/prewarm from an inherited upstream feed. A packaged standalone Lite server runs its own binaries, not a potentially newer Full version left in the shared updater cache. The latter cache and all application data remain untouched. Use a separate Full archive to roll back. There is no fork release server, signing identity, auto-deploy or new mobile pairing service.

## On your machine

From the root use the pinned Node 22 / pnpm / Go versions, then install dependencies and build the JS bundles. Commands that output actual binaries:

```sh
pnpm install --frozen-lockfile
pnpm build:lite --no-install
# Or run the native packager directly (it stages required Lite workers): this flag is also supported on Windows (no env prefix needed).
cd desktop-native
go run ./cmd/almapack -profile lite -skip-feed -self-test
```

Output is under `desktop-native/build/package-lite/app/<os>-<arch>/` as the separately identified D-Alma client. The client attaches only to a compatible existing server. See [shared server and explicit startup](../README.md#install-beside-alma-use-one-shared-server). The headless Linux server is separate: `ALMA_BUILD_PROFILE=lite pnpm package:server`. Lite packaging deliberately omits Web/WASM, TUI and Whisper; the Full equivalents remain available. For a Full comparison, pass `-profile full` or `ALMA_BUILD_PROFILE=full` and set `ALMA_LITE=0` while running. Never package credentials or put your own data directory in a PR; use a temporary data dir first.

Android is distinct from native desktop packaging. D-Alma uses its own app ID and independent pairing; upstream FCM configuration and APK updates are not used. Set `ALMA_LITE=1` when building `:app:assembleDebug`. The JVM/AVD suite uses synthetic conversations, notifications and loopback Relay, not a phone paired with a real account. Do not infer APK-size savings from Linux archives.

## Pulling upstream

1. Fetch the actual upstream default branch. From an up-to-date `lite`, create a temporary review branch. Integrate upstream **there**, never directly into `lite`, never force-push or delete the old remote. If a predecessor was squash-merged, compare content against the new base and retain unrelated user changes.
2. Check decisions at the boundary, not by filename: Chat/ACP, independent MCP **client** and user configurations, phone Relay + screen, ordinary local file/artifact previews and historical data stay. Removing the browser tool is not permission to remove the shared preview engine or screen helper.
3. Run the Full and Lite core fixtures, the model-facing wire inventory matrix, Android UI/Relay/notification fixtures, and the two Linux package audit jobs. For a platform-specific change, run that native package and report actual screenshots if available. Inspect `*-manifest.json` and `comparison.json`; verify the archived byte counts, not just a small source diff or inactive UI.
4. Inbox is a kept ordinary-chat/approval surface. When merging new Inbox functionality, check old Full Bot/Herdr/Board/Legion records do not leak into Lite lists or invoke those services; keep old records untouched. Client-side filtering also applies when D-Alma attaches to the unmodified original server. The fork keeps the explicit question/approval path and avoids automatic extra model passes for classifying prose.
5. On a new upstream skill or dependency, classify its **callers** before adding or excluding it. If it serves both products, leave it shared. Review runtime and packaging changes together, while preserving an independent Full rollback build.
6. Do not trigger the existing release workflow or push release tags; that upstream-style configuration was not changed here. The package audit only builds review artifacts. Actual releases and any future fork-only feed require a new decision and independent signing/verification plan. Restore by running a separate known-good package, not by deleting saved user state.
