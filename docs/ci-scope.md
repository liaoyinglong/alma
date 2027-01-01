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
| Go client-facing contracts, shared messages/types, Node runtime/bridge | Affected backend and clients; conservative wider coverage |
| Native package/Lite resource/profile inputs | Relevant suites plus Full/Lite Linux package audit |
| Root lockfile, unknown paths, routing/CI or ambiguous changes | All routine suites (standalone VS Code workflow is manual only) |

Routes are unioned for mixed PRs. The planner reads the complete NUL-delimited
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
commit to run every routine suite (not the manual-only VS Code workflow). For an already-open PR, push an empty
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
Before routing, a VS Code-only PR scheduled eight unconditional Tests jobs
and one VS Code job. After routing it schedules one heavy VS Code job and
three small scope jobs (no SDK installs) in that baseline. There is now no routine VS Code job; VSIX build and Node contracts remain available manually. A docs-only PR still schedules zero
heavy jobs; desktop UI one; Android app changes two. A protocol or ambiguous
build change deliberately retains wider coverage rather than trading safety
for lower cost.
