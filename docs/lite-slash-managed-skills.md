# Lite slash picker: managed exports versus independent skills

A slash row is not necessarily a bundled Alma skill:

- The native Alma skill rows (`/skills:name`) come from `GET /api/skills`
  (with the current workspace path). The native client previously trusted the
  `enabled` flag without a profile/provenance guard. Node's filesystem loader
  also did not recognize Alma's own managed-agent copy marker. For example the
  former Alma Lead installer writes `alma-lead/SKILL.md` into an ACP agent's
  skills folder, with **name: lead**. Old copies could be reimported as
  external user skills even though their bundled versions had been excluded.
- ACP agent commands arrive from the agent's own available-commands protocol.
  The command name may contain a literal `skills:` prefix. They now have an
  **ACP Agent** source badge; the picker and typed dispatch keep them distinct
  from Alma-owned Skill actions. Alma cannot reliably infer file ownership
  from an external agent's command name alone.

The actual Go and Node loaders recognize the upstream
`alma-managed-skill` ownership marker. Lite no longer auto-refreshes external
agent copies or performs the old destructive personal-copy migration; a
retained enabled skill may still be intentionally exported in Settings.
Unchanged legacy duplicates in Alma's personal directory are hidden without
deleting them, with generated body fingerprints covering the physically
omitted bundled files. Each skill keeps its historical fingerprints across
upstream updates, so an unchanged old export cannot become discoverable
merely because the upstream source changed. A customized/user-created copy (including a deliberate
own-copy marker) and unrelated project skills are not suppressed merely for
having the same name. Modifying a managed export while leaving its ownership
marker means it is still managed; make an independent copy or remove the
marker if it is a deliberate personal skill.

The same canonical profile JSON generates the native picker guard, preventing
old bundled entries or stale optional defaults from reviving in completion,
selection or typed slash metadata. Optional entries are installed but not
offerable until a stored enable choice is present. Old persisted excluded
IDs cannot resolve to a Skill. Full/Lite comparison: **52 total Full; 12
installed Lite; 7 offered by default; 5 opt-in**. User-created skills and
ACP-advertised commands add separate counts.

## Check the running version (Windows PowerShell)

In the checkout:

```powershell
git rev-parse --short HEAD
Get-Process alma,alma-server -ErrorAction SilentlyContinue | Select-Object Id,ProcessName,Path
$skills=(Invoke-RestMethod 'http://127.0.0.1:23001/api/skills').skills
$skills | Select-Object name,source,enabled,enabledExplicit,path
```

Use the local server's actual port if different from the default 23001.
Don't paste private paths or unrelated command data into a public report.
The Git revision alone does not prove the same binary/sidecar is running.
Exit the old desktop and background server, rebuild/run the revised checkout,
and restart the independent ACP agent session so it refreshes its commands.

## Existing Alma-managed ACP exports: read-only review and reversible quarantine

In a repository checkout with the new script, close Alma and the external
coding-agent sessions first. From the repo root:

```powershell
# Dry-run: no files moved. Prints only marker-confirmed candidate folders.
pwsh -NoProfile -File .\scripts\quarantine-lite-managed-skills.ps1

# Review each marked excluded folder, then type MOVE individually.
pwsh -NoProfile -File .\scripts\quarantine-lite-managed-skills.ps1 -Apply

# Optional: review ALL marked Alma exports instead, including retained ones.
pwsh -NoProfile -File .\scripts\quarantine-lite-managed-skills.ps1 -AllManaged
```

This is an operator-run script, not an app startup deletion. A marker proves
origin, not the absence of custom edits, so apply asks for each complete
folder and **moves it to a separate quarantine under HOME**, with original
and destination in `manifest.csv`. It never removes an unmarked folder and
skips linked roots/folders/files. Restore a moved folder to its recorded
original location only if the destination is still empty. The script does
not touch personal data or project folders. Unmarked historical duplicates
in Alma's own personal directory are handled by the runtime catalog, not by
this external cleanup. PowerShell execution needs the operator's own Windows
environment; no real system skills were opened or moved during this PR.

Alma's upstream installer exports to Claude's configured dir (default
`.claude/skills`), Codex's configured home (default `.codex/skills`),
`.agents/skills`, `.pi/agent/skills`, `.omp/agent/skills`, and recognizes
existing AGY `.gemini/skills`, `.gemini/config/skills` and
`.gemini/antigravity-cli/skills`. Older ACP Agent command lists may keep
offering their own stale exports until those files are quarantined and the
Agent is restarted. The runtime does **not** globally filter unrelated
Agent commands by name.
