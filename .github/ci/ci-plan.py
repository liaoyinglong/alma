"""Conservative PR routing. Unknown inputs enable all routine suites, not opt-in host tests.

Use the actual checked-out PR merge result, not GitHub's path filter (which can
truncate after 300 files). Disable rename detection: both old and new paths count.
"""
from __future__ import annotations

import json
import os
import re
import subprocess
import sys

JOBS = frozenset({
    "unit", "native", "windows", "server", "lite", "desktop",
    "android_jvm", "android_ui", "package", "browser",
})
NODE = {"unit", "native"}
CORE = {"server", "lite"}
# Wire-facing edits still exercise actual desktop + Android JVM consumers.
# The slow emulator is additionally needed for changes to the Android app or
# its transport/screen integration, not every unrelated server/Node edit.
CLIENTS = {"desktop", "android_jvm"}
ANDROID = {"android_jvm", "android_ui"}

# API-facing packages participate in the client/server contracts. Internal
# implementation changes still get the data/agent/streaming fences below.
# Be conservative for new packages: outside the small private list, exercise
# clients too rather than rely on import analysis of generated wire contracts.
PRIVATE_GO = frozenset({
    "bun", "gctune", "jieba", "jsonx", "tokenizer", "sqlitevec",
    "winpath", "winshell", "macproc", "macnotify", "linuxnotify",
    "perfbaseline", "pip", "nodepath", "tzcanon", "sysinfo",
    # Prompt construction and internal model/tool execution are covered by
    # the dedicated Go and Lite regressions; client wire fixtures won't
    # exercise these implementations.
    "turnprompt", "turnprep", "subagentprompt", "prompts", "persona",
    "compaction", "embeddings", "embedrun", "localembed", "memplatform",
    "mcpclient", "rtkstats", "toolanalysis", "toolgen",
    "toolmodel", "toolcookies",
})
WINDOWS_GO = frozenset({
    "quotas", "acproutes", "acphost", "acpsession", "winpath",
    "winshell", "nodepath", "workspaces", "worktreedir", "worktrunk",
    "server", "router", "startup", "nodebridge", "nodechild",
})

# Dedicated Full IAB (not the retained independent Chrome Relay extension)
# real Chrome step. Generic route changes already receive Go/Core tests and
# cross-compilation; a full sync/manual run still executes real IAB.
FULL_IAB_GO = frozenset({"iabchrome", "iabfetch", "iabhost", "iabstate",
                         "chromelive", "browserenv"})
ANDROID_TRANSPORT_GO = frozenset({"mobilerelay", "mobilepush", "relaye2e",
                                  "remotehosts", "screenlive", "capturehost", "wshub"})


def full_iab_path(p: str, pkg: str) -> bool:
    if pkg in FULL_IAB_GO or pkg.startswith("iab"):
        return True
    return pkg == "server" and bool(re.fullmatch(
        r"(?:server_browser|g[0-9]+[a-z0-9]*_(?:iab[a-z0-9]*|chromelive|chromestate|chromeread))(?:_test)?\.go",
        p.rsplit("/", 1)[-1]))


def android_transport_path(p: str, pkg: str) -> bool:
    if pkg in ANDROID_TRANSPORT_GO:
        return True
    return pkg == "server" and bool(re.fullmatch(
        r"(?:relay|g[0-9]+[a-z0-9]*_(?:relay[a-z0-9]*|screenlive|linuxscreen))(?:_test)?\.go",
        p.rsplit("/", 1)[-1]))


def node_android_transport(p: str) -> bool:
    return p.startswith(("electron/mobile-", "electron/relay-", "electron/remote/",
                         "shared/lib/relayE2E/"))


DOC_EXTS = (".md", ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".pdf")
ROOT_DOCS = {
    "README.md", "AGENTS.md", "CLAUDE.md", "SECURITY.md", "LICENSE",
    "CONTRIBUTING.md", "LITE_ROADMAP.md",
}


def path_jobs(p: str) -> set[str]:
    if p in ROOT_DOCS or (p.startswith(("docs/", "postmortem/")) and p.endswith(DOC_EXTS)):
        return set()
    # Workflow/CI scripts are intentionally full coverage, even if a path
    # might have been routed more narrowly under the previous version.
    if p.startswith("website/"):
        # Independent website deployment is not touched by this policy.
        return set()
    if p == ".github/workflows/vscode-client.yml":
        # The standalone VS Code job is explicitly manual-only; even its
        # workflow edits do not imply a product/packaging change.
        return set()
    if p.startswith(".github/"):
        return set(JOBS)
    # Known platform-local scripts, not shared runtime/build scripts.
    if p in {"scripts/android-lite-apk-fence.py", "scripts/android-lite-screenshots.sh", "scripts/build-android.mjs"}:
        return set(ANDROID)
    if p.startswith("apps/vscode/"):
        return set()
    if p.startswith("android-native/"):
        # Both Android jobs run targeted JVM tests under different
        # profiles; the UI job also installs the identical APK pair offline.
        return set(ANDROID)
    if p.startswith("desktop-native/"):
        out = {"desktop"}
        if p.startswith(("desktop-native/internal/projectinventory/",
                         "desktop-native/internal/sidecar/",
                         "desktop-native/internal/clientidentity/",
                         "desktop-native/internal/herdr/",
                         "desktop-native/cmd/almapack/")) or p in (
                             "desktop-native/go.mod", "desktop-native/go.sum",
                         ):
            out.add("windows")
        if p.startswith(("desktop-native/internal/sidecar/", "desktop-native/internal/api/")):
            out.update(CORE)
        if p.startswith(("desktop-native/cmd/almapack/", "desktop-native/packaging/",
                         "desktop-native/resources/", "desktop-native/scripts/",
                         "desktop-native/server-patches/",
                         "desktop-native/internal/clientidentity/",
                         "desktop-native/internal/nupdate/")) or p in (
                             "desktop-native/go.mod", "desktop-native/go.sum",
                             "desktop-native/internal/app/lite_skill_catalog_gen.go",
                         ):
            out.add("package")
        return out
    if p.startswith("server-go/"):
        out = set(CORE)
        # Test-only Go changes cannot introduce a client runtime regression.
        # Contract fixture edits can change intended wire shape; keep clients.
        m = re.match(r"server-go/internal/([^/]+)/", p)
        pkg = m[1] if m else ""
        if full_iab_path(p, pkg):
            out.add("browser")
        if p.endswith("_test.go") and not p.startswith("server-go/contract/"):
            if pkg in WINDOWS_GO:
                out.add("windows")
            return out
        if android_transport_path(p, pkg):
            out.update(ANDROID)
        if pkg not in PRIVATE_GO:
            out.update(CLIENTS)
        if pkg in WINDOWS_GO or not pkg:
            out.add("windows")
        # Module metadata and unknown Go roots can affect all integrations.
        if not pkg:
            out.update(ANDROID | {"browser"})
        if pkg in {"liteprofile", "skills", "skillspath", "nodepath", "startup", "selfupdate"} or p.startswith("server-go/cmd/") or p in ("server-go/go.mod", "server-go/go.sum"):
            out.add("package")
        return out
    if p.startswith("bin/tui/"):
        return NODE | {"package"}
    if p.startswith("electron/") and p.endswith(".etest.ts"):
        return {"native"}
    if p.startswith("electron/") and p.endswith(".test.ts"):
        return {"unit"}
    if p.startswith(("shared/", "electron/")):
        # UI and runtime share Node's types, server bridge and generated
        # protocol; the safe broad default is both native clients and Go.
        out = NODE | CORE | CLIENTS | {"windows"}
        if node_android_transport(p):
            out.update(ANDROID)
        if p.startswith(("electron/skills/", "electron/headless/")):
            out.add("package")
        return out
    if p.startswith("relay-server/"):
        return CORE | ANDROID
    # Build configs, dependencies, scripts, UI assets, unrecognized/new roots:
    # opt into all. Narrow new paths only after reviewing affected contracts.
    return set(JOBS)


def chrome_extension_requested(paths: list[str]) -> bool:
    # A real browser download is exceptional, not part of routine packaging.
    prefixes = ("electron/chrome-extension/", "electron/chrome-extension-store/",
                "electron/skills/bundled/chrome-relay/", "server-go/internal/chromerelay/",
                "server-go/internal/browserrelay/", "server-go/internal/server/chromerelay",
                "server-go/internal/nodebridge/chromerelay", "server-go/internal/turns/native_chromerelay",
                "server-go/contract/testdata/chrome-relay-", "desktop-native/internal/app/settings_chromerelay",
                "desktop-native/internal/api/settings_chromerelay", "desktop-native/internal/app/browser_guide",
                "electron/chrome-relay-lite-tools", "electron/tools/chromeRelay")
    dedicated = {"scripts/lite-chrome-relay-e2e.mjs", "scripts/e2e-browser-extension.mjs",
                 "scripts/build-chrome-store.mjs", "server-go/internal/server/lite_chrome_relay_test.go"}
    return any(p.startswith(prefixes) or p in dedicated for p in paths)


def plan(paths: list[str]) -> set[str]:
    if not paths or any(not path or path.startswith("/") or ".." in path.split("/") for path in paths):
        return set(JOBS)
    jobs = set().union(*(path_jobs(path) for path in paths))
    if chrome_extension_requested(paths):
        jobs.add("package")
    # Browser integration is a step of the Go job, never a stand-alone job.
    if "browser" in jobs:
        jobs.add("server")
    return jobs


def checkout_diff(base: str) -> list[str]:
    if not re.fullmatch(r"[0-9a-fA-F]{40}", base or ""):
        raise ValueError("missing/invalid PR base SHA")
    head = subprocess.check_output(["git", "rev-parse", "--verify", "HEAD"], text=True).strip()
    subprocess.run(["git", "merge-base", "--is-ancestor", base, head], check=True)
    raw = subprocess.check_output(["git", "diff", "--name-only", "--no-renames", "-z", base, head, "--"])
    if not raw or not raw.endswith(b"\0"):
        raise ValueError("empty or malformed git diff")
    return [p.decode("utf-8", errors="strict") for p in raw[:-1].split(b"\0")]


def full_reason(event_path: str) -> str | None:
    # GitHub expression contains() is case-insensitive. Read the actual event
    # inventory instead so only the exact opt-in label requests full coverage.
    with open(event_path, encoding="utf-8") as f:
        pr = json.load(f)["pull_request"]
    labels = pr["labels"]
    if not isinstance(labels, list) or not all(isinstance(label, dict) and isinstance(label.get("name"), str) for label in labels):
        raise ValueError("missing or malformed label inventory")
    if any(label["name"] == "ci:full" for label in labels):
        return "explicit ci:full request"
    # The recurring upstream sync uses q/sync-upstream-<pinned revision>.
    # Full validation is intentional even if a particular upstream batch is
    # very small. Other branch names never silently opt out of normal routing.
    head, base = pr.get("head", {}), pr.get("base", {})
    if isinstance(head, dict) and isinstance(base, dict):
        ref = head.get("ref")
        if base.get("ref") == "lite" and isinstance(ref, str) and ref.startswith("q/sync-upstream-"):
            return "pinned upstream sync candidate"
    return None


def main() -> None:
    paths: list[str] = []
    jobs = set(JOBS)
    reason = "full run (push or manual)"
    event = os.environ.get("GITHUB_EVENT_NAME")
    chrome_extension = event == "workflow_dispatch"
    if event == "pull_request":
        try:
            if requested := full_reason(os.environ["GITHUB_EVENT_PATH"]):
                chrome_extension = True
                reason = requested
            else:
                paths = checkout_diff(os.environ.get("PR_BASE_SHA", ""))
                jobs = plan(paths)
                chrome_extension = chrome_extension_requested(paths)
                reason = f"{len(paths)} changed paths"
        except (ValueError, OSError, KeyError, TypeError, subprocess.SubprocessError) as e:
            reason = f"event or diff unavailable; run all ({e.__class__.__name__})"
    # Keep the gate values explicit. Missing outputs or failed planner are
    # additionally treated as "run" by workflows (never silently skip).
    with open(os.environ["GITHUB_OUTPUT"], "a", encoding="utf-8") as out:
        out.write(f"chrome_extension={str(chrome_extension).lower()}\n")
        for job in sorted(JOBS):
            out.write(f"{job}={str(job in jobs).lower()}\n")
    explanation = f"CI scope: {reason}\nRun: {', '.join(sorted(jobs)) or 'routing only'}\n"
    explanation += "VS Code: independent manual workflow only\n"
    explanation += f"Chrome extension integration: {'enabled' if chrome_extension else 'not requested'}\n"
    print(explanation)
    if summary := os.environ.get("GITHUB_STEP_SUMMARY"):
        with open(summary, "a", encoding="utf-8") as out:
            out.write("### " + explanation.replace("\n", "\n\n"))


if __name__ == "__main__":
    main()
