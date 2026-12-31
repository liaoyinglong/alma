# What actually disappears from a Lite build?

A disabled API, a removed installed file, omitted machine code, and deleted source are different things. The fork retains the upstream source to produce a separate Full rollback build. No installer removes old databases, local skills or device pairings.

| Surface | Physically absent from Lite | Still present and why |
| --- | --- | --- |
| Bundled skills and packaging | 40 excluded skill folders, managed Computer Use MCP entry script (native package), Python TTS resources | Source, plus the general skill loader and 13 retained skills (8 default enabled; 5 opt-in). User/project skills are not edited. |
| Voice and channels | Whisper worker, Discord dependency tree; native package also omits Whisper binaries. Dedicated Go feature registrations are dead-linked in compiled Lite. | The current Node fallback is still a shared bundle, not a physically source-stripped Node build. For example its Discord adapter string remains even when the discord.js package is absent. Attachments, audio history, core notifications and shared workers are intentionally retained. |
| Browser, Computer Use and mobile Relay | The Go linker removes product-only registrations such as OS Computer Use, but retains the shared Chrome Relay registration. The package audit verifies both. | The remote phone screen uses computeruse.Lanes, the capture helper, and IAB transport. Manual preview uses IAB too. The restored Chrome extension and all ChromeRelay tools/CLI are present. Some Computer Use methods still have references from those shared paths; do not delete or claim removal of the entire packages. |
| People, Personal Agent, memory and Herdr | Lite Go omits unreachable registrations; product routes and their startup hooks are gated. | Core thread history, search/data readers, model tool selection, independent MCP client, ACP and mobile transport must survive. Some structs, paths, migrations, Go methods and platform UI code remain compiled; profiling only proves the actual manifest and function differences. |
| Android and native UI | Hidden actions are tested on actual rendered UI. | No Android shrinking claim: this PR compiles the **server** Go payload, not mobile Kotlin or the native desktop UI executable. A Linux result does not establish a signed Windows/macOS installer result. |

## Build and verify

The dedicated `alma_lite` Go build tag makes `liteprofile.Enabled()` a compile-time true; it is selected by both product packagers only for physical Lite output. A normal source/Full binary remains reversible via `ALMA_LITE=0`. A tagged Lite binary does not become Full when a shell exports that variable; use a separate Full package. This is dead-code elimination, **not** deletion of upstream source files. No agent, paired phone, credentials or public feed are necessary to verify it.

The Linux package audit reads the stripped executable's Go function table (`.gopclntab`) for **both** products and records exact Full-only functions in `go-functions.json`. It asserts both removal and retention; a name still used by another feature must not be counted as removed. It does not use arbitrary string absence as proof of function removal. Source imports alone do not establish that code was linked. See also [per-package file evidence](lite-packaging-evidence.md).

### Measured example (Linux x86-64, Go 1.26.0)

In a same-checkout comparison with `-trimpath -ldflags="-s -w -X main.buildVersion=0.4.3204"`, changing only the Lite build tag reduced the stripped server executable from **70,914,210 to 66,080,930 bytes** (4,833,280 fewer). Of 29,837 Full Alma-internal function names, 26,199 remained in Lite. The 3,638 Full-only names include compiler-generated closures/wrappers; they are not 3,638 features or deleted source files. Examples: 972 in `herdr`, 402 in `memories`, 160 in `tts`, 93 in `telegrambridge`, 58 in `chromerelay`, and 54 in `computeruse`. Independent MCP, remote control and manual preview have positive retention checks. Compiler version and platform affect counts, so CI checks named boundaries rather than hard-coding sizes.

## Remaining maintenance choices

1. Split Node fallback compilation from Full using dedicated build output and a checked module graph *before* removing implementations. The desktop packager currently reuses or patches `bin/server.mjs`; the standalone packager consumes the same prebuilt name. A naive switch would risk packaging a stale Full bundle as Lite, or a Lite bundle as Full. Keep separate cache keys/artifacts, exercise both package builders, then test real chat streaming, file attachments, independent MCP, ACP and mobile Relay with local fixtures.
2. Separate native/mobile UI compilation only where controls are not shared with settings/history or manual preview. Check the corresponding platform artifact; desktop Linux bytes are not APK savings.
3. Permanently deleting Full source from the fork is a **different** maintenance choice. Agree on a retained Full comparison branch and rollback policy before removing source or migrations. Until then audit upstream changes at the named product boundaries rather than trying to delete shared directories wholesale.
