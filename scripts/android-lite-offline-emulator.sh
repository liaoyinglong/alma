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
  default_network=$("${device[@]}" shell dumpsys connectivity | tr -d '\r' | sed -n 's/^[[:space:]]*Active default network:[[:space:]]*//p') || return 1
  links=$(live_links) || return 1
  [[ "$default_network" == none && -z "$links" ]]
}
wait_offline() {
  for ((i=0; i<30; i++)); do
    if offline; then return 0; fi
    sleep 1
  done
  return 1
}

if [[ "$1" == --isolate ]]; then
  snapshot | tee "$RUNNER_TEMP/alma-android-network-before.txt"
  "${device[@]}" shell cmd connectivity airplane-mode enable
  "${device[@]}" shell svc wifi disable
  if "${device[@]}" shell service check phone | tr -d '\r' | grep -Fxq 'Service phone: found'; then
    "${device[@]}" shell svc data disable
  fi
  # Let Android stop its radios. If a link remains, bring the actual guest
  # NIC down on the freshly provisioned debug AVD. Never operate on an app
  # or real device; no persistent system modifications or test privileges.
  if ! wait_offline; then
    [[ "$("${device[@]}" shell getprop ro.debuggable | tr -d '\r')" == 1 ]]
    links="$(live_links)"
    [[ -n "$links" ]] || { echo "Network still active but no interface could be safely disconnected" >&2; exit 1; }
    "${device[@]}" root
    # Always restore an ordinary shell before the fixture can run.
    unroot() { "${device[@]}" unroot; timeout 60s "${device[@]}" wait-for-device; }
    trap unroot EXIT
    timeout 60s "${device[@]}" wait-for-device
    [[ "$("${device[@]}" shell id -u | tr -d '\r')" == 0 ]]
    while IFS= read -r nic; do
      [[ "$nic" =~ ^[[:alnum:]_.-]+$ && "$nic" != lo && "$nic" != dummy0 ]]
      echo "Disconnecting virtual interface $nic"
      "${device[@]}" shell ip link set dev "$nic" down
    done <<< "$links"
    unroot
    trap - EXIT
    [[ "$("${device[@]}" shell id -u | tr -d '\r')" == 2000 ]]
  fi
fi
[[ "$("${device[@]}" shell settings get global airplane_mode_on | tr -d '\r')" == 1 ]]
if ! wait_offline; then
  snapshot | tee "$RUNNER_TEMP/alma-android-network-failed.txt"
  echo "Guest still has a default network or a live non-local interface" >&2
  exit 1
fi
snapshot | tee "$RUNNER_TEMP/alma-android-network-after.txt"
echo "Offline guest preflight passed (no active default network, no live uplink, ordinary adb shell)"
