# Android Lite: isolated acceptance

The Android and desktop profiles both default to Lite. Android keeps ordinary
Chat, ACP, attachments, pairing, remote files, relay and notification registration;
it removes the retired Voice, Personal and Herdr agent-chat launcher/widget
entry points. Existing launcher intents now open ordinary New Chat. A Full build
(`ALMA_LITE=0`) retains the original launcher and widget, with the same package ID.

## Build locally (macOS/Linux shell)

From this PR's checkout, with JDK 21, the Android SDK (required platform per
`android-native/app/build.gradle.kts`), an Android emulator, Node/pnpm and Go
installed:

```sh
corepack pnpm install --frozen-lockfile
pnpm build:server
(cd server-go && go build -o ../bin/alma-lite-server ./cmd/alma-server)
(cd desktop-native && go build -o ../bin/alma-lite-desktop .)
(cd android-native && ALMA_LITE=1 ./gradlew --no-daemon \
  :app:assembleDebug :app:testDebugUnitTest \
  --tests 'me.yetone.alma.LiteProfileTest' \
  --tests 'me.yetone.alma.app.AlmaWidgetRouteTest')
```

The Desktop build is optional for the Android local HTTP check. Start a **new,
disposable emulator** (do not install the same-package debug APK onto your
production phone or uninstall the real app). The PR's Android CI also produces
a debug APK artifact, native Android screenshots if instrumentation succeeds,
and test reports.

Run a separate local server using a disposable empty home and data directory.
Select a free port; the example uses 23197. Keep this terminal open:

```sh
ROOT=$PWD
T=$(mktemp -d)
mkdir -p "$T/home" "$T/data" "$T/config"
export HOME="$T/home" XDG_CONFIG_HOME="$T/config"
export ALMA_DATA_DIR="$T/data" ALMA_USER_DATA_DIR="$T/data"
export ALMA_NATIVE_PREFS="$T/ui.json" ALMA_LITE=1 ALMA_PORT=23197
export ALMA_NODE_SERVER="$ROOT/bin/server.mjs"
printf 'Isolated data: %s\n' "$T"
"$ROOT/bin/alma-lite-server" serve --port 23197 --data-dir "$T/data"
```

In another terminal at the checkout, verify the server and select the **actual
new emulator serial** shown by `adb devices` (example: emulator-5554):

```sh
curl --fail http://127.0.0.1:23197/api/health
adb devices
adb -s emulator-5554 install android-native/app/build/outputs/apk/debug/app-debug.apk
adb -s emulator-5554 reverse tcp:23197 tcp:23197
adb -s emulator-5554 shell am start -n me.yetone.alma/.app.AlmaActivity \
  --es ALMA_DEV_BASE_URL http://127.0.0.1:23197
```

`ALMA_DEV_BASE_URL` is read from debug-only launch extras. The app constructs an
in-memory development pairing; it is never persisted. This is a local HTTP smoke
test, **not** a real Relay pairing, remote notification or production account.
Use a separate test configuration for any real model or ACP provider. For the
optional desktop check, run the native desktop binary in the same isolated
environment only when another Alma desktop instance is not running; the desktop
single-instance mechanism can otherwise forward to the existing instance.

When finished, stop the test server with Ctrl+C and remove only the test
emulator reverse mapping:

```sh
adb -s emulator-5554 reverse --remove tcp:23197
```

## What to check before merging

| Flow | Expected |
| --- | --- |
| Fresh home; older Voice/Personal/Herdr launcher/widget action | Opens ordinary Chat; Lite widget offers only New Chat |
| Type, paste images, choose files, send and cancel | Attachments stay visible; streaming, ordinary messages and cancellation work |
| Reopen a chat or restart | Chat history persists; no retired feature returns |
| ACP two turns, tool approval deny/allow | Ordinary ACP remains accessible; correct response and approval behavior |
| Remote files/workspace, normal device pairing | Ordinary remote tools and device list/settings remain available |
| Settings | No Voice, Personal or Herdr Agent dashboard; notification options and device settings remain |
| Local-only relay fixture | Reconnect protocol and frame ordering pass without a real account |
| Existing Full-profile preferences | A separate Full emulator retains original choices and surfaces; returning to Lite does not revive retired pages |
| Real off-LAN Relay (manual, independent test pairing) | On mobile data with Wi-Fi off, stream a reply, disconnect/reconnect and retain history; test locked-screen notification separately |

Do not reuse, alter, or delete an existing production pairing. Test actual
off-LAN Relay and FCM with a separate test pairing you control; the local
emulator/CI fixture does not establish that either works on a real network.
