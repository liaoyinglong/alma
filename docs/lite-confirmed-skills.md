# Confirmed bundled Skill opt-outs

Remove these nine **bundled** entries from the Lite runtime catalog:

`browser`, `relay-setup`, `plan-mode`, `skill-hub`, `skill-search`,
`image-gen`, `google-drive`, `notebook`, `computer-use`.

The previous fourteen opt-outs remain. The measured maximum bundled catalog
at that phase was **52 Full → 29 Lite** (23 exclusions). The subsequent [context budget change](lite-context-budget.md) originally kept 12 installed, with 7 enabled by default. The Chrome Relay restoration adds a separate Lite-only chrome-relay skill (13 installed, 8 enabled by default). A real user can disable more or add
independent skills. This is a count of bundled discovery candidates, not the
number of skills injected into one request.

Filtering is applied before deduplication/priority on both the Go and Node
loaders: an excluded bundled name must not shadow an independently installed
personal, agent or project skill with the same name. Lite does not run the old
personal-folder deletion/migration or rewrite disabled agent skill copies.
Existing files and persisted settings remain untouched. Full mode restores the
original bundled catalog. Native and Android clients use the filtered skill
list; old bundled IDs return not-found or disabled rather than reveal bodies.
The turn builder also discards stale selections and their allowed-tools;
`image-gen`'s always-inject metadata cannot silently re-introduce it.

Verified real Node filesystem scan, same-name personal/project override,
Full/Lite profile cache, actual Skill execute (no body execution) by name and
old ID, and prompt always-inject/allowed-tools. Go's public skill catalog,
explicit/auto stale selection, native prepared Skill invocation and inventory
are also covered. Local fixtures are isolated and use no user data or provider.

The subsequent, separate Browser and Computer Use runtime PRs will disable
their built-in product tools, settings and worker registrations. This PR does
not remove the Android/desktop Relay transport, ordinary WebFetch/WebSearch,
MCP Client, ACP settings, manual preview, or screen/remote control. Excluding
`relay-setup` is **not** excluding Relay. No third-party Cua Driver is installed.

## Next staged roadmap

1. Confirmed Skill exclusions (this PR): remove from catalog, always-inject,
   stale selection, direct use, and avoid shadowing user/project copies.
2. Browser and built-in Computer Use: isolate Browser*/ChromeRelay* automation,
   extension registration/settings/API/host and Computer Use helper/tool
   auto-registration and product UI. Keep generic WebSearch/WebFetch,
   ordinary file/artifact/manual previews, remote screen/Relay, and general
   MCP Client, including user-installed alternatives.
3. Model tool minimization: use a small stable core by default and on-demand
   ToolSearch/Skill for retained optional tools. Do not default-inject widgets
   and charts, Browser/ChromeRelay, Presentation definitions; honor deliberate
   explicit selection of still-supported optional tools. Define Auto/All/No
   Tools clearly. Preserve ACP provider's native agent harness and selected
   external MCP configuration. Compare exact active schema names, counts,
   serialized chars and system prompt on the same controlled input for ordinary
   no-tools Chat, Auto, explicit All/core, no MCP and known synthetic MCP;
   distinguish ACP configured MCP payload and Alma proxy events from native
   external Agent schemas (which Alma cannot count).
4. Repeat [P3 core regressions](lite-core-regressions.md) and compare prompt
   stability and serialized tool sets. Only then physically remove confirmed
   isolated code, stale tests and unneeded dependency/package entries; preserve
   existing records/assets, compatibility boundary, and upstream comparison.
5. Maintain sustainable profile/build/CI and upstream strategy. No autonomous
   merging, publication or deployment.

Additional candidates not explicitly approved are outside this PR. Removal of
the nine bundled skills is not a blanket ban on the user's own skills or
external MCP servers.

After the catalog change, the extended P3 script passed 49 top-level tests per
profile (98 total) with `CGO_ENABLED=0`; the actual loopback E2EE Relay test
still passed. Three focused Vitest files passed 10 tests, including actual
Node Skill loader/tool execution, source precedence and stale prompt handling.
