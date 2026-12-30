# Desktop Lite: Projects and Git worktrees

Open **Projects**. A local Herdr.app Space with a configured directory can appear without opening a Herdr panel or manually picking the directory. **Add project** still works with no Herdr installed. The original name and workspace ID of an existing Alma project win.

- Add a **primary Git checkout**. Its live linked checkouts form one repository group. Each branch has its own row; a detached checkout shows the abbreviated commit. A plain folder, a nested subfolder, or a linked checkout added by itself stays an ordinary project.
- Expand the repository, then a branch to see its chats. **+** on a branch creates a chat in that checkout, not the primary. Hover for the full folder path; right-click for the normal project menu. Collapsing the repository keeps the active chat visible.
- Import only adds ordinary Alma project records. It does **not** run, change, clean, or delete worktrees. Archived and explicitly removed projects are not deliberately reimported. A missing path that was *already saved* is retained so existing chats are not destroyed; remove or archive the old entry yourself. Re-add an intentionally removed path with **Add project**.
- Discovery runs after the initial workspace list, after adding a project, and on a subsequent return to Projects (30-second debounce). No perpetual subscription. No CI, API token, remote host, or Relay pairing required.

**Source boundaries.** Modern Herdr.app: local Herdr Core JSON-RPC `doc.get` for the `herdr-app` layout only. Legacy Herdr: local `workspace.list`, with `folder` or `worktree.checkout_path/repo_root`. No terminal contents, transcripts, process inspection, sessions launched or workspace commands. Metadata-less spaces are skipped rather than guessing from a terminal. The selected Core session or standard `herdr-app`/`default` endpoints work; use `HC_SOCKET` or `HC_SESSION` for a non-standard installation (`HERDR_SOCKET_PATH`/`HERDR_SESSION` for legacy). Explicitly remote Spaces, network shares, Full mode, web/mobile and remote clients are out of scope. With no running Herdr, manually selected projects still discover their Git family. Two independent clones of the same remote are never grouped just because they share a URL.

**Verify locally:** launch Desktop Lite with a test data directory; open a local directory in Herdr (or add it manually); add a linked worktree to the same repo; return to Projects. Create a chat on the linked branch and check its project; archive it, restart and check that it stays archived. The automated native-renderer fixture uses synthetic workspace names and exercises both repository and branch collapse; discovery separately tests real disposable Git directories and both Herdr protocol contracts.

Sources: [Herdr workspace API](https://github.com/herdrdev/herdr/blob/master/src/app/api/workspaces.rs), [legacy workspace schema](https://github.com/herdrdev/herdr/blob/master/src/api/schema/workspaces.rs), and this repository’s [Herdr Core protocol](../electron/herdr/core-client.ts) and [layout source](../electron/herdr/core-source.ts).

Reproduce the fixtures from the repository root:

```sh
shots="$(mktemp -d)"
(cd desktop-native && go test ./internal/projectinventory && ALMA_PROJECT_SHOTS="$shots" go test -count=1 ./internal/app -run 'Test(ProjectDiscovery|ProjectWorktreeNativeTree|SidebarGroupsWorktreeThreadsWithProject)')
```

The three PNGs are captured by Alma’s production native view using MyGo’s headless renderer. “Before” is the same fixture before discovery metadata is applied. The tests do not connect to your real Herdr, accounts or agent credentials.
