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

These are measured upstream release sizes, not a measurement of the proposed
candidate D-Alma release. The new CI audit builds the baseline Lite and candidate
Lite/Full using the same arm64 release/R8 and disposable debug signing config.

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

## Reproducible acceptance

The `Android Lite APK size audit` CI workflow uses actual APKs from separate
baseline/candidate checkouts with `ALMA_LITE=1`, then candidate with `ALMA_LITE=0`.
All use `:app:assembleRelease` and the same disposable runner's fallback signing
key. It checks the key fingerprints, D-Alma identity, arm64 ABI, Sherpa DEX and
.so absence in Lite/presence in Full, AgentGames byte equality in Full/absence
in Lite, exact retained library/assets/default font hashes, and a measured
savings of at least 25 MiB. It runs focused JVM regressions and stores only
the measured audit report/metadata (not an installer distribution).
The existing offline Android UI suite remains separate and unchanged.

Removing 23.06 MiB of speech JNI and 5.59 MiB of games is a **28.65 MiB
file-content target**, before normal DEX/resource shrinker differences.
No actual candidate size is claimed until that matched release audit finishes.
