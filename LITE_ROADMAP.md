# Alma Lite — Roadmap

> Status: reversible isolation for the requested products is implemented across #1–#8, including Android launcher/widget (see [Android acceptance](docs/android-lite-acceptance.md)) and [built-in Memory/Activity](docs/lite-memory-activity.md). PRs may still be stacked or under review. No physical code or user-data deletion yet.
> Upstream baseline: [yetone/alma@509922b](https://github.com/yetone/alma/commit/509922b33ec40ea54340bf62a1941585cfd9c1cb).

## 目标

保留 Alma 最有价值的体验，构建一个个人使用的轻量 Chat 客户端，而非另造一个 Agent 平台。

- 桌面端（MyGo，macOS / Windows / Linux）与 Android；桌面负责执行，手机可以通过 Relay 继续同一会话。
- 内置 Chat 是主入口，继续使用 Alma 原生 Agent Harness，但去除不必要的产品层、工具注册和默认 Prompt 注入。
- 继续支持 ACP 接入外部 Agent（例如 AGY、Codex、Pi，具体依赖可用的 ACP adapter）。复用外部 Harness，不在 Alma 再实现它们的推理循环。
- 用户已有独立的记忆系统；Lite 不需要一套自动陪伴、人格与跨会话长期记忆系统。
- 保留普通对话所需的历史、上下文、上下文压缩、模型和工具配置、权限确认与流式交互。删除 Memory 不等于清空会话历史。

## 产品范围

| 决策 | 功能 | 边界 |
| --- | --- | --- |
| Keep | Desktop、Android、Relay/Remote Access | 保留配对、LAN 直连、异地 Relay、E2EE、重连、会话同步及现有通知 |
| Keep | 普通 Chat、原生 Harness、模型提供商、ACP | 保留流式文本/Thinking/工具结果、附件、取消、会话恢复、模型选择和审批 |
| Keep | 普通会话历史、必要的会话上下文及工作目录 | 不依赖长期自动记忆或专属 Personal Agent；不要删除用户的历史记录 |
| Keep/Review | 基本工具、Skills、Prompt 配置、工具发现 | 保留必要能力与用户主动配置；其他按实际用量逐项设为可选，不默认注入全量工具说明 |
| Remove | Herdr 集成 | 不再提供 Herdr 工作区/终端 Agent 聚合；不要因此删除普通 Chat 的 cwd/文件交互或 ACP |
| Remove | Voice | 语音输入、合成、陪伴相关 UI、服务、模型和打包依赖；不影响文本或图片附件 |
| Remove | Alma MCP Server | 移除 Alma 自身对外提供 MCP Server 的产品入口、路由及相关注入。已确认保留 Alma MCP Client/外部工具连接、ACP MCP 配置；未发现独立的 Alma Chat 对外服务入口，不误删 Computer Use helper 或 ACP tool proxy |
| Remove | Channels | 不再维护聊天渠道机器人、渠道适配器和渠道 Prompt；Android/Relay 不是要删除的 Channels |
| Remove | People、Team、Personal、Personal Agent、Bot Rooms | 移除这些产品人设/协作/房间功能及绑定的工具、上下文、页面、后台任务；不删除账户配对、普通会话或个人配置 |
| Remove | 自动长期 Memory、陪伴/人格注入 | 停止默认检索、生成、写入及注入相关记忆；现有数据先留存，可独立导出/迁移 |
| Review | Boards、Legion、Prompt Apps、定时任务、浏览器及其他内置工具 | 已知不属于 Lite 的核心；逐项审查依赖与实际使用，未确认前不整片删除 |
| No build initially | iOS、官网部署及不需要的发行任务 | 先缩小构建/测试范围，不必从 Git 历史中删掉平台源码 |

## 架构边界

```text
Desktop (MyGo) ───────────────┐
Android ── LAN / E2E Relay ───┼── alma-server (Go + Node sidecar)
                              │    ├── Built-in Chat / minimal harness
                              │    ├── ACP adapter(s)
                              │    └── session ledger / stream / auth / approvals
                              └── shared API contracts
```

- `desktop-native/`、`android-native/` 是 Lite 的客户端。后端在 `server-go/` 与 `electron/`；后者是 Node 服务，不是仍在使用的 Electron renderer。
- 上游正在迁移 Go/Node 逻辑。先找到现有配置、能力注册以及 Go/Node 的分流点，不能只改一份实现或在 UI 里隐藏控件，让后台仍执行。
- `relay-server/` 是独立 [alma-relay](https://github.com/yetone/alma-relay) 的部署和版本配置。首轮不更换 Relay、协议、配对、加密、鉴权、Firebase 项目或 App identity；不部署新服务。
- `shared/` 和持久化 schema 是兼容边界。先做到功能不注册、不运行、不注入；清理内部实现后，再审阅是否有必要做可逆数据迁移。
- 安全/审批、授权隔离、取消、错误处理和同步属于核心基础设施，不是可删的 Prompt 冗余。

## Prompt 精简原则

源码参考：[turnprep/head.go](server-go/internal/turnprep/head.go)、[turnprompt/guide.go](server-go/internal/turnprompt/guide.go)、[turns/systemtail.go](server-go/internal/turns/systemtail.go)、[ACP sysprompt.go](server-go/ai/acp/sysprompt.go)。

先记录内置 Harness 与 ACP 两条路径的基线，然后按真实功能注册裁剪，而不是把最终字符串截断。

1. 将禁用模块的 tool/schema、能力描述、guidance、自动检索和后台触发一起关闭。避免模型被告知使用不存在的工具。
2. 拆分 stable system prompt、dynamic context、once-only blocks，分别测量长度和实际 token 用量；维持稳定前缀与正常 History/compact，避免每轮变化造成缓存失效。
3. 内置 Harness 保持用户设定的 provider 和基本通用 Chat 功能。ACP 仅在 Agent 支持的原生 append 通道传入必要指引，保持同一 native session 的复用，不把完整历史重复注入。
4. 不删除用户显式写的 Prompt、项目指导、必要的 permission/security instructions。外部 Agent 的原生系统 Prompt 与工具定义不能以 Alma 注入量来推断。
5. 比较相同模型、相同配置、相同无害输入下的 full vs lite：系统内容字符数/估算 tokens、实际输入与 cache-read tokens（可得时）、注册和实际暴露的工具数量、请求首响应时间。记录改动前后数据，而不是预先承诺一个节省比例。

## 实施顺序

- [x] P0 — 创建同步后的独立 lite 分支，记录范围和维护约定。
- [ ] P1 — 建立基线：明确保留路径、模块依赖清单、Go/Node 对应实现、工具与 Prompt 注入清单；先保证原始内置 Chat、ACP、Android Relay 的可复现测试。每一个保留功能都要有验证方式。
- [x] P2 — 已实现明确范围的 runtime/UI/API/profile 隔离：Voice、外部 Channels、People/Team/Personal/Bot Rooms、Herdr agent dashboard、内置长期 Memory 与 Activity recorder，保留普通 Chat、ACP、MCP Client、Relay 和 shared transport。Android launcher/widget 与旧 intent 回退同时接入；真实设备和 off-LAN Relay 仍未验收。未改数据库 schema 或生产 Relay。上游暂未发现独立 Alma Chat outbound MCP 服务；不把内部工具代理误删。
- [x] P3 — 本地合成基线与回归门槛：双 profile 已覆盖内置/ACP 流式与工具、审批/取消、历史/附件/恢复、真实 localhost pinned Relay HTTP/SSE/WS/二进制、账号签名校验与 E2EE/reconnect；记录 Prompt/已发现 skills/显式 tools 数量。真实 Agent/provider tokens/cache、物理 Android 异网 Relay/FCM 仍需独立用户验收。详见 [P3 回归与实测](docs/lite-core-regressions.md)。
- [ ] P4 — 按依赖图真正删除已隔离的冗余代码、测试、构建项和依赖。清理文档和多语言入口。保留旧数据兼容或明确迁移/导出方案；不把数据删除当作代码精简。
- [ ] P5 — 维护可持续性：为 Lite 保留必要范围的构建/测试门槛，按固定上游版本同步。仅在明确请求时发布 Lite 安装包或升级 Relay。

## 后续分阶段精简（按已明确选择）

- 独立 PR：额外九个确认不使用的 bundled Skill，隔离前置去重、自动/always-inject、旧 ID 与 associated allowed-tools。Full 52 → Lite 29；保留同名 personal/project Skill。详见 [明确 Skill 选择和后续 Roadmap](docs/lite-confirmed-skills.md)。
- 独立 PR：停用 Alma Browser/ChromeRelay automation 和 Browser Extension，以及内置 Computer Use 自动 helper/注册、UI 与产品路由。保留通用 WebFetch/WebSearch、正常文件/artifact 手动预览、Remote screen、Android/Relay 和外部 MCP Client。
- 独立 PR：精简真实模型工具定义（不是只精简 Skill）。默认小核心、保留工具按需发现，显式仍支持的工具可选择。测量 Plain Chat、Auto、All/core、无 MCP 和合成 MCP 的实际 schema 名称/数量/序列化字符；ACP 不替代 Agent 自己的工具，核实 ACP MCP 交接和代理事件。工具与系统 Prompt 稳定前缀优先。
- 复跑核心回归、差异审计后才按依赖图删除已确认冗余代码/依赖/打包入口，严禁把数据删除作为精简。
- 最终收敛 Lite CI/build、兼容边界与上游同步策略；不自动发版。

## 验收

### Desktop 与 Agent
- 相同的可复现 fixture：发送、增量响应（文本/Thinking/tool）、附件、权限拒绝/允许、取消、会话恢复；内置与 ACP 分开验证。使用明确的隔离数据目录，实际 Agent/API 登录另行验证。
- 确保 disabled module 没有工具声明、默认提示、后台调用或错误入口，而非只在菜单里消失。
- 运行受影响的 `pnpm typecheck`、`pnpm exec vitest run`、`cd server-go && go test ./...`、`cd desktop-native && go test ./...`、`cd android-native && ./gradlew :app:testDebugUnitTest` 并构建 Desktop/Android。分开标记构建、fixture 和真实用户交互证据。

### Android → Desktop（关键）
- 复用现有 `scripts/relay-e2e.mjs`、`scripts/relay-e2e-crypto.mjs`、`scripts/relay-auth-e2e.mjs`（按对应运行环境）测试 HTTP、SSE、WS、二进制、鉴权、E2EE。
- 使用独立测试配对和数据目录；同一配对连接第二台 Desktop 可能抢占原配对，不能用生产配对测试。
- 手机关闭 Wi-Fi，通过手机数据或另一网络连接（排除 LAN/VPN 直连）。手机打开已有线程 → 发送 → Desktop 执行并显示 → 手机实时收到增量 → 断开/重连后仍能恢复。配对与实际 Relay 路径都要验证；同 Wi-Fi 截图不算 Relay 证据。
- 锁屏后的 Android push 单独验证（FCM 配置、App identity、通知权限）；流式 Chat 成功不等于 push 成功。
- 每一阶段涉及 UI 的验收提供实际截图或短视频，标明版本/平台及是 fixture 还是真实运行；禁止截图带出个人会话和凭证。

## 分支与上游维护

- `main` 只追踪 `upstream/main`，不放 Lite 定制。同步前记录旧/新 HEAD 并检查是否能快进；divergence 不 force-push。
- `lite` 为长生命周期 fork 开发分支，新的功能修改/删除以针对 lite 的小 PR 交付。
- 优先隔离与验证，再删除。尽量保留 API 形状和共享契约，减少每次 upstream merge 的冲突面。新增独立模块或功能开关优于在每个 UI/后端文件散落条件。
- 从已知上游 revision 分批同步，在临时分支检查冲突和完整核心链路后再更新 lite。遇到 Go/Node 迁移、Relay 协议升级、客户端 schema 变化优先验证兼容。
- 不自动合并、不自动发布、不自动修改原有用户数据、生产服务或其他平台。

## 下一步决策

内置 Memory、Activity recorder 已隔离；独立 Boards/Legion/Lead 等仍属于 Review 范围，不能把其代码删减当作已授权。P3 本地回归已建立；依赖清理须保留核心能力并持续运行该门槛。Leon 已确认保留 MCP Client（含 ACP 配置）；当前树未找到独立的 Alma Chat 对外 MCP 服务，不将 Computer Use 的内部 helper 或 ACP tool proxy 当成这个产品。真实手机异网 Relay 和锁屏推送仍需独立测试。

### Computer Use: gate the product, keep screen transport
- Lite does not auto-register the bundled macOS Computer Use MCP. A previously saved stdio entry pointing at Alma's launcher stays on disk but is not started, reconnected or passed to an ACP agent. An independent MCP named `computer-use` is not filtered by name.
- Automation routes and the desktop Computer Use settings tab are unavailable. This is **not** a claim that the macOS helper is physically removed: manual desktop sharing and open-url use shared driver code. No permissions, approvals, history or saved MCP config are erased.
- Verification: isolated stdio MCP echo and saved config byte comparison, local/remote ACP config serialization, Go and Express route gates. Real macOS accessibility and real-phone pairing are not exercised. Browser/Chrome extension, model-facing schemas and final packaging remain separate work.

### Browser: gate automation, not ordinary browsing-dependent infrastructure
- No bundled Browser*/ChromeRelay* tools in Lite discovery or the Go/Node built-in catalog. The extension bootstrap, websocket, token, actions, guide and browser-specific control APIs are unavailable. The desktop settings tab and desktop/Android extension-install guide stay hidden, including on old chat messages.
- Manual artifact/file preview, preview navigation/reload, generic WebFetch/WebSearch, screen sharing and paired desktop access are separate. Existing stored tool output can still be rendered. This is not a sandbox against commands a user explicitly runs.
- This phase gates product entry points. See a separate packaging phase for physical resource and dependency inventories; leave the shared browser engine intact.

### Model-facing schema budget
Compare [actual request fixtures in both profiles](docs/lite-tool-wire.md), including plain, Auto, PTC, explicit picker, mock MCP and discoverable optional tools. This is independent from removal from the distribution archive.

### P4a — actual staged resource filtering
- Both standalone and native builds can now omit 23 confirmed built-in skills, the packaged Chrome extension and TTS resources. Desktop additionally skips building/staging the managed Computer Use MCP launcher. The native shared screen helper, general browser engine, third-party MCP, retained skills and historical data are not deleted.
- See `desktop-native/PACKAGING.md` for a full/lite artifact comparison and rollback procedure. Build choice is independent of the runtime gate; scoped resource savings are not an installer-size estimate.
- Next: audit dedicated Voice workers/native modules, channels and memory dependencies before dropping any shared component. Keep the fork's eventual update channel separate from upstream.

### P4b — dedicated runtime dependency inputs
- Standalone and desktop Lite no longer install the Discord SDK or stage the compiled Whisper worker. Native desktop additionally omits Whisper's JavaScript loader and platform-specific CPU/GPU runtime packages. The Full build still loads and checks its binding.
- No claim that all Channel/Voice implementation is gone from server.mjs: the paths above are artifact boundaries. Shared `ws`, screen JPEG, file/text, embedding and presentation infrastructure stay. Both package audit jobs verify omissions on real distributions; no inference of a byte saving from dev node_modules.

### P5 — maintenance and safe local rollout
- `docs/lite-maintainer.md`: branch roles, safe upstream replay, package selection and rollback, Full/Lite and Android acceptance gates.
- Lite desktop and standalone packages use manual updates only; inherited upstream Full feeds/cached versions must not replace them. The package audit has read-only repository permissions and never publishes. Existing release automation is unchanged; do not dispatch it or push release tags for these review builds. No release, pairing or deployment.
- A future signed update channel, actual real-phone pairing and platform-specific size measurements are **not** implemented or implied by Linux evidence.

### 上下文预算
- [时间、thread identity、ACP skill 目录、preview 与默认技能精简](docs/lite-context-budget.md)，保留原文、手动跨线程引用、历史附件及 mobile Relay。

### Chrome extension restoration
- Restore the existing Chrome Relay hub, token/extension-origin bootstrap, browser tab groups and desktop/phone guide, 13 ChromeRelay tools and `alma browser` in Lite. Install/connection remains an explicit user action in Settings → Browser extension.
- The Lite-only `chrome-relay` skill replaces the previously excluded mixed browser skill for the restored surface, without re-enabling In-App Browser automation, PinchTab or OS Computer Use. Full keeps the original browser skill. All existing Full/Lite packaging and origin/authentication checks remain.

### Crystallization (结晶)

Lite omits the Crystal dock, settings, timeline record bundles and Crystal/bundle reference discovery. Its server does not run passive name extraction, seed matching or semantic scans after a turn. Normal snippets, references, chat history and thread briefs remain available. No existing crystal, bundle, settings or project pin is removed from the shared database. Switching back to Full restores access; attaching a Lite client to an independently running Full server does not change that server’s background behavior.
