# Tool schemas actually sent by the Lite chat runner

This captures the HTTP `tools` field received by a loopback OpenAI-compatible SSE fixture. The runner, adapter, built-in definitions and active-set functions are production code. The selected inputs, MCP echo definition and model replies are controlled; this is not a live-provider tokenizer or a count for ACP agents. Characters are Unicode code points in the serialized field (0 means omitted).

| Selection | Full count / chars | Lite count / chars |
|---|---:|---:|
| plain | 0 / 0 | 0 / 0 |
| auto | 6 / 7587 | 2 / 3206 |
| auto-skill | 10 / 11916 | 6 / 7535 |
| auto-ptc | 9 / 29596 | 2 / 3206 |
| auto-mcp | 7 / 7748 | 3 / 3367 |
| all | 19 / 34399 | 15 / 30018 |
| core | 16 / 15866 | 12 / 11485 |
| chosen-optional | 7 / 8712 | 4 / 5188 |

## Names on the wire (in transmitted order)

**plain**
- Full: (none)
- Lite: (none)

**auto**
- Full: ToolSearch,widgetReadme,widgetRenderer,pieChart,barChart,AskUserQuestion
- Lite: ToolSearch,AskUserQuestion

**auto-skill**
- Full: Bash,BashOutput,KillShell,Skill,ToolSearch,widgetReadme,widgetRenderer,pieChart,barChart,AskUserQuestion
- Lite: Bash,BashOutput,KillShell,Skill,ToolSearch,AskUserQuestion

**auto-ptc**
- Full: Task,TaskOutput,ToolSearch,widgetReadme,widgetRenderer,pieChart,barChart,AskUserQuestion,run_script
- Lite: ToolSearch,AskUserQuestion

**auto-mcp**
- Full: ToolSearch,widgetReadme,widgetRenderer,pieChart,barChart,AskUserQuestion,fixture__echo
- Lite: ToolSearch,AskUserQuestion,fixture__echo

**all**
- Full: Bash,BashOutput,KillShell,Read,Write,Edit,Glob,Grep,Task,TaskOutput,Skill,WebSearch,WebFetch,widgetReadme,widgetRenderer,pieChart,barChart,SlashCommand,AskUserQuestion
- Lite: Bash,BashOutput,KillShell,Read,Write,Edit,Glob,Grep,Task,TaskOutput,Skill,WebSearch,WebFetch,SlashCommand,AskUserQuestion

**core**
- Full: Bash,BashOutput,KillShell,Read,Write,Edit,Glob,Grep,Skill,WebSearch,WebFetch,widgetReadme,widgetRenderer,pieChart,barChart,AskUserQuestion
- Lite: Bash,BashOutput,KillShell,Read,Write,Edit,Glob,Grep,Skill,WebSearch,WebFetch,AskUserQuestion

**chosen-optional**
- Full: widgetReadme,widgetRenderer,pieChart,barChart,AskUserQuestion,PresentationCreate,fixture__echo
- Lite: pieChart,AskUserQuestion,PresentationCreate,fixture__echo

## Scope and usage

- `plain`: normal chat with tools off. `auto`: no inferred tools or skills. `auto-skill`: a skill needs Bash and Skill; shell output/cancel companions are kept. `auto-ptc`: the runtime makes the programmatic executor available; Lite waits for discovery. `auto-mcp`: a selected, synthetic one-tool MCP. The All row uses the existing picker definition, not the whole registry. Runtime permissions, approval and explicitly cleared selections remain authoritative.
- Auto keeps two idle tools: ToolSearch and AskUserQuestion. In Lite an exact built-in name (like `Read` or an enabled `run_script`) and small task families (`chart`, `widget`, `slides`, `files`, `图表`, `幻灯片`) can be resolved offline without another model call. Other searches follow the existing tool-model flow. Explicit pieChart, presentation and independent MCP tools still work. Auto adds activated tools to subsequent steps/turns; it does not rebuild a new random prefix on each message. Provider cache hit rate has not been measured.
- ACP is a separate transport. Alma passes selected MCP server configurations; the external agent owns its schema and prompt. These numbers do not measure Codex, Claude Code or another ACP agent.
- Reproduce: `cd server-go && go test -count=1 -v ./internal/turns -run "^(TestLiteToolWire|TestLiteToolDiscoveryOffline|TestRunToolSearchActivation)$"`.
