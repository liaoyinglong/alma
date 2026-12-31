#!/bin/bash
# Run on Linux or macOS. Real build.sh + content cache; only Apple tools are
# fixtures. Never build or sign anything in the checkout.
set -euo pipefail
src="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"
mkdir -p tools first/src second cache
cp "$src/build.sh" "$src/Info.plist" first/
printf 'original\n' >first/src/main.swift
cp -R first/. second/
export PATH="$tmp/tools:$PATH" ALMA_HELPER_CACHE_DIR="$tmp/cache" ALMA_HELPER_ARCH=arm64 ALMA_HELPER_PROFILE=lite
unset CPATH C_INCLUDE_PATH CPLUS_INCLUDE_PATH LIBRARY_PATH SWIFT_DRIVER_SWIFT_FRONTEND_EXEC
export COMPILE_LOG="$tmp/compiles" SIGN_LOG="$tmp/signs" SDK_BUILD=1
: >"$COMPILE_LOG"; : >"$SIGN_LOG"
printf '#!/bin/sh\necho Darwin\n' >tools/uname
printf '#!/bin/sh\necho fixture-os-build\n' >tools/sw_vers
cat >tools/xcrun <<'SH'
#!/bin/sh
[ "${NO_SDK:-0}" = 0 ] || exit 1
printf '%s\n' "$*:${SDK_BUILD}"
SH
cat >tools/swiftc <<'SH'
#!/bin/bash
set -eu
if [[ "$1" = --version ]]; then echo "swift ${SWIFT_VERSION:-1}"; exit 0; fi
echo compile >> "$COMPILE_LOG"
[[ "${FAIL_BUILD:-0}" = 0 ]] || exit 1
printf 'compiled:%s\n' "$ALMA_HELPER_ARCH" > "${!#}"
SH
cat >tools/codesign <<'SH'
#!/bin/bash
set -eu
echo sign >> "$SIGN_LOG"
# The cache must never capture bytes changed by signing.
printf 'signed\n' >> "${!#}/Contents/MacOS/AlmaComputerUse"
SH
printf '#!/bin/sh\ntrue\n' >tools/lipo
chmod +x tools/*
count() { tr -d ' ' < <(wc -l < "$1"); }
run_build() {
    bash "$1/build.sh" > "$tmp/build-log" 2>&1 || { cat "$tmp/build-log" >&2; return 1; }
    [[ "$(count "$COMPILE_LOG")" = "$2" ]] || { cat "$tmp/build-log"; echo "Expected $2 compilations"; exit 1; }
    [[ "$(grep -c '^signed$' "$1/Alma Computer Use.app/Contents/MacOS/AlmaComputerUse")" = 1 ]]
}
run_build first 1
run_build second 1 # identical sources, different staging paths
grep -q 'Reusing cached AlmaComputerUse' "$tmp/build-log"
[[ "$(count "$SIGN_LOG")" = 2 ]]
# Previously packaged output cannot count as a hit by mere existence.
for f in cache/*; do printf 'damaged\n' > "$f"; done
run_build second 2; run_build second 2
rm -r cache
run_build second 3
echo change >> second/src/main.swift; run_build second 4
echo '<!--change-->' >> second/Info.plist; run_build second 5
echo '# change' >> second/build.sh; run_build second 6
export SDK_BUILD=2; run_build second 7
export SWIFT_VERSION=2; run_build second 8
export ALMA_HELPER_ARCH=x86_64; run_build second 9
export ALMA_HELPER_PROFILE=full; run_build second 10
# An incomplete fingerprint / unusable cache must not stop genuine builds.
export NO_SDK=1; run_build second 11; run_build second 12; unset NO_SDK
export ALMA_HELPER_CACHE_DIR="$tmp/not-a-directory"; touch "$ALMA_HELPER_CACHE_DIR"; run_build second 13
export ALMA_HELPER_CACHE_DIR="$tmp/cache"
# A failed miss must not publish an entry or become a stale success.
echo changed-again >> second/src/main.swift
if FAIL_BUILD=1 bash second/build.sh > "$tmp/build-log" 2>&1; then exit 1; fi
run_build second 15; run_build second 15
# Two independent cold stages may both compile, but never share a partial
# output. The following build must hit a complete entry.
export ALMA_HELPER_CACHE_DIR="$tmp/concurrent"
bash first/build.sh > /dev/null & one=$!
cp -R first/src first/Info.plist first/build.sh second/
bash second/build.sh > /dev/null & two=$!
wait "$one"; wait "$two"
before="$(count "$COMPILE_LOG")"
run_build second "$before"
echo 'PASS: helper cache reuse, invalidation, signing, failure and concurrent publish'
