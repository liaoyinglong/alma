#!/usr/bin/env bash
# CI-only loopback namespace; no account, provider, remote workspace or real DB.
set -euo pipefail
[[ "${ALMA_ISOLATED_CI:-}" == 1 ]]
[[ "$(ip -o link show | awk -F ': ' '{print $2}')" == lo && -z "$(ip route show default)" ]]
root="$1"; temp="$2"; code="$3"; node="$4"
mkdir -p "$temp/home" "$temp/shots"
export HOME="$temp/home" XDG_CONFIG_HOME="$temp/home/config" ALMA_TEST_AUTH_BASE=http://127.0.0.1:9
export D_ALMA_TEST_FIXTURE_MANIFEST="$temp/manifest.json" ALMA_VSCODE_SHOTS="$temp/shots"
"$temp/backend" -test.run '^TestDAlmaRendererFixture$' -test.v -test.timeout=2m30s >"$temp/backend.log" 2>&1 &
pid=$!
cleanup(){ touch "$D_ALMA_TEST_FIXTURE_MANIFEST.done"; wait "$pid" || true; cat "$temp/backend.log"; }
trap cleanup EXIT
for n in $(seq 1 100); do
 [[ -s "$D_ALMA_TEST_FIXTURE_MANIFEST" ]] && break
 kill -0 "$pid"
 sleep .1
done
workspace="$("$node" -p "JSON.parse(require('fs').readFileSync(process.env.D_ALMA_TEST_FIXTURE_MANIFEST,'utf8')).dataDir+'/shared-project'")"
xvfb-run -a -s '-screen 0 1440x960x24' timeout --signal=TERM --kill-after=5s 95s "$code" --no-sandbox --use-gl=angle --use-angle=swiftshader --disable-workspace-trust --skip-welcome --skip-release-notes --user-data-dir "$temp/code-data" --extensions-dir "$temp/code-extensions" --extensionDevelopmentPath "$root/apps/vscode" --extensionTestsPath "$root/apps/vscode/test/real-backend.integration.cjs" "$workspace"
touch "$D_ALMA_TEST_FIXTURE_MANIFEST.done"
wait "$pid"
cat "$temp/backend.log"
trap - EXIT
