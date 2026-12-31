#!/usr/bin/env python3
"""Lightweight permanent fence on the already-built Android Lite Debug APK.

No build, install, network, or baseline size threshold. The manual Release
size audit is separate; this catches reintroduced disabled native code/assets.
"""
import argparse
import hashlib
from pathlib import Path
from zipfile import ZIP_STORED, ZipFile

RETAINED = ("libjingle_peerconnection_so.so", "libbarhopper_v3.so", "libtermux.so")
RETAIN_ASSETS = ("assets/mermaid/", "assets/mlkit_barcode_models/", "assets/mascot/")
MAPPED_FONTS = (
    "inter_regular.ttf", "inter_italic.ttf", "inter_medium.ttf", "inter_semibold.ttf", "inter_bold.ttf",
    "jetbrainsmononerdfontmono_regular.ttf", "jetbrainsmononerdfontmono_bold.ttf",
)


def require(condition, message):
    if not condition:
        raise SystemExit(f"Lite APK fence failed: {message}")


def verify(apk_path: Path, font_dir: Path) -> None:
    mapped = {hashlib.sha256((font_dir / name).read_bytes()).hexdigest(): name for name in MAPPED_FONTS}
    with ZipFile(apk_path) as apk:
        info = {i.filename: i for i in apk.infolist() if not i.is_dir()}
        require(not any(name.startswith("lib/") and any(x in name.lower() for x in ("sherpa", "onnxruntime")) for name in info), "disabled speech native libraries are packaged")
        require(not any(name.startswith("assets/AgentGames/") for name in info), "disabled Herdr game assets are packaged")
        dex = [name for name in info if name.startswith("classes") and name.endswith(".dex")]
        require(dex, "APK contains no DEX")
        for name in dex:
            require(b"Lcom/k2fsa/sherpa/onnx/" not in apk.read(name), f"native speech bindings present in {name}")
        abis = {name.split("/")[1] for name in info if name.startswith("lib/")}
        require("arm64-v8a" in abis, "arm64 native ABI missing")
        for abi in abis:
            for name in RETAINED:
                require(f"lib/{abi}/{name}" in info, f"retained native {abi}/{name} missing")
        for prefix in RETAIN_ASSETS:
            require(any(name.startswith(prefix) for name in info), f"retained asset collection {prefix} missing")
        found = set()
        for name, entry in info.items():
            if name.endswith(".ttf"):
                sha = hashlib.sha256(apk.read(name)).hexdigest()
                if sha in mapped:
                    require(entry.compress_type == ZIP_STORED, f"mmap font {mapped[sha]} compressed")
                    found.add(sha)
        require(found == set(mapped), "one or more default mmap font files missing or changed")
    print(f"Lite APK fence passed ({apk_path.stat().st_size / 1024**2:.2f} MiB, {len(abis)} ABI(s)); disabled speech and games absent; retained media, QR, terminal, assets and all seven mapped fonts present")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("apk", type=Path)
    parser.add_argument("--font-dir", required=True, type=Path)
    args = parser.parse_args()
    verify(args.apk, args.font_dir)
