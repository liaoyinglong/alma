# Dry-run by default. Only moves a marker-confirmed Alma-owned folder after
# a per-folder confirmation. Never deletes, follows a linked root/folder, or
# changes a skill without the operator's explicit selection.
param(
    [switch]$Apply,
    [switch]$AllManaged,
    [string]$PolicyPath = (Join-Path $PSScriptRoot '../server-go/internal/liteprofile/excluded-skills.json')
)
$ErrorActionPreference = 'Stop'
$marker = '<!-- alma-managed-skill: Alma keeps this file up to date. Edit a copy under another name to keep your changes. -->'
$policy = Get-Content -LiteralPath $PolicyPath -Raw -Encoding UTF8 | ConvertFrom-Json
$special = @('alma-send-file','alma-swarm','alma-lead','alma-legion','alma-computer-use')
$claude = if ($env:CLAUDE_CONFIG_DIR) { $env:CLAUDE_CONFIG_DIR } else { Join-Path $HOME '.claude' }
$codex = if ($env:CODEX_HOME) { $env:CODEX_HOME } else { Join-Path $HOME '.codex' }
$roots = @((Join-Path $claude 'skills'),(Join-Path $codex 'skills')) + (@('.agents/skills','.pi/agent/skills','.omp/agent/skills','.gemini/skills','.gemini/config/skills','.gemini/antigravity-cli/skills') | ForEach-Object { Join-Path $HOME $_ })
$backup = Join-Path $HOME ('alma-lite-skill-quarantine-' + (Get-Date -Format 'yyyyMMdd-HHmmss') + '-' + [guid]::NewGuid().ToString('N').Substring(0,8))
$n = 0
foreach ($root in ($roots | Select-Object -Unique)) {
    if (!(Test-Path -LiteralPath $root -PathType Container)) { continue }
    if ((Get-Item -LiteralPath $root -Force).Attributes -band [IO.FileAttributes]::ReparsePoint) {
        Write-Warning "Linked root skipped: $root"; continue
    }
    foreach ($d in (Get-ChildItem -LiteralPath $root -Directory -Force)) {
        if ($d.Attributes -band [IO.FileAttributes]::ReparsePoint) {
            Write-Warning "Linked directory skipped: $($d.FullName)"; continue
        }
        $md = Join-Path $d.FullName 'SKILL.md'
        if (!(Test-Path -LiteralPath $md -PathType Leaf)) { continue }
        if ((Get-Item -LiteralPath $md -Force).Attributes -band [IO.FileAttributes]::ReparsePoint) { continue }
        $body = Get-Content -LiteralPath $md -Raw -Encoding UTF8
        if (!$body -or !$body.Contains($marker)) { continue }
        $name = if ($body -match '(?m)^name:\s*([^\r\n]+)') { $Matches[1].Trim().Trim([char[]]@('"',"'")) } else { '' }
        if (!$AllManaged -and $policy -notcontains $name -and $special -notcontains $d.Name) { continue }
        Write-Host "Managed candidate: $($d.FullName) [name=$name]"
        if (!$Apply) { continue }
        # The marker establishes provenance, not that no user edits exist.
        # Confirm each folder as a whole, including resources/support files.
        if ((Read-Host 'After checking custom edits, type MOVE to quarantine this folder') -cne 'MOVE') { continue }
        if (!(Test-Path -LiteralPath $backup)) {
            New-Item -ItemType Directory -Path $backup -ErrorAction Stop | Out-Null
        }
        $n++
        $dest = Join-Path $backup (('{0:D3}-' -f $n) + $d.Name)
        $manifest = Join-Path $backup 'manifest.csv'
        # Record recovery paths BEFORE the move, then record success.
        [pscustomobject]@{Original=$d.FullName;Quarantine=$dest;Skill=$name;Status='planned'} | Export-Csv -LiteralPath $manifest -Append -NoTypeInformation -Encoding UTF8
        Move-Item -LiteralPath $d.FullName -Destination $dest -ErrorAction Stop
        [pscustomobject]@{Original=$d.FullName;Quarantine=$dest;Skill=$name;Status='moved'} | Export-Csv -LiteralPath $manifest -Append -NoTypeInformation -Encoding UTF8
    }
}
if (!$Apply) { Write-Host 'Dry-run only. Add -Apply to review and quarantine.' }
elseif ($n -gt 0) { Write-Host "Quarantined $n folder(s) into $backup" }
