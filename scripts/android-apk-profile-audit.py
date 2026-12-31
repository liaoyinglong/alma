#!/usr/bin/env python3
"""Compare three real arm64 release APKs built by the same CI run.

No install/execution, no signing credentials. Baseline and candidate Lite
and Full use the fork app ID and the same debug test signing pipeline.
"""
from __future__ import annotations

import argparse
import hashlib
import json
from collections import defaultdict
from pathlib import Path
from zipfile import ZIP_STORED, ZipFile

MIB = 1024 ** 2
VOICE = "lib/arm64-v8a/libsherpa-onnx-jni.so"
RETAIN_LIBS = (
    "lib/arm64-v8a/libjingle_peerconnection_so.so",
    "lib/arm64-v8a/libbarhopper_v3.so",
    "lib/arm64-v8a/libtermux.so",
)
RETAIN_ASSETS = ("assets/mermaid/", "assets/mlkit_barcode_models/", "assets/mascot/")
GAME = "assets/AgentGames/"
MAPPED_FONTS = {
    "inter_regular.ttf", "inter_italic.ttf", "inter_medium.ttf", "inter_semibold.ttf", "inter_bold.ttf",
    "jetbrainsmononerdfontmono_regular.ttf", "jetbrainsmononerdfontmono_bold.ttf",
}


def digest(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def inspect(path: Path, fonts: dict[str, str]) -> tuple[dict, dict[str, str], dict[str, dict], set[str]]:
    with ZipFile(path) as apk:
        entries = [i for i in apk.infolist() if not i.is_dir()]
        names = {i.filename for i in entries}
        assert len(names) == len(entries), f"{path}: duplicate ZIP entries"
        groups = defaultdict(lambda: {"stored_bytes": 0, "raw_bytes": 0, "entries": 0})
        fingerprints = {}
        actual_fonts = {}
        descriptors = set()
        font_hashes = {sha: name for name, sha in fonts.items()}
        for entry in entries:
            name = entry.filename
            if name.startswith("lib/"):
                group = "native"
            elif name.startswith("classes") and name.endswith(".dex"):
                group = "dex"
                raw = apk.read(name)
                if b"Lcom/k2fsa/sherpa/onnx/" in raw:
                    descriptors.add("sherpa-jni")
            elif name.startswith("assets/"):
                group = "assets_games" if name.startswith(GAME) else "assets_other"
            elif name.endswith((".ttf", ".otf", ".woff", ".woff2")):
                group = "fonts"
                sha = digest(apk.read(name))
                if sha in font_hashes:
                    original = font_hashes[sha]
                    actual_fonts[original] = {"sha256": sha, "stored": entry.compress_type == ZIP_STORED}
            elif name.startswith("res/") or name == "resources.arsc":
                group = "resources_other"
            else:
                group = "other"
            g = groups[group]
            g["stored_bytes"] += entry.compress_size
            g["raw_bytes"] += entry.file_size
            g["entries"] += 1
            if name.startswith("lib/") or name.startswith(GAME) or name.startswith(RETAIN_ASSETS):
                fingerprints[name] = digest(apk.read(name))
        abis = sorted({n.split("/")[1] for n in names if n.startswith("lib/")})
        assert abis == ["arm64-v8a"], f"{path}: not the intended release ABI: {abis}"
        assert groups["dex"]["entries"] > 0, f"{path}: no DEX"
        report = {
            "apk_bytes": path.stat().st_size,
            "sha256": digest(path.read_bytes()),
            "abi": abis,
            "groups": dict(groups),
            "native_files": {i.filename: i.compress_size for i in entries if i.filename.startswith("lib/")},
            "fonts": actual_fonts,
            "sherpa_dex_binding": "sherpa-jni" in descriptors,
            "games_entries": groups["assets_games"]["entries"],
        }
        return report, fingerprints, actual_fonts, names


def main() -> None:
    args = argparse.ArgumentParser()
    args.add_argument("--baseline-lite", type=Path, required=True)
    args.add_argument("--candidate-lite", type=Path, required=True)
    args.add_argument("--candidate-full", type=Path, required=True)
    args.add_argument("--font-dir", type=Path, required=True)
    args.add_argument("--output", type=Path, required=True)
    a = args.parse_args()
    fonts = {p.name: digest(p.read_bytes()) for p in a.font_dir.glob("*.ttf")}
    assert MAPPED_FONTS <= fonts.keys(), "default mapped fonts missing from source"
    before, bf, bfonts, bn = inspect(a.baseline_lite, fonts)
    after, af, afonts, an = inspect(a.candidate_lite, fonts)
    full, ff, ffonts, fn = inspect(a.candidate_full, fonts)
    assert VOICE in bn and VOICE in fn, "baseline/Full must really contain Sherpa"
    assert not any(n.startswith("lib/") and any(s in n.lower() for s in ("sherpa", "onnxruntime")) for n in an), "Lite still contains native ASR"
    assert before["sherpa_dex_binding"] and full["sherpa_dex_binding"], "baseline/Full native binding not found in DEX"
    assert not after["sherpa_dex_binding"], "Lite still contains native ASR bindings in DEX"
    bg = {n: sha for n, sha in bf.items() if n.startswith(GAME)}
    fg = {n: sha for n, sha in ff.items() if n.startswith(GAME)}
    assert bg and bg == fg, "Full game assets must preserve original bytes"
    assert not any(n.startswith(GAME) for n in an), "Lite still contains disabled game assets"
    for n in RETAIN_LIBS:
        assert bf.get(n) and bf[n] == af.get(n) == ff.get(n), f"retained library changed or missing: {n}"
    for prefix in RETAIN_ASSETS:
        b = {n: sha for n, sha in bf.items() if n.startswith(prefix)}
        l = {n: sha for n, sha in af.items() if n.startswith(prefix)}
        f = {n: sha for n, sha in ff.items() if n.startswith(prefix)}
        assert b and b == l == f, f"retained resource bytes changed: {prefix}"
    # A font already removed by baseline resource shrinking is not a
    # new product loss. Every baseline-bundled font must remain byte exact.
    assert set(bfonts) == set(afonts) and set(bfonts) <= set(ffonts), "baseline fonts unexpectedly removed/added"
    assert MAPPED_FONTS <= bfonts.keys(), "baseline default fonts unexpectedly missing"
    for n in bfonts:
        assert bfonts[n]["sha256"] == afonts[n]["sha256"] == ffonts[n]["sha256"] == fonts[n], f"font bytes changed: {n}"
    for n in MAPPED_FONTS:
        assert bfonts[n]["stored"] and afonts[n]["stored"] and ffonts[n]["stored"], f"memory-mapped font compressed: {n}"
    savings = before["apk_bytes"] - after["apk_bytes"]
    assert savings > 25 * MIB, f"expected genuine slimming beyond 25 MiB, got {savings / MIB:.2f} MiB"
    report = {"baseline_lite": before, "candidate_lite": after, "candidate_full": full, "lite_savings_bytes": savings,
              "lite_savings_percent": round(savings * 100 / before["apk_bytes"], 2)}
    a.output.write_text(json.dumps(report, indent=2) + "\n")
    for label, item in (("Baseline Lite", before), ("Candidate Lite", after), ("Candidate Full", full)):
        print(f"{label}: {item['apk_bytes'] / MIB:.2f} MiB, SHA256 {item['sha256']}")
        for group, numbers in sorted(item["groups"].items(), key=lambda kv: -kv[1]["stored_bytes"]):
            print(f"  {group:18} {numbers['stored_bytes'] / MIB:6.2f} MiB stored / {numbers['raw_bytes'] / MIB:6.2f} MiB raw")
    print(f"Measured Lite savings: {savings / MIB:.2f} MiB ({report['lite_savings_percent']}%)")


if __name__ == "__main__":
    main()
