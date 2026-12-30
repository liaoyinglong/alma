# Desktop Lite: Projects and Git worktrees

Open **Projects**. Choose **Import from Herdr** to review the open local Spaces and their worktrees. New candidates are checked by default; **nothing from Herdr is added before Save selection**. Deselect a project or individual linked checkout, or use Select none. Your choices persist and can be changed when reopening the picker. Cancel makes no changes. **Add project** still works with no Herdr installed. The original name and workspace ID of an existing Alma project win.

- **Chats** combines the unrenamed built-in local Default workspace and conversations without a known project in one sidebar group and scope filter. This is only a display grouping: existing workspace IDs, history, actual user-named projects (including a project named Default), renamed default workspaces and remote workspaces are unchanged. The Chats scope starts new chats in the built-in default when it exists; Move to Chats uses the existing remove-from-project action. There is no automatic workspace reassignment. Explicit Archive All acts on the displayed Chats group, excluding chats still busy, just as for other project groups. If the built-in default is absent or renamed, the remaining no-project group still reads Chats.

- Add a **primary Git checkout**. Its live linked checkouts form one repository group. Each branch has its own row; a detached checkout shows the abbreviated commit. A plain folder, a nested subfolder, or a linked checkout added by itself stays an ordinary project.
- Expand the repository, then a branch to see its chats. **+** on a branch creates a chat in that checkout, not the primary. Hover for the full folder path; right-click for the normal project menu. Collapsing the repository keeps the current chat visible. The top **Running** group also lists every actively running chat across projects, including the current one, regardless of collapsed/filtered projects. **Needs you** takes precedence for pending approvals/questions; unread replies are separate. Click a shortcut to open the same chat. Active archived chats remain reachable while running or waiting; idle archived chats stay archived. The group disappears on completion or cancellation and never creates a new thread.
- Import only adds ordinary Alma project records. It does **not** run, change, clean, or delete worktrees. Right-click a repository or checkout → **Archive project (hide from sidebar)**. This is distinct from **Archive All** (which archives *chats*) and Delete. A repository archive hides its entire family on this desktop without editing any chat, workspace ID, trust setting or disk folder. Open **Import from Herdr → Archived in this sidebar → Restore** to show it again. Git discovery cannot restore an explicitly removed checkout; importing a previously removed Herdr folder again requires a deliberate selection. A missing path that was *already saved* is retained so existing chats are not destroyed; remove or archive the old entry yourself. Re-add an intentionally removed path with **Add project**.
- Discovery runs after the initial workspace list, after adding a project, and on a subsequent return to Projects (30-second debounce). No perpetual subscription. No CI, API token, remote host, or Relay pairing required.

**Source boundaries.** Modern Herdr App and Core are separate programs. The saved `herdr-app` Core document's Space `folder` is the starting directory, **not** the directory shown by today's Spaces sidebar. Several Spaces created at home and later `cd`'d to different repositories can have the same stored folder. Treating it as the active folder collapsed them into one home entry.

- When the App window is open, query its local Unix-domain control socket with its own read-only `ls` request (also used on Windows). Use the returned **local Space IDs and display names** to select the corresponding Core layout document. Different Core sessions are not combined; a stale/default/unrelated document cannot stand in for the open window.
- Match the documented local Core endpoint conventions: explicit `HC_SOCKET`/configured socket, inherited `HC_SESSION`, standard endpoints and bounded discovery of other local session sockets. On Windows enumerate only this login's Core pipes, not holder or other-user pipes. A confirmed App match wins if inherited environment points at a different session. With no App window, explicit Core selection is honored, never silently replacing it with legacy; otherwise try the first populated modern Core, then older Herdr.
- For the selected Core only, read `doc.get` and obtain its public identity with `hello`; query `terminal.list` with **`on` set to that very Core's own ID**, so the API does not fan out to connected machines. Decode only local terminal addresses, lifecycle and spawn/foreground `cwd` for matching Spaces. Discard other response fields such as `argv`, status or title; never request terminal text, transcripts, process inspection, remote records or credentials. No metadata is logged or persisted except the proposed project names and folders. Older/unavailable metadata only permits a valid explicit local non-home folder fallback. No shell/terminal is started or controlled.
- Resolve the actual foreground working directory to its own Git checkout using local read-only `git rev-parse --show-toplevel` when needed. If a checkout is not Git, keep its real folder. Preserve only the App Space label (or folder basename if unnamed) and its real local folder. Tabs and panel names are not decoded or shown in Alma; their terminal addresses are read solely to resolve the correct folder. Skip the home directory, drive/root, empty path, nonexisting folders and explicitly remote Spaces. Multiple Spaces at the same exact local folder share one project; different folders with the same label remain separate. Existing archive, manual selection, workspace ID, and worktree grouping rules are unchanged.
- Legacy Herdr uses bounded `workspace.list` and `pane.list` reads (no tab listing) for the equivalent explicit metadata. A legacy space without a configured folder may propose the most frequent valid pane cwd; home/root are never imported. Remote hosts, WSL paths not visible as local Windows folders, network shares, Full mode, web/mobile and remote clients are out of scope.

The protocol and the source of live folder/name resolution were checked against the official [Herdr App layout document](https://github.com/herdrdev/herdr-app/blob/51704c84ae953579165ea68210111b4cdb20f0fd/src/mirror.rs), [sidebar model](https://github.com/herdrdev/herdr-app/blob/51704c84ae953579165ea68210111b4cdb20f0fd/src/model.rs), [App local control protocol](https://github.com/herdrdev/herdr-app/blob/51704c84ae953579165ea68210111b4cdb20f0fd/src/control.rs), [App live folders and `ls`](https://github.com/herdrdev/herdr-app/blob/51704c84ae953579165ea68210111b4cdb20f0fd/src/window.rs), [Core local-list implementation](https://github.com/herdrdev/herdr-core/blob/d9b3e0d5723bb79cbc462d862b191aeb395afccd/crates/herdr-core/src/api.rs) and [Windows endpoint rules](https://github.com/herdrdev/herdr-core/blob/d9b3e0d5723bb79cbc462d862b191aeb395afccd/crates/herdr-core/src/platform/windows.rs), plus Alma's preceding [core-snapshot.ts](../electron/herdr/core-snapshot.ts).

### If a particular Windows installation still differs

Keep the actual Herdr App open. This PowerShell diagnostic only prints its local/remote Space names and stored folder (home prefix abbreviated). It does not print a terminal, command, agent, token or session state. Check paths/names locally and redact private names before sharing even this reduced output; don't send `hc ls` or the full Core document.

```powershell
$view = herdr-app ls | ConvertFrom-Json
$view.spaces | ForEach-Object {
  [pscustomobject]@{
    Name = $_.name
    Folder = if ($_.folder) { ([string]$_.folder).Replace($HOME, '~') } else { '' }
    Local = [string]::IsNullOrEmpty([string]$_.machine)
  }
} | Format-Table -AutoSize
[pscustomobject]@{
  AppHomeOverridden = [bool]$env:HERDR_APP_HOME
  CoreSocketOverridden = [bool]$env:HC_SOCKET
  CoreSessionOverridden = [bool]$env:HC_SESSION
}
```
A stored Home folder with a different displayed Space name is expected in Herdr's schema; it is not proof that a project is at Home. The screenshot-only report did not establish which Core pipe the particular user's running App used. The fixture reproduces the same incorrect collapse and checks the corrected import without touching anyone's real sessions.

**Verify locally:** launch Desktop Lite with a test data directory; open a local directory in Herdr (or add it manually); open **Import from Herdr**, uncheck one candidate and save; check that the unchecked folder stays out, even on restart. Add a linked worktree to a manually selected primary directory and return to Projects. Create a chat on the linked branch and check its project; archive it, restart and check that it stays archived. The automated native-renderer fixture uses synthetic workspace names and exercises both repository and branch collapse; discovery separately tests real disposable Git directories and both Herdr protocol contracts.

Sources: [Herdr workspace API](https://github.com/herdrdev/herdr/blob/master/src/app/api/workspaces.rs), [legacy workspace schema](https://github.com/herdrdev/herdr/blob/master/src/api/schema/workspaces.rs), and this repository’s [Herdr Core protocol](../electron/herdr/core-client.ts) and [layout source](../electron/herdr/core-source.ts).

Reproduce the fixtures from the repository root:

```sh
shots="$(mktemp -d)"
(cd desktop-native && go test ./internal/projectinventory && ALMA_PROJECT_SHOTS="$shots" go test -count=1 ./internal/app -run 'Test(ProjectDiscovery|ProjectWorktreeNativeTree|ProjectPickerAndArchiveNative|SidebarGroupsWorktreeThreadsWithProject)')
```

The PNGs are captured by Alma’s production native view using MyGo’s headless renderer. “Before” is the same fixture before discovery metadata is applied. The tests do not connect to your real Herdr, accounts or agent credentials.
