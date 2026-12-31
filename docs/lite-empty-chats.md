# D-Alma: empty New Chats

The desktop project and worktree **+** keeps an unused New Chat instead of
creating duplicates. A rapid second click joins the in-flight UI operation.
Once a chat contains a message, an unsent local draft, an attachment, a queued
input, a pin, a rename or another protected state, **+** starts another chat.
The window's New Chat also selects an eligible blank when available; otherwise
it keeps the existing lazy home-composer behavior.

There is no automatic database deletion or migration in the local Lite view.
Non-selected pristine blanks are concealed from normal sidebar lists; select
the existing conversation through the command-palette search for "New Chat"
or navigation history to recover it. The currently selected blank and locally
drafted conversations remain visible. Exact worktree workspace IDs are not
merged into the repository root.

## Shared server contract

- `GET /api/threads?fields=list&blankChatEligibility=1` adds a transient
  `blankChat: true` hint for a row that passes the strict database predicate.
  Normal clients receive the original contract. The predicate is identical in
  the Go route and Node fallback and checks *all* persisted message rows,
  ordinary unchanged title/timestamps, no channel/fork associations,
  no pin/generation/incognito/artifact/tool personalization and only known
  empty bookkeeping metadata. Unknown or modified rows stay visible.
- `POST /api/threads` with ordinary New Chat, `blankChatEligibility: true`
  and an explicit `reuseBlankThreadId` asks to verify that exact ID in the
  resolved workspace. Busy state and every persisted row are rechecked; a
  valid candidate returns HTTP 200 without creating, mutating or broadcasting
  a new thread. An invalid candidate results in ordinary HTTP 201 creation.
  Explicit project run defaults are seeded without disturbing the creation
  timestamp for this opt-in mode.
- The client considers only its selected or personally-created-in-this-window
  eligible blank; it never auto-selects an unknown historical blank. Other
  clients' **unsent local drafts** are not synchronized, and cannot be
  inferred from SQLite. This is intentionally not a global deduplication lock
  spanning independent client windows/devices. Full and older clients'
  existing ordinary POST behavior is unchanged.
- A Lite desktop attached to an updated Full server can request the same
  opt-in contract. Attached to older servers, only known local fresh rows
  can be reused without creating a second chat; unknown rows stay visible.

VS Code and Android retain their existing behavior. In particular the VS Code
webview owns its draft/queue state separately from the extension host; it must
explicitly communicate eligibility before enabling reuse there. No user
account or production server is involved in the fixtures.
