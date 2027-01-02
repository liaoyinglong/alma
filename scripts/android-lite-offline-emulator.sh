#!/usr/bin/env bash
# GitHub CI only. Disconnect the disposable virtual device itself before
# installing or starting any app fixture; do not simulate offline state.
set -euo pipefail
: "${RUNNER_TEMP:?GitHub runner temp required}"
[[ "${GITHUB_ACTIONS:-}" == true ]]
[[ $# == 1 && ( "$1" == --isolate || "$1" == --check ) ]]
serial="$(adb devices | tr -d '\r' | awk 'NR > 1 && NF >= 2 {print $1}')"
[[ "$serial" =~ ^emulator-[0-9]+$ ]]
device=(adb -s "$serial")
# sys.boot_completed alone is insufficient: adb can briefly report offline
# during early boot or when adbd intentionally restarts for root/unroot.
# Confirm the *same* disposable debug AVD and stable shell before proceeding.
probe_uid() {
  local props state uid avd pkg
  state=$(timeout 5s "${device[@]}" get-state 2>/dev/null | tr -d '\r') || return 1
  [[ "$state" == device ]] || return 1
  props=$(timeout 5s "${device[@]}" shell getprop 2>/dev/null | tr -d '\r') || return 1
  { grep -Fxq '[ro.kernel.qemu]: [1]' <<< "$props" || grep -Fxq '[ro.boot.qemu]: [1]' <<< "$props"; } || return 1
  grep -Fxq '[sys.boot_completed]: [1]' <<< "$props" || return 1
  grep -Fxq '[ro.debuggable]: [1]' <<< "$props" || return 1
  # Match the AVD name, using its provisioned home for the emulator console.
  if ! grep -Fxq '[ro.boot.qemu.avd_name]: [alma_lite_ci]' <<< "$props"; then
    avd=$(HOME="$RUNNER_TEMP/alma-android-home" timeout 5s "${device[@]}" emu avd name 2>/dev/null | tr -d '\r') || return 1
    [[ "${avd%%$'\n'*}" == alma_lite_ci ]] || return 1
  fi
  pkg=$(timeout 5s "${device[@]}" shell pm path android 2>/dev/null | tr -d '\r') || return 1
  [[ "$pkg" == package:* ]] || return 1
  uid=$(timeout 5s "${device[@]}" shell id -u 2>/dev/null | tr -d '\r') || return 1
  [[ "$uid" == 0 || "$uid" == 2000 ]] || return 1
  printf '%s\n' "$uid"
}
wait_ready() {
  local expected="$1" max_seconds="$2" uid previous="" stable=0
  local deadline=$((SECONDS + max_seconds))
  while (( SECONDS < deadline )); do
    if uid=$(probe_uid) && [[ "$expected" == any || "$uid" == "$expected" ]]; then
      if [[ "$uid" == "$previous" ]]; then ((stable += 1)); else stable=1; previous="$uid"; fi
      if (( stable >= 3 )); then printf '%s\n' "$uid"; return 0; fi
    else
      stable=0
      previous=""
    fi
    sleep 2
  done
  echo "ADB did not stabilize on alma_lite_ci with expected uid $expected" >&2
  adb devices -l >&2
  return 1
}
[[ "$(wait_ready 2000 90)" == 2000 ]]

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
# ADB root and unroot deliberately restart adbd. Their reply may be closed
# while the transport is being re-established. Treat only a verified UID
# change on the same ready AVD as success; retry a bounded number of times
# after transient transport closure, and fail closed on a real denial.
change_adbd() {
  local command="$1" expected="$2" uid reply status
  for ((attempt=1; attempt<=3; attempt++)); do
    uid=$(wait_ready any 60) || return 1
    if [[ "$uid" == "$expected" ]]; then return 0; fi
    status=0
    reply=$(timeout 15s "${device[@]}" "$command" 2>&1) || status=$?
    printf 'ADB %s attempt %d (status %d): %s\n' "$command" "$attempt" "$status" "$reply"
    if [[ "$reply" == *"cannot run as root"* || "$reply" == *"Permission denied"* || "$reply" == *"not debuggable"* ]]; then
      echo "ADB privilege request refused; stopping the offline fixture" >&2
      return 1
    fi
    if (( status != 0 && status != 124 )) && [[ "$reply" != *closed* && "$reply" != *offline* && "$reply" != *"connection reset"* ]]; then
      echo "Unexpected ADB error; stopping the offline fixture" >&2
      return 1
    fi
    # This is a real postcondition check, not accepting a failed command.
    if uid=$(wait_ready "$expected" 60) && [[ "$uid" == "$expected" ]]; then
      return 0
    fi
  done
  echo "ADB $command never reached expected uid $expected" >&2
  return 1
}
restore_shell() {
  change_adbd unroot 2000
}
# Cleanup reconciles a temporarily offline transport before requesting
# unroot, rather than issuing another blind command while adbd restarts.
trap restore_shell EXIT
change_adbd root 0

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
