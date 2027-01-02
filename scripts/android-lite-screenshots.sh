#!/usr/bin/env bash
# CI only. Never target a person's phone; require the isolated offline emulator.
set -euo pipefail
: "${RUNNER_TEMP:?GitHub runner temp required}"
[[ "${GITHUB_ACTIONS:-}" == true ]]
serial=$(adb get-serialno)
[[ "$serial" == emulator-* ]]
device=(adb -s "$serial")
bash scripts/android-lite-offline-emulator.sh --check
out="$RUNNER_TEMP/lite-android-shots"
mkdir -p "$out"
shopt -s nullglob
app=(android-native/app/build/outputs/apk/debug/*.apk)
tests=(android-native/app/build/outputs/apk/androidTest/debug/*.apk)
[[ ${#app[@]} == 1 && ${#tests[@]} == 1 ]]
# The app package/runner identity is independent of its Kotlin namespace.
sdk="${ANDROID_HOME:-${ANDROID_SDK_ROOT:?Android SDK required}}"
aapt="$(find "$sdk/build-tools" -name aapt -type f | sort -V | tail -1)"
test -x "$aapt"
app_package="$("$aapt" dump badging "${app[0]}" | sed -n "s/^package: name='\([^']*\)'.*/\1/p")"
test_package="$("$aapt" dump badging "${tests[0]}" | sed -n "s/^package: name='\([^']*\)'.*/\1/p")"
[[ "$app_package" == com.liaoyinglong.dalma && "$test_package" == "$app_package.test" ]]
"$aapt" dump xmltree "${tests[0]}" AndroidManifest.xml > "$RUNNER_TEMP/d-alma-test-manifest.txt"
grep -F "android:targetPackage" "$RUNNER_TEMP/d-alma-test-manifest.txt" | grep -F "$app_package"
grep -F 'android:name' "$RUNNER_TEMP/d-alma-test-manifest.txt" | grep -F 'androidx.test.runner.AndroidJUnitRunner'
if [[ "${1:-}" == --install ]]; then
  "${device[@]}" install -r -t "${app[0]}"
  "${device[@]}" install -r -t "${tests[0]}"
  "${device[@]}" shell run-as "$app_package" rm -f files/lite-shots/composer.png files/lite-shots/settings.png files/lite-shot-diagnostics/settings-rejected.png
  exit 0
fi
# Both suites use exactly the same APKs installed in the previous step.
"${device[@]}" shell pm path "$app_package" | grep -F 'package:'
"${device[@]}" shell pm path "$test_package" | grep -F 'package:'
if [[ "${1:-}" == --all ]]; then
  # Reuse the exact two APKs already installed by the screenshot fixture.
  # Do not run a second Gradle JVM (6 GB configured) alongside the emulator
  # or uninstall/reinstall the apps. Keep every original test class and
  # assert the complete runner verdict; a lost emulator is still a failure.
  classes=me.yetone.alma.LiteSurfaceTest,me.yetone.alma.chat.AttachmentChipsTest,me.yetone.alma.app.ApprovalActionsTest,me.yetone.alma.relay.ResumeTunnelTest,me.yetone.alma.artifacts.ScreenFitFirstTest,me.yetone.alma.artifacts.ScreenKeysPadTest
  result="$RUNNER_TEMP/lite-android-instrumentation-full.txt"
  # Diagnostic-only: capture health *before* adb disappears. The original
  # 13-test invocation, timeout, offline guard and verdict remain unchanged.
  # No root, account data, process arguments or app payloads are requested.
  health="$RUNNER_TEMP/lite-android-health-diagnostics"
  health_pids=()
  if mkdir -p "$health"; then
    (
      set +e
      for ((sample=0; sample<160; sample++)); do
        date -u +'%FT%TZ'
        grep -E '^(MemTotal|MemAvailable|SwapTotal|SwapFree|Committed_AS):' /proc/meminfo
        for f in /sys/fs/cgroup/memory.current /sys/fs/cgroup/memory.max /sys/fs/cgroup/memory.events /proc/pressure/memory /proc/pressure/cpu; do
          if [[ -r "$f" ]]; then printf '%s\n' "$f"; cat "$f"; fi
        done
        # Names and resource counts only, not process arguments or environment.
        ps -eo pid,ppid,comm,rss,%mem,%cpu --sort=-rss | head -n 18
        timeout 2s adb devices -l
        echo ---
        sleep 3
      done
    ) > "$health/host-samples.txt" 2>&1 &
    health_pids+=("$!")
    # System crash/OOM/transport tags only, from this disposable offline AVD.
    (
      ulimit -f 4096
      exec timeout -k 3s 8m "${device[@]}" logcat -b system -b crash -b main -v threadtime \
        -T 1 AndroidRuntime:E ActivityManager:W ActivityTaskManager:W lmkd:I lowmemorykiller:I Watchdog:W art:E adbd:W SystemServer:W libc:F '*:S'
    ) > "$health/guest-system.txt" 2>&1 &
    health_pids+=("$!")
  fi
  # Preserve the raw AndroidJUnitRunner test statuses and a bounded logcat
  # diagnostic even when the emulator disappears mid-run.
  collect() {
    status=$?
    # Monitoring cannot change the test verdict, even on transport loss.
    trap - EXIT
    for pid in "${health_pids[@]}"; do kill "$pid" 2>/dev/null || true; done
    for pid in "${health_pids[@]}"; do wait "$pid" 2>/dev/null || true; done
    if (( status != 0 )); then
      { echo "Instrumentation exit $status"; adb devices -l; timeout 10s "${device[@]}" logcat -d -t 500; } > "$RUNNER_TEMP/lite-android-runtime-diagnostics.txt" 2>&1 || true
    fi
    exit "$status"
  }
  trap collect EXIT
  timeout 8m "${device[@]}" shell am instrument -w -r -e class "$classes" \
    "$test_package/androidx.test.runner.AndroidJUnitRunner" | tee "$result"
  grep -Eq 'OK \(13 tests\)' "$result"
  if grep -Eq '^INSTRUMENTATION_STATUS_CODE: -(3|4)' "$result"; then
    echo "Instrumentation skipped or assumption-failed a test" >&2; exit 1
  fi
  [[ "$("${device[@]}" get-state)" == device ]]
  bash scripts/android-lite-offline-emulator.sh --check
  exit 0
fi
[[ "${1:-}" == --visual && $# == 1 ]]
# Only this run enables screenshot assertions. The --all suite remains a
# functional test of all 13 cases even if the compositor cannot supply a PNG.
result="$RUNNER_TEMP/lite-android-instrumentation.txt"
status=0
timeout 5m "${device[@]}" shell am instrument -w -r -e almaCaptureVisual true -e class me.yetone.alma.LiteSurfaceTest \
  "$test_package/androidx.test.runner.AndroidJUnitRunner" | tee "$result" || status=$?
# Export successful captures even when a separate visual case was rejected.
# Never export the rejected screenshot to the passing screenshot directory.
for screen in composer settings; do
  if "${device[@]}" shell run-as "$app_package" test -s "files/lite-shots/$screen.png"; then
    "${device[@]}" exec-out run-as "$app_package" cat "files/lite-shots/$screen.png" > "$out/$screen.png"
  fi
done
if "${device[@]}" shell run-as "$app_package" test -s files/lite-shot-diagnostics/settings-rejected.png; then
  mkdir -p "$RUNNER_TEMP/lite-android-visual-diagnostics"
  "${device[@]}" exec-out run-as "$app_package" cat files/lite-shot-diagnostics/settings-rejected.png > "$RUNNER_TEMP/lite-android-visual-diagnostics/settings-rejected.png"
fi
if (( status != 0 )); then exit "$status"; fi
# am instrument may exit 0 after failed assertions: check the runner verdict.
grep -Eq 'OK \(3 tests\)' "$result"
if grep -Eq '^INSTRUMENTATION_STATUS_CODE: -(3|4)' "$result"; then
  echo "Visual instrumentation skipped or assumption-failed a test" >&2; exit 1
fi
python3 - "$out" <<'PY'
import binascii, hashlib, pathlib, struct, sys, zlib
digests=[]
for name in ['composer','settings']:
    data=(pathlib.Path(sys.argv[1])/(name+'.png')).read_bytes()
    assert data.startswith(b'\x89PNG\r\n\x1a\n'), 'not a PNG: '+name
    pos=8; images=[]; ended=False; width=height=0
    while pos+12<=len(data):
        n,kind=struct.unpack_from('>I4s',data,pos); payload=data[pos+8:pos+8+n]
        assert len(payload)==n
        assert binascii.crc32(kind+payload)==struct.unpack_from('>I',data,pos+8+n)[0]
        if kind==b'IHDR':
            width,height=struct.unpack_from('>II',payload)
            assert min(width,height)>=240 and max(width,height)<=8192, (name,width,height)
        elif kind==b'IDAT': images.append(payload)
        elif kind==b'IEND':
            ended=True; break
        pos+=n+12
    assert ended and width and len(zlib.decompress(b''.join(images)))>=height*width, 'truncated image'
    digests.append(hashlib.sha256(data).hexdigest())
    print(name, width,height,len(data),digests[-1])
assert digests[0]!=digests[1], 'same image for both screens'
PY
bash scripts/android-lite-offline-emulator.sh --check
