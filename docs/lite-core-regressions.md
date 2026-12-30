# P3: isolated core regression gate

This is a controlled, repeatable difference check of Full and Lite at the same
revision. The real Go Runner and ACP adapter do not contact a model provider or
an external Agent; their fixtures exercise the actual streaming/session
implementations with a loopback SSE fixture or an in-process fake ACP peer.
The Relay integration starts the repository's pinned alma-relay v1.10.0 Node
server locally with its own ephemeral signing secret and temporary home,
against the actual Go mobile Relay client and a synthetic HTTP/WebSocket
backend. No existing account, token, pairing, saved secrets or real device is
used. It does not deploy Relay.

## Run (macOS/Linux shell)

From the checkout, install the locked local test dependency, then run both
profiles. Node 20+ and the Go version specified in server-go/go.mod are needed.

```sh
npm --prefix relay-server ci --ignore-scripts --no-audit --no-fund
bash scripts/lite-core-regressions.sh
```

CI runs the same command and publishes its complete log for review.
The opt-in Relay integration fails if its pinned local dependency is missing,
rather than skipping and calling the transport green.

| Capability | Evidence |
| --- | --- |
| Built-in native Agent | Real Runner + local mock model SSE: text streaming, tool call, steering/cancel, live stream sequencing and finalize behavior |
| History and compact | Actual SQLite fixture checks history/active path, preserved outputs, mid-turn compaction and subsequent-turn reconstruction |
| Attachments | Local fixture bytes, file materialization, chunked upload and Go turn attachment preparation |
| ACP | Real ACP driver + in-process peer: incremental text/Reasoning/tool results, two prompts reusing one native session, approve/cancel, session append/reap/resume and scoped permission grants |
| Approvals | Actual local permission dispatcher tests deny/allow and grants recovered after reopening |
| Relay wire behavior | Mock relay checks registration, protocol 1/2 HTTP forwarding, frame flow/ACK, tunnel, normal close/reconnect, phone proof and E2EE frames |
| **Actual pinned Relay server** | valid signed registration succeeds, absent/expired/wrong-secret tokens refused; ordinary HTTP, SSE arrives incrementally before later chunk, 3 MiB binary echo integrity, text/binary WebSocket echo; E2E pairing rejects plaintext, completes a real cryptographic handshake and obtains the same synthetic response after closing and reconnecting desktop/phone |
| Disabled products | Explicit Full/Lite profile, saved memory/recorder preference and route gates; no automatic retrieval/extraction; user/project skills remain available |

The integration tests use only synthetic data, newly generated random secrets
and 127.0.0.1. They do not rely on or modify real account state. Model output
is scripted, so they validate transport/render-data semantics, not model
quality or real token billing.

## Measured same-input differences

The prompt assembler's four existing fixtures give these sizes for the base
system prompt plus dynamic context (UTF-16 code units, **not token counts**).
They deliberately enable many optional upstream facts, and are not a
prediction for every real account.

| Fixture | Full | Lite |
| --- | ---: | ---: |
| macOS built-in with persona/optional context | 35,092 | 8,414 |
| macOS ACP | 2,183 | 2,094 |
| Windows plain chat | 1,316 | 1,043 |
| Windows Git Bash built-in | 32,677 | 5,568 |

The actual bundled inventory through the native discovery gate is 52 candidates
in Full and 38 in Lite under an all-candidates-enabled fixture: 14 already
disabled products. This is the discovery maximum, not the skill context for
every turn. The shared built-in tool catalog is **55 in both modes**; an explicit
ordinary core tool fixture reaches **16 model-active definitions in both
modes**. Generic file/shell/chat/approval/web tools and their companions remain
intact. Future reductions should be measured on the same fixture rather than
inventing an input-token saving. First-response latency, actual provider input
and cache-read tokens are not established by these tests; they require an
independent test provider.

## What remains manual

The Android debug build/native UI checks are a separate CI job. A physical phone
using cellular or another network, actual off-LAN Relay reconnect, lock-screen
FCM delivery, and a real configured ACP Agent/provider still require a separate
isolated test setup. Follow [Android acceptance](android-lite-acceptance.md).
Neither same-network tests nor this actual localhost Relay prove public-network
reachability or push. Do not use an existing production pairing for acceptance.

Local full-script run: 47 top-level tests per profile, 94 total, across 12 Go
packages, with `CGO_ENABLED=0`; both modes passed, including the real pinned Relay
test. CI repeats rather than relying on this report.
