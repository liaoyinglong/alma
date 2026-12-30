#!/usr/bin/env bash
# New upstream streaming fences. Local deterministic fixtures only; no live
# provider, account, Herdr agent, mobile pairing or network dependency.
set -euo pipefail
cd "$(dirname "$0")/../server-go"
tests='^(TestTrackerStreamsDynamicToolDeltas|TestSteerTurnRejectsOnceSettling|TestEndGoDeletesMarkLocalInsteadOfWedgingOwnerNode|TestThreadDeltaCoalescerPreservesSeqAndOrder|TestThreadDeltaCoalescerTimerFlush|TestThreadDeltaCoalescerNeverReordersFlushBehindCompleted|TestLiteCollaborationHerdrHTTP)$'
for mode in 0 1; do
  echo "=== ALMA_LITE=$mode: upstream streaming/order regressions ==="
  ALMA_LITE="$mode" go test -count=1 -timeout 3m -v ./internal/turns ./internal/mobilerelay ./internal/genreg ./internal/server -run "$tests"
done
