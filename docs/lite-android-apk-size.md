# D-Alma Android physical APK slimming

## Why the APK is large

The official upstream Android 11.40 arm64 release is 78,799,677 bytes
(75.15 MiB), SHA-256
`1f343ecaf34606744e0762251cf35e15526e1f5e851bc76d0361123f43822b10`.
The measured file was downloaded from the
[official release assets](https://github.com/yetone/alma-releases/releases/expanded_assets/android-v11.40).
The fork's
[Lite debug artifact](https://github.com/liaoyinglong/alma/actions/runs/52921835122/artifacts/18311169530)
at `2cb348e5` contained byte-identical arm64 native libraries; its Android
subtree was unchanged at `165f9358`. Debug's artifact ZIP was 123 MB, but its
actual universal APK was 279.18 MiB; these are different containers and build
types. Android's installed storage can also include ART-compiled code and app
data, which are not included in APK archive size.

| Official upstream arm64 release | Stored in APK (MiB) |
| --- | ---: |
| Sherpa-ONNX JNI (local voice recognition) | 23.06 |
| WebRTC | 11.01 |
| ML Kit barcode JNI | 4.72 |
| Other native libraries | 0.04 |
| DEX (R8-shrunk) | 12.67 |
| Fonts | 12.84 |
| Herdr AgentGames media/assets | 5.59 |
| Other assets | 2.62 |
| Resources, signing and overhead | 2.60 |
| **Total** | **75.15** |

These are measured upstream release sizes. The matched D-Alma release audit below separately measures the actual candidate using the same arm64/R8 and disposable debug signing pipeline as its baseline.

## Actual boundary

- Default `ALMA_LITE` (unset or other than 0): no Sherpa AAR fetch during Gradle
  configuration, no dependency, no native implementation or model downloader
  in the Kotlin source set, no JNI or model startup from stale voice settings.
  Existing installed model data is not deleted; historical audio attachments
  and their player do not depend on the speech recognizer.
- Explicit `ALMA_LITE=0`: original native Sherpa implementation, checksum,
  ASR download behavior, model paths and ProGuard keep rule remain present.
- The Herdr Agents games are not a Lite product. All original game media moves
  into a Full-only asset source set, byte for byte, and legacy/direct entry
  points also check product availability. No game user data/preferences removed.
- Preserve WebRTC remote screen, ML Kit QR pairing, Termux, Relay, all active
  fonts, Mermaid and mascot assets. Preserve the seven memory-mapped fonts'
  uncompressed storage (postmortem 422). No changes to package IDs, signing
  ownership, release publication, or arm64 filter.

## Actual matched Release result

The [one-time audit run 52929617261](https://github.com/liaoyinglong/alma/actions/runs/52929617261)
succeeded, with [verified comparison artifact 18315974024](https://github.com/liaoyinglong/alma/actions/runs/52929617261/artifacts/18315974024)
(SHA-256 `e4eb2b3ad89a954299e078c4926d6b13f7397c3c626dfd68c32e8d31d23939bc`).
All three builds used `:app:assembleRelease`, arm64/R8, the same D-Alma
application ID, 11.40 version and same disposable runner certificate.
The before commit was `165f9358809d6ef7c77decbf3ce9a9d22c020298`; the
audited candidate was `a66e8f6b3c8656192c157c2eb9be1f85b064fed9`.

| Matched release build | Bytes | MiB | Sherpa bindings | Game assets |
| --- | ---: | ---: | --- | ---: |
| Baseline Lite | 78,564,226 | 74.92 | Present | 133 |
| Candidate Lite | 48,183,389 | 45.95 | Absent | 0 |
| Candidate Full | 78,728,066 | 75.08 | Present | 133 |

**Measured Lite reduction: 30,380,837 bytes / 28.97 MiB / 38.67%.**
Native arm64 files fell 38.83 → 15.78 MiB; games fell 5.59 → 0 MiB;
DEX fell 12.49 → 12.19 MiB. The audit verified all 13 source font files
and their seven mmap-stored faces, all retained assets, WebRTC/QR/terminal
library byte identity, Full native ASR and original game assets. It also
verified candidate Lite's AAR did not exist before or after the build,
and focused Release JVM regressions passed in both profiles. These are
test-signed release-variant APK size measurements, not published installers.

## Reproducible checks without recurring three-release builds

The expensive `Android Lite APK size audit` workflow is **manual-only**
(`workflow_dispatch`), with an explicit pre-slim `baseline_ref` commit
(defaults to the original `165f9358…` above). GitHub requires the workflow
definition to exist on the default branch to expose manual dispatch. In this
fork, `main` is the upstream mirror and does not currently include this file,
so the **Run workflow button is not available yet**. Do not modify main just
to enable this. The baseline threshold of 25 MiB is intentional for the
pre-slim baseline, not a requirement for future ordinary PRs.

### Reproduce the three-APK comparison locally

Use a disposable Linux build machine or container with JDK 21, Android SDK
and Git. Do **not** mount a personal Android signing directory or install the
resulting test packages. Starting from a checkout of the fork:

```bash
set -euo pipefail
# In a disposable machine/container only:
test ! -e "$HOME/.config/d-alma-android/keystore.properties"
test ! -e "$HOME/.config/alma-android/keystore.properties"
git cat-file -e 165f9358809d6ef7c77decbf3ce9a9d22c020298^{commit}
audit="$(mktemp -d)"
git worktree add --detach "$audit/baseline" 165f9358809d6ef7c77decbf3ce9a9d22c020298
git worktree add --detach "$audit/candidate" HEAD
mkdir "$audit/reports"
export ALMA_ORIGINAL_CLIENT=0
(
  cd "$audit/baseline/android-native"
  ALMA_LITE=1 ./gradlew --no-daemon :app:assembleRelease
  cp app/build/outputs/apk/release/app-release.apk "$audit/reports/baseline-lite.apk"
)
(
  cd "$audit/candidate/android-native"
  aar=app/libs/sherpa-onnx-static-link-onnxruntime-2.0.1.aar
  test ! -e "$aar"
  ALMA_LITE=1 ./gradlew --no-daemon :app:assembleRelease
  test ! -e "$aar"
  cp app/build/outputs/apk/release/app-release.apk "$audit/reports/candidate-lite.apk"
  ALMA_LITE=0 ./gradlew --no-daemon :app:assembleRelease
  echo "07e042d97f3a6bd5b7fe74d4eef0513dc01a714b16c15a903250095aba43a575  $aar" | sha256sum -c
  cp app/build/outputs/apk/release/app-release.apk "$audit/reports/candidate-full.apk"
)
sdk="${ANDROID_HOME:-${ANDROID_SDK_ROOT:?Set an Android SDK directory}}"
aapt="$(find "$sdk/build-tools" -name aapt -type f | sort -V | tail -1)"
apksigner="$(dirname "$aapt")/apksigner"
for apk in "$audit/reports/"*.apk; do
  "$apksigner" verify --print-certs "$apk" > "$apk.signing.txt"
  sed -n 's/.*certificate SHA-256 digest: //p' "$apk.signing.txt" | sort -u > "$apk.signing-digests.txt"
  test -s "$apk.signing-digests.txt"
  "$aapt" dump badging "$apk" > "$apk.badging.txt"
  grep -F "package: name='com.liaoyinglong.dalma'" "$apk.badging.txt"
  grep -F "application-label:'D-Alma'" "$apk.badging.txt"
  grep -F "native-code: 'arm64-v8a'" "$apk.badging.txt"
done
for name in candidate-lite candidate-full; do
  diff "$audit/reports/baseline-lite.apk.signing-digests.txt" "$audit/reports/$name.apk.signing-digests.txt"
done
python3 "$audit/candidate/scripts/android-apk-profile-audit.py" \
  --baseline-lite "$audit/reports/baseline-lite.apk" \
  --candidate-lite "$audit/reports/candidate-lite.apk" \
  --candidate-full "$audit/reports/candidate-full.apk" \
  --font-dir "$audit/candidate/android-native/app/src/main/res/font" \
  --output "$audit/reports/comparison.json" | tee "$audit/reports/comparison.txt"
printf 'Private comparison directory: %s\n' "$audit/reports"
```

Keep the audit report locally; do not publish the disposable test APKs. The
original dedicated workflow also includes focused release JVM checks.

The existing Android Lite CI job now verifies the **already-built Debug APK**
with `scripts/android-lite-apk-fence.py`: forbidden Sherpa/ONNX JNI,
DEX bindings and Herdr game assets absent; required native libraries, active
assets and seven default mapped fonts present; no AAR downloaded. This does
not add another build or any recurring size-delta threshold. The existing
targeted Debug JVM invocation also runs the profile boundary test, and the
offline Android UI suite remains unchanged. The lightweight fence passed
the actual post-slim universal Debug APK and rejected the original debug APK.
The original test run's three LiteSurface UI cases passed, but the all-suite
run was interrupted when the emulator became offline at test 4 of 13.


After merging the Android project picker (#39), the combined `739f7d0a`
[CI run](https://github.com/liaoyinglong/alma/actions/runs/52933713606)
compiled the actual Debug APK and passed all targeted profile and project
JVM checks, Android chat fences, Go/core and desktop checks. Its independently
inspected APK [artifact 18317490939](https://github.com/liaoyinglong/alma/actions/runs/52933713606/artifacts/18317490939)
was 186,612,865 bytes (177.97 MiB, four ABIs), and all native/game/font/asset
entries were identical to the original audited slim Debug APK. The APK fence
passed both in CI and independently. Android instrumentation passed 10 of 13
cases; the remaining three LiteSurface cases and the independent project
picker case correctly refused to run under the emulator's active-network
isolation guard. No guard was bypassed and no failing product assertion was
observed; not all emulator tests passed. See [diagnostics](https://github.com/liaoyinglong/alma/actions/runs/52933713606/artifacts/18318065533).
