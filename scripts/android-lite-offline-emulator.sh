#!/usr/bin/env bash
# GitHub CI only. Disconnect the disposable virtual device itself before
# installing or starting any app fixture; do not simulate offline state.
set -euo pipefail
: "${RUNNER_TEMP:?GitHub runner temp required}"
[[ "${GITHUB_ACTIONS:-}" == true ]]
[[ $# == 1 && ( "$1" == --isolate || "$1" == --check ) ]]
serial="$(adb get-serialno)"
[[ "$serial" =~ ^emulator-[0-9]+$ ]]
device=(adb -s "$serial")
[[ "$("${device[@]}" shell getprop ro.kernel.qemu | tr -d '\r')" == 1 || "$("${device[@]}" shell getprop ro.boot.qemu | tr -d '\r')" == 1 ]]
[[ "$("${device[@]}" shell getprop sys.boot_completed | tr -d '\r')" == 1 ]]
[[ "$("${device[@]}" shell id -u | tr -d '\r')" == 2000 ]]

# In Android 15, airplane mode does not tear down every transport (e.g.
# Ethernet). ADB's emulator transport is separate from the guest NICs.
# Only loopback and Android's local dummy sink may remain administratively up.
live_links() {
  "${device[@]}" shell ip -o link show up | tr -d '\r' | awk -F ': ' '{ n=$2; sub(/@.*/, "", n); if (n!="" && n!="lo" && n!="dummy0") print n }'
}
snapshot() {
  "${device[@]}" shell dumpsys connectivity | tr -d '\r' | sed -n '/^[[:space:]]*Active default network:/p'
  "${device[@]}" shell ip -o link show
  "${device[@]}" shell ip -4 route show table all
  "${device[@]}" shell ip -6 route show table all
}
offline() {
  local default_network links
  default_network=$("${device[@]}" shell dumpsys connectivity | tr -d '\r' | sed -n 's/^[[:space:]]*Active default network:[[:space:]]*//p') || return 2
  links=$(live_links) || return 2
  [[ "$default_network" == none && -z "$links" ]]
}
wait_offline() {
  for ((i=0; i<30; i++)); do
    if offline; then return 0; else
      local status=$?
      if (( status == 2 )); then
        echo "Cannot inspect real guest links" >&2
        return 2
      fi
    fi
    sleep 1
  done
  return 1
}

# Android API 35 restricts kernel link/route diagnostics to privileged
# callers. On this fresh debug AVD only, use the documented adb root/unroot
# lifecycle for real netlink reads and, if required, link disconnection.
# Do not grant privileges to the app, change SELinux, or alter the fixtures.
[[ "$("${device[@]}" shell getprop ro.debuggable | tr -d '\r')" == 1 ]]
wait_uid() {
  local expected="$1" uid
  for ((attempt=0; attempt<30; attempt++)); do
    if uid=$(timeout 3s "${device[@]}" shell id -u 2>/dev/null | tr -d '\r') && [[ "$uid" == "$expected" ]]; then
      return 0
    fi
    sleep 1
  done
  echo "ADB daemon did not return with expected uid $expected" >&2
  return 1
}
restore_shell() {
  "${device[@]}" unroot &&
    timeout 60s "${device[@]}" wait-for-device &&
    wait_uid 2000
}
# Register cleanup before the restart, including failure/interruption paths.
trap restore_shell EXIT
"${device[@]}" root
timeout 60s "${device[@]}" wait-for-device
wait_uid 0

if [[ "$1" == --isolate ]]; then
  snapshot | tee "$RUNNER_TEMP/alma-android-network-before.txt"
  "${device[@]}" shell cmd connectivity airplane-mode enable
  "${device[@]}" shell svc wifi disable
  if "${device[@]}" shell service check phone | tr -d '\r' | grep -Fxq 'Service phone: found'; then
    "${device[@]}" shell svc data disable
  fi
  # Let the radios settle. Only physical guest link state is changed, and
  # only on this freshly provisioned emulator.
  if wait_offline; then :; else
    status=$?
    # An access/diagnostic error must fail; it is not evidence of an uplink
    # or evidence that the guest is offline.
    (( status == 1 ))
    links="$(live_links)"
    [[ -n "$links" ]] || { echo "Network still active but no interface could be safely disconnected" >&2; exit 1; }
    while IFS= read -r nic; do
      [[ "$nic" =~ ^[[:alnum:]_.-]+$ && "$nic" != lo && "$nic" != dummy0 ]]
      echo "Disconnecting virtual interface $nic"
      "${device[@]}" shell ip link set dev "$nic" down
    done <<< "$links"
  fi
fi
[[ "$("${device[@]}" shell settings get global airplane_mode_on | tr -d '\r')" == 1 ]]
if ! wait_offline; then
  snapshot | tee "$RUNNER_TEMP/alma-android-network-failed.txt"
  echo "Guest still has a default network or a live non-local interface, or diagnostic failed" >&2
  exit 1
fi
snapshot | tee "$RUNNER_TEMP/alma-android-network-after.txt"

restore_shell
trap - EXIT
# Confirm Android's actual default network is still absent after adbd is
# back in the ordinary unprivileged shell. Existing in-app checks remain.
default_network=$("${device[@]}" shell dumpsys connectivity | tr -d '\r' | sed -n 's/^[[:space:]]*Active default network:[[:space:]]*//p')
[[ "$default_network" == none ]]
[[ "$("${device[@]}" shell settings get global airplane_mode_on | tr -d '\r')" == 1 ]]
[[ "$("${device[@]}" shell id -u | tr -d '\r')" == 2000 ]]
echo "Offline guest preflight passed (no active default network, no live uplink, ordinary adb shell)"
