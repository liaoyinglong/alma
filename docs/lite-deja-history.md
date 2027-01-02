# Search D-Alma conversations in Deja

**Settings → General → Deja history search** (设置 → 通用 → Deja 对话历史). Two independent actions, both off until you choose one:

| Control | What it does |
| --- | --- |
| **Import history** | Copies eligible, completed conversations from the local Alma database into your local Deja search index. It does **not** turn on future sync. Repeat to check for additional eligible records. |
| **Sync new turns** | Starts at the current completion record. The D-Alma server checks for new completed turns about every ten seconds, even after you close the Desktop window. It does **not** silently import old conversations. Disable to stop future sync. |

Install the [Deja CLI](https://github.com/vshulcz/deja-vu#install) on the **same computer and OS user account as the D-Alma server**. No Deja fork, Agent skill, MCP setup, manual export or background AI model is required. The service uses `deja` (Windows: `deja.exe`) on its own PATH; on macOS/Linux it also recognizes the upstream installer's `~/.local/bin/deja`, and on macOS the standard Homebrew bin locations. If it isn't found, install it yourself, restart the server if you changed its environment, then check again.

Use your matching [local D-Alma shared Lite server](../README.md#install-beside-alma-use-one-shared-server). Connecting to the original Alma server does not add this feature or start a second server. Only the local D-Alma Desktop can manage the integration; Android, VS Code, browser/Relay and SSH-connected hosts can't enable it. Once explicitly enabled, eligible native turns saved to that same server can come from any client.

**Example:** finish an ordinary native turn in a local worktree, click **Import history**, then run `deja search "a distinctive phrase you used" --all`. Results are indexed with harness `alma`, original thread ID, original message timestamp and workspace path; Deja may display the project with an `imported:` prefix. This makes history *searchable*. It does not resume an Alma chat in another Agent or automatically send history to a model.

## Scope and privacy

- Only visible user and final assistant text on the selected conversation branch. No system instructions, thoughts, credentials recognized by Alma's redactor, raw tool arguments/results, attachment bodies, or full model request logs. Redaction is best effort; don't import ordinary chats containing text you don't want searchable.
- Incognito, ACP, background/private agent or channel turns and remote/archived workspaces are skipped. A local chat with no workspace has its own project scope; a missing workspace is not treated as local.
- Per-turn provider evidence matters: changing a thread from Codex (ACP) to a native model does not relabel its older turns. Automatic sync follows committed per-turn usage records; the Go native runner also queues successfully saved replies from models that returned no usage. Only IDs are queued; eligibility and text are rechecked before import. Manual history import also recognizes saved responses with a successfully completed native chat trace even without usage. Where neither establishes provenance, the answer isn't imported.
- Every batch goes through Deja's own local `sync import` with offline mode. Its local exclusion/redaction/forget policy still applies. **Submitted** counts text records offered to the CLI, **skipped** counts ineligible candidates. Neither is a count of newly searchable results. Retrying the same unchanged records is safe.
- This is a **separate, one-way search copy**, not a mirror. Edits/regenerations may add versions; editing, archiving or deleting a conversation, or turning sync off, does not erase earlier copies. To remove an imported session use Deja's own `forget` controls. D-Alma never triggers a deletion or changes Deja's privacy settings.
- The server puts at most one page in a private temporary JSONL batch, removes it on success/failure and cleans up abandoned batches on restart. No permanent export files, no direct writes to Deja's index, no changes to the shared Alma schema, no downloads or external sync. As for any CLI integration, OS-level protection of your user account and both applications' directories remains important.
- Failed pages keep their durable checkpoint. **Retry** resumes; the prior page may be submitted again but Deja deduplicates it. After a database restore changes the completion cursor, automatic sync pauses rather than sending an unexpected backlog.
