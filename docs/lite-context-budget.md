# Lite context budget: fewer repeated instructions, smaller skill catalog

Compared with the preceding Lite integration revision `ee96c10d`:

- Keep the date interpretation rule in the stable system text. The changing current execution clock rides in a short saved per-turn context. Historical message timestamps contain local time and offset when the sender zone was recorded; otherwise show the recorded instant/offset, explicitly marking sender zone unknown. A timestamp is never evidence of a due date or event. Full retains its original format.
- The built-in harness uses a once-context tagged thread identity on the active conversation path. It reappears when switching to a fork or after the message that introduced it leaves the active context. Do not rewrite historical saved contexts. ACP has separate persistent sessions; its thread identity is in that thread's stable session instruction rather than repeated in dynamic user context. A distinct ACP fork's system text will intentionally differ (correct identity beats cross-thread prefix sharing). Existing ACP system-append/resend/replay behavior remains; these features may still resend instructions on session recovery. 
- No automatic today's cross-thread clue lookup or injection in Lite, even on a fresh turn. Existing historical contexts may still contain earlier injected clues until compaction; do not silently edit old history. Explicit reference lookup/resolve, the time clue index, and message time metadata remain.
- ACP catalog: paths are now grouped by their actual source directory, rendered as a JSON-quoted root plus each exact relative file path. A frontmatter name is not a folder name; differing roots, personal and project copies remain distinguishable. The only full directory is the root, and a repeated root can appear in separate picked/other sections. Keep normal Skill tool discovery for built-in models. ACP workspace guide now describes visible Files/Diffs and requested manual Preview instead of bulk workflow and browser automation instructions.

## Skills

| Default enabled when applicable | Optional, installed but defaults off | Excluded from Lite builtins |
| --- | --- | --- |
| alma-guide, references, system-info, todo, web-fetch, web-search, programmatic-tools (built-in PTC only) | scheduler, tasks, presentations, video-reader, screenshot (platform capability still applies) | The previous 23 plus alchemy, daily-report, lead, music-gen, music-listener, plan-weave, plugin-creator, poppy, reactions, theme-creator, twitter-cli, twitter-media, xiaohongshu-cli, artifact-sidebar, send-file, file-manager, thread-management |

Baseline: 52 Full → 12 installed Lite, 7 default enabled. The later Chrome Relay restoration adds one Lite-only skill (13 installed, 8 default enabled; 7 offered to ACP or native Chat with PTC off), without enabling the old mixed browser skill. The list is shared by the Go/Node scanners and physical resource staging. **Do not delete the underlying features:** manual artifact browser, phone file attachment, ordinary file tools, history / explicit references and shared preview still work.

A missing persisted skill state used to default to enabled; loading those defaults did **not** create database rows in either runtime. Previously seeing 29 enabled in Settings is therefore not evidence of 29 saved enabled flags. With no saved state the five optional skills default off on upgrade too. Existing explicit saved choices (even a state saved during reordering) take precedence; those rows do not distinguish sort-only from explicit toggling, so do not erase them. Independently installed personal/project versions of excluded/optional names keep their own settings.

## Reproduce the comparison

`ALMA_LITE=0 pnpm vitest run electron/lite-context-budget.test.ts`. It explicitly samples Lite in a temporary home and builds the real base prompt, guide, skill selection, model-facing message history and saved contexts. Copy the same test file to the baseline revision to reproduce the before result. Identical seeded input: 20 daily turns with the same one synthetic unrelated time clue each day; no external account/model. Normalize only the checkout root spelling in the system text to `/fixture/alma`. These are UTF-8 bytes of the request assembly object `{system,messages}` and the existing approximate text-token estimator, not raw provider payloads, an actual ACP transport log or billed cache hits. ACP typically sends only the incremental suffix to the external Agent; its harness's independent instructions, schemas and caches are not measured here.

| Request assembly bytes | Prior Lite turn 1 / 2 / 20 | New Lite turn 1 / 2 / 20 |
| --- | ---: | ---: |
| Built-in | 14,043 / 15,312 / 38,124 | 10,611 / 10,884 / 15,819 |
| ACP | 10,547 / 11,816 / 34,628 | 3,810 / 4,083 / 9,018 |
| Built-in estimated text tokens (turn 20) | 9,172 | 3,628 |
| ACP estimated text tokens (turn 20) | 8,316 | 1,947 |
| Built-in exact common prefix (turn 19 → 20, UTF-8 bytes) | 6,996 | 15,542 |
| ACP exact common prefix (turn 19 → 20, UTF-8 bytes) | 958 | 8,741 |

The prior fixture has 20 repeated thread IDs in turn 20, the new one has one. First request excerpt (new):
```
[Context: [Now: 2026-12-11 10:03:04 (UTC+8)]

<thread_identity>Thread ID: fixture-id

PARENT THREAD p</thread_identity>]

[Message sent-at: 2026-12-11 10:03:04 (Asia/Shanghai, UTC+08:00)]
```
Later same-thread requests carry the same previous history bytes; their new message has the short Now/sent-at context, without repeated thread identity. Older format used full weekday/date reminder prose, repeated thread instructions (including a second copy of the ID in an example filename), and a second UTC timestamp plus disclaimer. ACP system text includes its identity and concise preview, with one root declaration for each skill directory.

See the paired Go/Node golden and turn-context tests, real skill catalog/default and optional-state tests, and the existing core regression suite. The measured fixture does not assert provider cache hits or production token costs.
