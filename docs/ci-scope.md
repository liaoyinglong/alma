# D-Alma CI scope

The normal PR path tests the affected product rather than every desktop and
mobile platform on every commit. The existing suites are retained, including
both Full and Lite tests, native SQLite, local ACP/Relay, native screenshots,
and offline Android integration checks. VS Code build/contract and host
checks are now manual only, not triggered on PR or push.

| Change | Main required coverage on PR |
| --- | --- |
| Docs/evidence images/website only | Routing checks only; existing website deployment unchanged |
| VS Code extension | Routing checks only; local `pnpm package:vscode` or manual VS Code workflow for build/contract validation |
| Native desktop UI/theme/tests | Desktop-native fences (macOS) |
| Herdr inventory, Windows identity/attach, Windows quota/ACP paths | Windows fixtures, plus the affected native/backend suite(s) |
| Android app, Gradle, or Android UI tests | Android JVM + offline Lite APK/emulator integration |
| Private Go compute/prompt/tool internals | Go server + Lite core data/agent/streaming tests |
| Go client-facing contracts, shared messages/types, Node runtime/bridge | Affected Go/Core, Desktop and Android JVM consumers; no unrelated Android emulator |
| Android/mobile Relay transport, shared Relay framing, mobile push, remote screen | Relevant backend/client suites **plus** real Android APK/emulator |
| Full IAB browser implementation | Go/Core and actual Full IAB Chrome integration; independent Chrome Relay extension remains its own packed MV3 fixture |
| Native package/Lite resource/profile inputs | Relevant suites plus Full/Lite Linux package audit |
| Root lockfile, unknown paths, routing/CI or ambiguous changes | All routine suites (standalone VS Code workflow is manual only) |

Routes are unioned for mixed PRs. The Android emulator is retained for Android
app, mobile Relay/remote-screen integration, and full checks; ordinary
server/Node edits still exercise Go/Core and affected Android JVM contracts.
The real Chrome step for Full IAB is retained for its own implementation or
full checks. Chrome Relay's real MV3 integration is separate and still runs
when its extension/relay/skill/build paths change. An unrelated new root or
build/CI change remains fail-open, rather than silently skipping tests. The planner reads the complete NUL-delimited
`git diff --no-renames` from the PR base to the **actual merge checkout**.
Deleted files and both sides of renames matter, and there is no 300-file API
limit. A missing base, invalid diff or failed planner defaults to executing
all routine suites. Workflow triggers don't filter on paths: existing named jobs are
present even when skipped by their scope gate. GitHub treats a job skipped
by its own condition as a successful check; this does not change any branch
protection rule. No workflow that deploys, releases, signs or publishes was changed.

## Re-run everything

Create a repository label named exactly `ci:full` if it does not exist yet.
Apply it to a PR before pushing the next
commit to run every suite (including real Android emulator, Full IAB Chrome,
Full/Lite actual packaging and packed MV3, but not the manual-only VS Code
workflow). The recurring pinned upstream sync PR branch
`q/sync-upstream-<revision>` targeting `lite` automatically requests this same
full validation even if upstream only touched a small set of files. For an already-open PR, push an empty
commit (`git commit --allow-empty -m "ci: full verification" && git push`)
to request a new full run. Leaving the label on retains full coverage for
subsequent commits. Label changes alone do not create duplicate runs or
replace a previous test result. This is also the manual full-coverage path
while the fork's default `main` branch tracks upstream.

When the Actions tab offers **Run workflow**, select the desired branch for
**Tests**, **Alma VS Code client**, or **Lite package audit**. The VS Code workflow runs only VSIX build/contracts by default; choose `run_host` for actual host integration. Manual runs and
existing `main` pushes do not apply PR filtering. GitHub requires a runnable
workflow_dispatch definition on the default branch, so lite-only dispatch
may not be offered until the default branch has that trigger.
The dedicated three-release-APK size comparison remains manual and
independent; it is not triggered by `ci:full`. If its definition is absent
from default `main`, GitHub does not expose that dispatch button either.
The normal Android Lite debug APK ZIP/Dex fence still runs on Android scope.

Routing tests: `python3 .github/ci/test_ci_plan.py`. The planner uses only
Python's standard library and Git; no new dependency or paid action.

Other existing workflows stay on their original triggers: release and
post-release postmortem on tags or manual dispatch, pre-release postmortem
on manual dispatch, and website/share-server deploy on their existing
main-branch path filters or manual dispatch.
They are not normal PR regression jobs and this change neither invokes nor
modifies them.


## Measured baseline

From [VS Code PR run](https://github.com/liaoyinglong/alma/actions/runs/52917287723)
and its [concurrent Tests run](https://github.com/liaoyinglong/alma/actions/runs/52917287713),
observed job log spans:

- Go server: 3m38s; Lite core: 1m15s; Windows: 48s.
- Android JVM: 3m55s; Android UI: 10m02s (failed runner, not a passing duration).
- VS Code: 3m24s. Three macOS jobs were cancelled and have no comparable logs.
- [Package audit run](https://github.com/liaoyinglong/alma/actions/runs/52884383674):
  6m39s desktop and 4m59s server (passing).

These are job log spans, not billable minutes or predicted parallel wall time.
These earlier times predate manual-only VS Code and are historical, not
current total workflow cost. For the recent [upstream sync Android job](https://github.com/liaoyinglong/alma/actions/runs/53089930320/job/164398920391),
the log spanned about 12 minutes; APK/JVM passed, but the offline emulator
precondition failed. The unrelated Full IAB browser step in the [same
sync's Go server job](https://github.com/liaoyinglong/alma/actions/runs/53089930320/job/164398920365)
took ~10 seconds and passed.

### Route comparison against the previous planner

Counts below exclude the two small routing jobs, count the desktop/server
package matrix as two jobs, and do not count a step as a separate job.
These are deterministic planner results, not predicted wall-clock speedups.

| Representative change | Heavy jobs before | After | Actual Full IAB Chrome step |
| --- | ---: | ---: | --- |
| VS Code only | 0 | 0 | No (manual-only workflow) |
| Desktop app UI only | 1 | 1 | No |
| Android app only | 2 | 2 | No (Android real emulator remains) |
| Mobile Relay service | 4 | 4 | No (Android real emulator remains) |
| Go chat HTTP route | 5 | 4 | No |
| Go server route | 6 | 5 | No longer incidental |
| Shared chat types / ordinary Node Agent | 8 | 7 | No longer incidental |
| Chrome Relay WS | 7 | 6 | No; actual packed MV3 stays |
| Full IAB host | 5 | 4 | Yes |
| Root lockfile, routing changes, full/upstream sync | 10 | 10 | Yes |

The reduction comes from skipping the expensive Android emulator for
unrelated wire/backend changes and the unrelated Full IAB Chrome step.
All original suites remain available; there is no new dependency, runner
job or release action.
