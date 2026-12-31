#!/bin/bash
set -euo pipefail

# Only build on macOS — AX + ScreenCaptureKit are Apple-only.
if [[ "$(uname)" != "Darwin" ]]; then
    echo "Skipping Alma Computer Use build (not macOS)"
    exit 0
fi

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
APP_DIR="$SCRIPT_DIR/Alma Computer Use.app"
MACOS_DIR="$APP_DIR/Contents/MacOS"
PLIST_SRC="$SCRIPT_DIR/Info.plist"
PLIST_DST="$APP_DIR/Contents/Info.plist"
SRC_DIR="$SCRIPT_DIR/src"

mkdir -p "$MACOS_DIR"
cp "$PLIST_SRC" "$PLIST_DST"

SOURCES=(
    "$SRC_DIR/main.swift"
    "$SRC_DIR/Protocol.swift"
    "$SRC_DIR/FeatureFlags.swift"
    "$SRC_DIR/ElementStore.swift"
    "$SRC_DIR/AXBridge.swift"
    "$SRC_DIR/EventDispatch.swift"
    "$SRC_DIR/RemoteControl.swift"
    "$SRC_DIR/LockScreen.swift"
    "$SRC_DIR/RemoteSession.swift"
    "$SRC_DIR/RemoteScroll.swift"
    "$SRC_DIR/RemoteWindows.swift"
    "$SRC_DIR/DisplayModes.swift"
    "$SRC_DIR/FocusStealth.swift"
    "$SRC_DIR/ActionCursor.swift"
    "$SRC_DIR/AppStateDiff.swift"
    "$SRC_DIR/TypeVerification.swift"
    "$SRC_DIR/VictimObservation.swift"
    "$SRC_DIR/AppCommandRegistry.swift"
    "$SRC_DIR/ForbiddenTargets.swift"
    "$SRC_DIR/MenuShortcuts.swift"
    "$SRC_DIR/VisualIndex.swift"
    "$SRC_DIR/WindowList.swift"
    "$SRC_DIR/AppUsage.swift"
    "$SRC_DIR/Capture.swift"
    "$SRC_DIR/Overlay.swift"
    "$SRC_DIR/PIPWindow.swift"
    "$SRC_DIR/MCPServer.swift"
    "$SRC_DIR/AppshotEvents.swift"
    "$SRC_DIR/BareModifierMonitor.swift"
    "$SRC_DIR/Appshot.swift"
    "$SRC_DIR/Daemon.swift"
)

# Frameworks used:
#   AppKit                — NSWorkspace / NSRunningApplication / NSBitmapImageRep
#   ApplicationServices   — AXUIElement & friends
#   CoreGraphics          — CGWindowID, CGRect, CGEvent (physical click path)
#   CoreServices          — Spotlight / NSMetadataQuery for list_apps recency
#   ScreenCaptureKit      — Window-scoped screenshots (macOS 12.3+, new API 14+)
FRAMEWORKS=(-framework AppKit -framework ApplicationServices -framework AVFoundation -framework Carbon -framework IOKit -framework CoreGraphics -framework CoreMedia -framework CoreServices -framework CoreVideo -framework ImageIO -framework Network -framework ScreenCaptureKit -framework Security -framework Vision)

# macOS 13 floor gives us the full set of AX/SCK APIs we need without
# writing separate legacy code paths. Alma itself already targets recent
# macOS.
TARGET_OS=13.0

# Cache only swiftc's output. The canonical plist and final app signature are
# always produced by this invocation, in the caller's staging directory.
CACHE_DIR="${ALMA_HELPER_CACHE_DIR:-$SCRIPT_DIR/../desktop-native/build/.pack/helper-cache/standalone}"
helper_inputs() (
    cd "$SCRIPT_DIR" || return 1
    # Custom includes, link libraries or a substituted frontend can change
    # independently of the selected Apple SDK/toolchain.
    [[ -z "${CPATH:-}${C_INCLUDE_PATH:-}${CPLUS_INCLUDE_PATH:-}${LIBRARY_PATH:-}${SWIFT_DRIVER_SWIFT_FRONTEND_EXEC:-}" ]] || return 1
    printf '%s\n' "darwin/$1/$TARGET_OS" "${ALMA_HELPER_PROFILE:-standalone}" "${SDKROOT:-}" "${DEVELOPER_DIR:-}" "${TOOLCHAINS:-}" "${MACOSX_DEPLOYMENT_TARGET:-}" || return 1
    command -v swiftc && xcrun --find swiftc && xcrun --find ld && swiftc --version &&
        sw_vers -buildVersion && xcrun --show-sdk-path &&
        xcrun --show-sdk-version && xcrun --show-sdk-build-version &&
        LC_ALL=C shasum -a 256 build.sh Info.plist src/*.swift
)
digest() { shasum -a 256 | cut -d' ' -f1; }

build_arch() {
    local arch="$1" out="$2" key="" hit sum tmp
    # Relative input names make the key independent of the staging path.
    # No complete fingerprint (or cache unavailable)? Do a normal build.
    if key="$(helper_inputs "$arch" | digest)" && [[ -n "$key" ]] && mkdir -p "$CACHE_DIR"; then
        for hit in "$CACHE_DIR/$key."*; do
            [[ -f "$hit" && ! -L "$hit" ]] || continue
            if sum="$(digest < "$hit")" && [[ "$hit" == "$CACHE_DIR/$key.$sum" ]] && cp "$hit" "$out"; then
                echo "Reusing cached AlmaComputerUse for $arch"
                return 0
            fi
        done
    else
        key=""
        echo "AlmaComputerUse cache unavailable; compiling $arch" >&2
    fi
    echo "Building AlmaComputerUse for $arch..."
    swiftc "${SOURCES[@]}" \
        "${FRAMEWORKS[@]}" \
        -target "${arch}-apple-macosx${TARGET_OS}" \
        -O -o "$out"
    # Publish by rename, never via a hard link to the binary codesign mutates.
    if [[ -n "$key" ]] && sum="$(digest < "$out")" && tmp="$(mktemp "$CACHE_DIR/.new.XXXXXXXX")"; then
        if ! cp "$out" "$tmp" || ! mv -f "$tmp" "$CACHE_DIR/$key.$sum"; then
            rm -f "$tmp"
            echo "Could not save AlmaComputerUse cache; continuing" >&2
        fi
    fi
}

ARCH="${ALMA_HELPER_ARCH:-}"
if [[ -n "$ARCH" && "$ARCH" != "universal" ]]; then
    build_arch "$ARCH" "$MACOS_DIR/AlmaComputerUse"
else
    build_arch arm64   "$MACOS_DIR/AlmaComputerUse-arm64"
    build_arch x86_64  "$MACOS_DIR/AlmaComputerUse-x86_64"

    echo "Creating universal binary..."
    lipo -create \
        "$MACOS_DIR/AlmaComputerUse-arm64" \
        "$MACOS_DIR/AlmaComputerUse-x86_64" \
        -output "$MACOS_DIR/AlmaComputerUse"
    rm "$MACOS_DIR/AlmaComputerUse-arm64" "$MACOS_DIR/AlmaComputerUse-x86_64"
fi
chmod +x "$MACOS_DIR/AlmaComputerUse"

# Ad-hoc sign so macOS reads the Info.plist usage strings and assigns a stable
# TCC identity. Real release builds are re-signed with Alma's Developer ID by
# electron-builder when the whole app is notarised.
echo "Signing Alma Computer Use.app..."
codesign --force --sign - --identifier com.yetone.alma.computer-use "$APP_DIR"

echo "Done: $APP_DIR ($(lipo -info "$MACOS_DIR/AlmaComputerUse"))"
