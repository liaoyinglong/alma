#!/usr/bin/env bash
# Build both test binaries before starting a short-lived, isolated fixture.
# Never connect to a user's Alma, invoke a provider, or leave a server running.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
sandbox="$(mktemp -d)"
shots="${1:-$root/desktop-native/build/d-alma-fixture-shots}"
mkdir -p "$shots" "$sandbox/home"
shots="$(cd "$shots" && pwd)"
pid=""
cleanup() {
  touch "$sandbox/fixture.json.done"
  if [ -n "$pid" ]; then wait "$pid" || true; cat "$sandbox/backend.log"; fi
  rm -rf "$sandbox"
}
trap cleanup EXIT
(cd "$root/server-go" && go test -c -o "$sandbox/backend" ./internal/server)
(cd "$root/desktop-native" && go test -c -o "$sandbox/native" ./internal/app)
export HOME="$sandbox/home" XDG_CONFIG_HOME="$sandbox/home" ALMA_NATIVE_PREFS="$sandbox/prefs.json"
export ALMA_TEST_AUTH_BASE=http://127.0.0.1:9
export D_ALMA_TEST_FIXTURE_MANIFEST="$sandbox/fixture.json" ALMA_LITE_UI_SHOTS="$shots"
"$sandbox/backend" -test.run '^TestDAlmaRendererFixture$' -test.v -test.timeout=2m30s > "$sandbox/backend.log" 2>&1 &
pid=$!
for n in $(seq 1 100); do
  [ -s "$D_ALMA_TEST_FIXTURE_MANIFEST" ] && break
  if ! kill -0 "$pid" 2>/dev/null; then cat "$sandbox/backend.log"; exit 1; fi
  sleep .1
done
test -s "$D_ALMA_TEST_FIXTURE_MANIFEST"
# Each profile opens two independent native D-Alma App connection states
# against the same actual Go-only backend; no Node-only feature is tested.
D_ALMA_FIXTURE_UI_PROFILE=1 "$sandbox/native" -test.run '^TestDAlmaConnectedNative$' -test.v
D_ALMA_FIXTURE_UI_PROFILE=0 "$sandbox/native" -test.run '^TestDAlmaConnectedNative$' -test.v
touch "$sandbox/fixture.json.done"
wait "$pid"; pid=""
cat "$sandbox/backend.log"
echo "Native screenshots at $shots"
