# Sidebar quota for Codex and Antigravity on Windows/macOS

The sidebar quota footer is an existing cross-platform feature under **Settings → General → Features to show → Quota left**. Hover shows the reported cached account/window summary; click opens the card with every discovered window and a Refresh button. When no figure is available, the compact chart icon keeps that card reachable. A loading, unavailable or failed response is not an exhausted quota. The app does not ask providers again merely because the pointer is hovering.

## Where the numbers come from

- Codex: the most recent local Codex session record containing first-party `rate_limits`, or the already supported [Codex app-server `account/rateLimits/read`](https://github.com/openai/codex/blob/main/codex-rs/app-server/README.md) through its installed CLI when a stale record warrants a refresh or the user presses Refresh. A new home may not have any readable quota record yet; the manual refresh does not need one.
- Antigravity: the installed [official `agy usage` command](https://antigravity.google/docs/cli/commands/usage/). Discovery uses the CLI's configured app-data directory (`ANTIGRAVITY_APP_DATA_DIR`, `JETSKI_APP_DATA_DIR`, or `ANTIGRAVITY_GEMINI_DIR` + `antigravity-cli`), defaulting to `~/.gemini/antigravity-cli`. Automatic refresh remains gated on conversation activity; manual refresh is allowed for an initialized CLI data directory. Unknown reset timestamps are left blank instead of discarding valid percentage rows. The official CLI does not provide account quota for API-key auth, and some enterprise/pay-as-you-go accounts have no percent window. We do not invent numbers for those cases.
- These are local agent/account allowances. They are not the chat's context-token meter, nor a guarantee that a different remote/custom ACP process uses the same account. They do not require Herdr to be installed.

## If the footer is blank (PowerShell)

Check the feature setting first. Then inspect only the local endpoint metadata. The default Go server port is 23001; substitute your actual port if changed. This reports provider IDs and window counts without printing account names or email addresses.

```powershell
$q = Invoke-RestMethod 'http://127.0.0.1:23001/api/quotas'
$q.pending
$q.accounts | Select-Object provider,@{Name='Windows';Expression={$_.windows.Count}}
```

If the route is missing, verify the desktop is paired with the expected, rebuilt Go sidecar rather than an older Node-only server. If it returns accounts but no figures appear, the footer may have very little width; the compact icon opens the same panel. If no accounts are returned, use the panel's Refresh button to request new limits through the installed agents, then review whether the corresponding CLI and account are supported. No quota values is distinct from 0% remaining.

To check CLI resolution locally without reading credential files:

```powershell
Get-Command codex,agy -ErrorAction SilentlyContinue | Select-Object Name,CommandType,Source
```

Path values are for your own inspection; do not paste private absolute paths or auth/session files into an issue. Real provider accounts and live usage are needed to validate actual balances; the PR regression fixtures use only local mock responses.
