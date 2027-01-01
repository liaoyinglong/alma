import contextlib
import importlib.util
import json
import os
import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("ci_plan", Path(__file__).with_name("ci-plan.py"))
ci = importlib.util.module_from_spec(spec)
spec.loader.exec_module(ci)


class PlanTests(unittest.TestCase):
    def test_path_matrix(self):
        cases = {
            "docs/context-budget.md": set(),
            "postmortem/2026-01-01.md": set(),
            "README.md": set(),
            "website/index.html": set(),
            "apps/vscode/ui/src/tool-activity.tsx": set(),
            "apps/vscode/ui/pnpm-lock.yaml": set(),
            ".github/workflows/vscode-client.yml": set(),
            "android-native/app/src/main/Foo.kt": ci.ANDROID,
            "android-native/app/build.gradle.kts": ci.ANDROID,
            "scripts/android-lite-apk-fence.py": ci.ANDROID,
            "scripts/android-lite-screenshots.sh": ci.ANDROID,
            "desktop-native/internal/app/messages.go": {"desktop"},
            "desktop-native/internal/theme/colors.go": {"desktop"},
            "desktop-native/internal/projectinventory/pipe_windows.go": {"desktop", "windows"},
            "desktop-native/internal/sidecar/run.go": ci.CORE | {"windows", "desktop"},
            "desktop-native/internal/app/lite_skill_catalog_gen.go": {"desktop", "package"},
            "server-go/internal/turnprompt/budget.go": ci.CORE,
            "server-go/internal/store/store.go": ci.CORE | ci.CLIENTS,
            "server-go/internal/threadshttp/route.go": ci.CORE | ci.CLIENTS,
            "server-go/internal/quotas/agy.go": ci.CORE | ci.CLIENTS | {"windows"},
            "server-go/internal/server/routes.go": ci.CORE | ci.CLIENTS | {"windows"},
            "server-go/internal/turns/stream_test.go": ci.CORE,
            "server-go/internal/nonexistent/new.go": ci.CORE | ci.CLIENTS,
            "relay-server/index.mjs": ci.CORE | ci.ANDROID,
            "electron/threadStateLedger.etest.ts": {"native"},
            "electron/threadStateLedger.test.ts": {"unit"},
            "server-go/internal/liteprofile/profile.go": ci.CORE | ci.CLIENTS | {"package"},
            "shared/types/chat.ts": ci.NODE | ci.CORE | ci.CLIENTS | {"windows"},
            ".github/workflows/tests.yml": ci.JOBS,
            "scripts/stage-profile-resources.mjs": ci.JOBS,
            "pnpm-lock.yaml": ci.JOBS,
            "new-code/mystery": ci.JOBS,
        }
        for path, expected in cases.items():
            with self.subTest(path=path):
                self.assertSetEqual(ci.plan([path]), set(expected))

    def test_expensive_integrations_follow_actual_transport_paths(self):
        # Normal server/native wire changes still run core, server and both
        # retained client fences but neither unrelated emulator nor Full IAB.
        public = ci.CORE | ci.CLIENTS
        self.assertSetEqual(ci.plan(["server-go/internal/threadshttp/route.go"]), public)
        self.assertSetEqual(ci.plan(["electron/agent.ts"]), ci.NODE | public | {"windows"})
        self.assertSetEqual(ci.plan(["server-go/internal/turns/stream.go"]), public)
        # Direct Android and mobile transport edits keep actual APK/emulator
        # and Android JVM. Full IAB is a separate, Full-only browser step.
        for path in ["android-native/app/src/main/Foo.kt", "relay-server/index.mjs",
                     "server-go/internal/mobilerelay/client.go", "server-go/internal/wshub/hub.go",
                     "server-go/internal/server/relay.go", "server-go/internal/server/g201e3_screenlive.go",
                     "electron/mobile-relay-keys.ts", "electron/relay-e2e-responder.ts",
                     "shared/lib/relayE2E/session.ts"]:
            with self.subTest(path=path):
                selected = ci.plan([path])
                self.assertTrue(ci.ANDROID <= selected)
                self.assertNotIn("browser", selected)
        for path in ["server-go/internal/iabhost/host.go", "server-go/internal/iabchrome/real_test.go",
                     "server-go/internal/server/server_browser.go", "server-go/internal/server/g205_iabrtcpage.go",
                     "server-go/internal/server/g198_chromelive.go"]:
            with self.subTest(path=path):
                selected = ci.plan([path])
                self.assertIn("browser", selected)
                self.assertIn("server", selected)
                self.assertNotIn("android_ui", selected)
        # Retained Chrome Relay has its own real MV3 package fixture. It is
        # not the Full IAB runtime and must not select that obsolete step.
        for path in ["electron/chrome-extension/manifest.json",
                     "server-go/internal/chromerelay/ws.go",
                     "server-go/internal/server/chromerelay.go",
                     "server-go/internal/nodebridge/chromerelay.go",
                     "server-go/internal/turns/native_chromerelay.go",
                     "desktop-native/internal/api/settings_chromerelay.go",
                     "server-go/internal/server/lite_chrome_relay_test.go"]:
            selected = ci.plan([path])
            self.assertIn("package", selected)
            self.assertNotIn("browser", selected)
            self.assertNotIn("android_ui", selected)
        self.assertSetEqual(ci.plan(["server-go/go.mod"]), ci.CORE | ci.CLIENTS | ci.ANDROID | {"windows", "browser", "package"})

    def test_chrome_extension_fixture_is_specific(self):
        for p in ["electron/chrome-extension/manifest.json", "server-go/internal/chromerelay/ws.go",
                  "server-go/internal/server/chromerelay.go", "server-go/internal/nodebridge/chromerelay.go",
                  "server-go/internal/turns/native_chromerelay.go", "desktop-native/internal/api/settings_chromerelay.go",
                  "electron/chrome-relay-lite-tools.test.ts", "server-go/contract/testdata/chrome-relay-tools.golden.txt",
                  "electron/skills/bundled/chrome-relay/SKILL.md", "scripts/lite-chrome-relay-e2e.mjs"]:
            self.assertTrue(ci.chrome_extension_requested([p]))
            self.assertIn("package", ci.plan([p]))
        for p in ["README.md", "pnpm-lock.yaml", "scripts/stage-profile-resources.mjs",
                  "desktop-native/internal/app/settings_chat.go", "server-go/internal/server/server.go"]:
            self.assertFalse(ci.chrome_extension_requested([p]))

    def test_union_and_unknown(self):
        self.assertSetEqual(ci.plan(["docs/foo.md", "android-native/Foo.kt", "apps/vscode/extension.cjs"]), ci.ANDROID)
        for invalid in ([], [""], ["../file"], ["/abs"]):
            self.assertSetEqual(ci.plan(invalid), set(ci.JOBS))

    def test_real_git_diff_includes_renamed_deleted_and_more_than_300(self):
        current = Path.cwd()
        with tempfile.TemporaryDirectory() as tmp, contextlib.ExitStack() as stack:
            os.chdir(tmp)
            stack.callback(os.chdir, current)
            def git(*args):
                return subprocess.check_output(["git", *args], stderr=subprocess.STDOUT, text=True).strip()
            git("init", "-q")
            git("config", "user.name", "fixture")
            git("config", "user.email", "fixture@example.invalid")
            for name in ("android-native/a.kt", "desktop-native/internal/projectinventory/old.go"):
                p = Path(name)
                p.parent.mkdir(parents=True, exist_ok=True)
                p.write_text(name, encoding="utf-8")
            git("add", ".")
            git("commit", "-qm", "base")
            git("branch", "target")
            Path("docs").mkdir()
            git("mv", "android-native/a.kt", "docs/a.md")
            git("rm", "desktop-native/internal/projectinventory/old.go")
            for i in range(325):
                Path(f"docs/{i:03}.md").write_text("docs")
            p = Path("apps/vscode/日本語 source.ts")
            p.parent.mkdir(parents=True)
            p.write_text("text")
            git("add", ".")
            git("commit", "-qm", "mixed changes")
            git("branch", "feature")
            git("checkout", "-q", "target")
            Path("target-only.txt").write_text("not a PR change")
            git("add", ".")
            git("commit", "-qm", "base advanced")
            base = git("rev-parse", "HEAD")
            git("merge", "--no-ff", "-m", "test PR merge", "feature")
            source = Path.cwd()
            # Mirror the workflow's depth-two sparse checkout of an actual
            # merge commit with an advanced target branch.
            clone = source / "runner"
            git("clone", "--quiet", "--depth=2", "--sparse", "file://" + str(source), str(clone))
            os.chdir(clone)
            git("sparse-checkout", "set", ".github/ci")
            paths = ci.checkout_diff(base)
            self.assertNotIn("target-only.txt", paths)
            self.assertGreater(len(paths), 300)
            self.assertIn("android-native/a.kt", paths)
            self.assertIn("desktop-native/internal/projectinventory/old.go", paths)
            self.assertIn(str(p), paths)
            self.assertSetEqual(ci.plan(paths), ci.ANDROID | {"windows", "desktop"})

    def test_manual_and_failed_inventory_fail_open(self):
        with tempfile.TemporaryDirectory() as tmp:
            out = Path(tmp) / "out"
            event_file = Path(tmp) / "event.json"
            for event, base, labels, head, target in [
                ("workflow_dispatch", "", [], "", ""),
                ("push", "", [], "", ""),
                ("pull_request", "not-a-sha", [], "q/feature", "lite"),
                ("pull_request", "a"*40, ["ci:full"], "q/feature", "lite"),
                ("pull_request", "a"*40, [], "q/sync-upstream-2998", "lite"),
            ]:
                out.write_text("")
                event_file.write_text(json.dumps({"pull_request": {
                    "labels": [{"name": name} for name in labels],
                    "head": {"ref": head}, "base": {"ref": target},
                }}))
                with patch.dict(os.environ, {"GITHUB_OUTPUT": str(out), "GITHUB_EVENT_NAME": event, "PR_BASE_SHA": base, "GITHUB_STEP_SUMMARY": "", "GITHUB_EVENT_PATH": str(event_file)}):
                    ci.main()
                outputs = dict(line.split("=", 1) for line in out.read_text().splitlines())
                self.assertNotIn("vscode", outputs)
                self.assertNotIn("vscode_host", outputs)
                full = event == "workflow_dispatch" or labels == ["ci:full"] or head.startswith("q/sync-upstream-")
                self.assertEqual(outputs.pop("chrome_extension"), str(full).lower())
                self.assertEqual(outputs, {job: "true" for job in ci.JOBS})
            for names in (["ci:full"], ["CI:FULL"], ["ci:full-extra"], ["review-needed"], []):
                event_file.write_text(json.dumps({"pull_request":{"labels":[{"name": name} for name in names]}}))
                self.assertEqual(ci.full_reason(str(event_file)), "explicit ci:full request" if names == ["ci:full"] else None)
            for head, base, expected in [("q/sync-upstream-2998", "lite", "pinned upstream sync candidate"),
                                         ("q/sync-upstream-2998", "main", None),
                                         ("q/feature", "lite", None)]:
                event_file.write_text(json.dumps({"pull_request":{"labels": [],
                    "head": {"ref": head}, "base": {"ref": base}}}))
                self.assertEqual(ci.full_reason(str(event_file)), expected)

if __name__ == "__main__":
    unittest.main()
