# Magpie 全量功能清单

这份清单记录上游基线。mini-magpie 的当前功能和支持平台见 [项目说明](../README.zh-CN.md)。

基线为本地 `oss-magpie` 的 `main` 提交 `1ee91da9373be41c27a3f20067f019f7851dee97`，提交日期为 2026-11-21。清单覆盖客户端、网关、管理与部署、扩展和仓库内的配套站点。编号可用于后续逐项决定 mini-magpie 的取舍。

清单按源码注册表、实际入口和参考文档核对。Provider 目录采用源码中的预设 ID。地区、套餐和同一厂商的独立接入各按实际注册方式列出。官网供给、第三方插件和上游实时模型目录会随时间变化，文中记录当前提交的定义和获取方式。

## 功能索引

| 功能 | 功能 |
| --- | --- |
| [01 运行入口与应用界面](#01-运行入口与应用界面) | [11 局域网、远程实例、网关权限与管理](#11-局域网远程实例网关权限与管理) |
| [02 Agent 接入、模型切换与方案](#02-agent-接入模型切换与方案) | [12 插件系统](#12-插件系统) |
| [03 Provider 配置与凭据管理](#03-provider-配置与凭据管理) | [13 资料库、项目资源与 MCP／技能路由器](#13-资料库项目资源与-mcp技能路由器) |
| [04 内置 Provider 厂商与接入目录](#04-内置-provider-厂商与接入目录) | [14 跨 Agent 共享记忆](#14-跨-agent-共享记忆) |
| [05 订阅账号与迁移](#05-订阅账号与迁移) | [15 用量、账单、额度与通知](#15-用量账单额度与通知) |
| [06 模型目录与单模型设置](#06-模型目录与单模型设置) | [16 路由观测、请求上下文与会话历史](#16-路由观测请求上下文与会话历史) |
| [07 本地网关、协议转换与兼容客户端](#07-本地网关协议转换与兼容客户端) | [17 隐私、脱敏与遥测控制](#17-隐私脱敏与遥测控制) |
| [08 路由组、账号选择与请求恢复](#08-路由组账号选择与请求恢复) | [18 本地备份、还原、数据迁移与同步](#18-本地备份还原数据迁移与同步) |
| [09 联网搜索、网页读取与浏览器](#09-联网搜索网页读取与浏览器) | [19 安装部署、运行设置与运维](#19-安装部署运行设置与运维) |
| [10 图像、视频、语音、向量与工具入口](#10-图像视频语音向量与工具入口) | [20 官网、发布和目录的配套服务](#20-官网发布和目录的配套服务) |

## 01 运行入口与应用界面

- **01.01 桌面窗口**。macOS、Windows、Linux 的桌面应用使用系统 WebView。`magpie`、`magpie app`、`magpie gui` 打开主窗口和托盘，重复启动交给运行中的实例。支持置顶，恢复上次页面及窗口的位置、尺寸和最大化状态。macOS 的 Dock 图标可常显、随窗口显示或隐藏。主窗口可进入 Agents、Sessions、Library、Providers、Routing、Routing groups、Gateway、Usage、Masking、Plugins 和 Settings。 [应用外壳设计][src-gui] [命令入口][src-cli]
- **01.02 菜单栏与快速面板**。托盘单击可选主窗口或快速面板，支持录制系统级快捷键。`magpie tray` 仅启动托盘，`magpie panel` 切换快速面板。面板可切换 Agent 模型和方案、切换支持的订阅账号及查看额度和用量。托盘菜单可开窗、暂停或恢复网关、查看版本、更新、重启和退出。菜单栏可选额度指标、窗口、刷新周期、图标、百分比、花费及消耗节奏。 [应用外壳设计][src-gui] [保存的设置][src-settings-api]
- **01.03 TUI**。`magpie tui` 提供终端界面的 Agent 和模型操作、方案、Provider、路由组、用量、会话和资料库，支持数字键切页、搜索选择、保存和管理方案。启动需有可配置的受支持 Agent。系统已有网关时复用，独立启动时可在运行期间提供网关。 [TUI 启动][src-tui-run] [TUI 源码][src-tui]
- **01.04 Web 界面**。`magpie web` 默认监听 `127.0.0.1:3430`，支持指定地址、局域网、HTTPS、固定登录密钥、反代地址和是否自动开浏览器。可复用服务或桌面已开放的管理页，也可配合现有网关运行并在其退出后接管。`magpie serve --web` 可在网关进程提供管理页面。Web 网关模式可选自动、开启或关闭，自动时由 `--gateway` 或未检测到本机 Agent 触发。网关模式隐藏 Agents，保留 Sessions 和 Library。Sessions 与用量的会话页显示经此网关的会话。 [Web 命令][src-web-cli] [网关模式实现][src-gateway-mode]
- **01.05 命令行**。单二进制支持直接读写 Agent 配置，管理方案、Provider、模型、账号、路由、用量、插件、资料库、网关、设置及数据。全局帮助、子命令帮助、版本号、开源许可，以及部分查询的 JSON 或 CSV 输出。各操作在其所属章节列出。 [命令入口][src-cli] [参考手册][src-reference]
- **01.06 外观与可访问性**。主题可浅色、深色或跟随系统，支持自定义强调色、背景图、界面字体、等宽字体、界面缩放、色觉辅助、减少动效和加载动画开关。语言可跟随系统，或选英语、简体中文、繁体中文、日语、德语。托盘有图标选项。Linux 的 Omarchy 集成可跟随其主题，支持栏上图标。 [应用外壳设计][src-gui] [保存的设置][src-settings-api]
- **01.07 自定义导航与手机界面**。宽窗使用分组侧栏，窄窗使用顶部标签，可手动切换布局、调侧栏宽度、重排或隐藏页面。手机 Web 使用底部标签与「更多」菜单，可添加到主屏幕。 [窗口导航][src-desktop-nav] [手机标签栏][src-phone-tabs]

## 02 Agent 接入、模型切换与方案

### 02.01 接入与配置生命周期

- **02.01.01 发现与管理**。扫描安装位置、配置文件和应用版本，显示已安装或已配置的 Agent，支持重新扫描、排序、隐藏、打开应用与打开配置位置。`magpie agents` 列出支持项，`magpie ls` 列出检测到的配置。 [Agent 注册表][src-agent-registry] [Agent 设计][src-agent]
- **02.01.02 连接和选模型**。从模型、Provider 和路由组的可搜索目录选择，也可选 Agent 自有模型。连接时按该 Agent 的格式填写网关、凭据、适用的运行字段和模型元数据。可逐字段查看、设置和恢复默认。支持已有网关路径、自定义配置目录及多种安装方式。 [Agent 设计][src-agent] [命令入口][src-cli]
- **02.01.03 最小写入和恢复**。按适配应用 JSON、JSONC、TOML、YAML、环境变量、SQLite 或本地 RPC 等方式，保存相关原值并记录 Magpie 写过的字段。支持预览断开差异、断开并恢复、接纳外部修改、重应用连接，以及退出时恢复下次启动时重连。 [Agent 设计][src-agent]
- **02.01.04 状态校正**。检查配置漂移、网关地址变化、应用仍在使用旧目录、模型下架及启动参数或环境覆盖。同步模型列表和元数据，支持重新接线、模型回置、适用桌面应用重启及运行会话的兼容处理。 [Agent 设计][src-agent]
- **02.01.05 选择器管理**。按 Agent 设置可见 Provider、模型家族、路由组和具体模型，隐藏其原生直连模型，调整展示顺序，可切到「只显示我选的」以控制新发布模型是否自动进入选择器。适用 Agent 同步其原生 `/model` 或应用模型菜单。可按 Agent 覆盖上下文窗口。 [Agent 设计][src-agent] [模型目录参考][src-reference]
- **02.01.06 进程身份与通用接入**。通过专属 Key、路径、会话标头和 User-Agent 识别请求。可配置任意能填 OpenAI、Anthropic 或 Gemini 兼容 Base URL 的客户端。日志中还能识别 magpie、curl、PI-Desktop、FlowDown、Bob、DimCode、Kimi Code Desktop、Raft 和内部 Memory 请求。 [Agent 注册表][src-agent-registry] [通用客户端参考][src-reference]
- **02.01.07 第三方 Agent 安装和更新**。读取本机版本、检查可用版本、展示安装命令，按原有安装渠道更新，支持批量更新，并按产品区分仅展示版本和支持原地更新的入口。版本管理表包含 Claude Code、Codex、Gemini CLI、DevEco Code、OpenCode、Grok Build、Pi、omp、Copilot CLI、Crush、Cline、DeepSeek Harness、CodeBuddy、Goose、Cursor CLI、AtomCode、Open Code Review、Snow CLI、MothX、PenguinHarness、OmO、mu。 [CLI 版本登记表][src-cli-update]

### 02.02 Agent 专项设置

- **02.02.01 Claude Code**。主模型及 Opus、Sonnet、Haiku、Fable 档位，推理强度、子代理模型和推理强度、Auto Mode、UltraCode、Review、权限模式、状态栏、署名开关、主对话及子代理缓存 TTL、长对话压缩和备用模型。接入网关时可沿用 Claude 自身登录并做账号回退，也可安装 `claude-magpie` 启动器，用独立配置启动一个走网关的 Claude Code。 [Agent 设计][src-agent] [Claude Code 适配][src-claude-agent]
- **02.02.02 Claude Desktop 与 Claude Science**。Desktop 把模型目录和档位交给第三方网关模式，供 Code、Cowork 和子代理使用，macOS 可装独立的 Claude Magpie.app。Science 管理本机或 WSL 的守护进程、网关环境、重启和恢复。 [Agent 设计][src-agent]
- **02.02.03 Codex**。CLI、IDE 扩展及桌面应用的模型目录兼容，主模型、推理、子代理、记忆及压缩模型，后台压缩与阈值、Auto Review、Fast 和 Ultra 档位。支持保留 Codex 自身登录的接入、自有 Responses Provider、账号耗尽接管、切换后的线程续接和 app-server 重启，按 Codex 自身模型与提示词目录补充元数据。 [Agent 设计][src-agent] [Codex 适配][src-codex-agent]
- **02.02.04 其他多角色、应用及启动选项**。OpenCode 系支持主模型及小模型，Crush 支持大／小模型，Reasonix 支持 Executor 与 Planner，Aside 支持账号、主模型、推理、多角色和生图模型，omp 支持多角色槽位及 Advisor 的复核、等待、继续策略。支持环境变量及启动命令型客户端，并有应用内置目录、ACP、BYOK 与深链接入口。 [Agent 设计][src-agent] [Agent 注册表][src-agent-registry]
- **02.02.05 连接变体**。动态列出 omp 命名方案、QwenPaw 工作区 Agent、Hermes 命名方案及多个 Claude Code 配置目录，各自接入、设值和断开。Antigravity CLI `agy` 可由 `@magpie-community/agent-agy` 接管，并在插件停用或卸载时回到内置接入。 [Agent 注册表][src-agent-registry] [Agent 插件接管][src-agent-mover]
- **02.02.06 第三方客户端遥测**。可按 Agent 关闭其自身遥测，或一键关闭所有支持项并应用到后来检测到的客户端。支持 Claude Code、Codex、Gemini CLI、Qwen Code、Crush、Kimi Code、Goose、Pi、Cline CLI，恢复时按 Magpie 保存的修改记录处理。 [Agent 设计][src-agent]

### 02.03 方案（Profiles）

- **02.03.01 保存、应用和查看**。将各 Agent 的模型、适用角色字段和各自模型短名单存成一个命名方案，可一键切换、识别当前方案、重命名或删除。支持桌面、托盘、TUI 和 CLI，并随备份与同步转移。 [方案实现][src-profile] [参考手册][src-reference]

### 02.04 本机内置 Agent 目录（93 项）

按 `onMachineAll` 的固定注册顺序编号。各应用所需版本、重启条件和配置路径可查实现及参考手册。 [Agent 注册表][src-agent-registry] [Agent 配置矩阵][src-agent-matrix]

| 编号 | Agent | ID | 接入能力 |
| --- | --- | --- | --- |
| 02.04.01 | Claude Code | `claude` | 网关、模型与档位、子代理、启动器 |
| 02.04.02 | Claude Desktop | `claude-desktop` | 第三方网关、Code 与 Cowork、独立启动器 |
| 02.04.03 | Claude Science | `claude-science` | 守护进程经网关启动和恢复 |
| 02.04.04 | Codex | `codex` | CLI、编辑器和桌面应用，Responses、模型与推理目录 |
| 02.04.05 | Gemini CLI | `gemini` | 认证模式、模型和网关环境 |
| 02.04.06 | Antigravity CLI | `agy` | 启动参数、环境、模型和推理档位 |
| 02.04.07 | Dim（alpha） | `dim` | 内置 Magpie Provider 和 dima 启动回退 |
| 02.04.08 | Antigravity 桌面 | `antigravity` | 应用网关、模型目录与启动模型 |
| 02.04.09 | OpenCode | `opencode` | OpenCode 1/2 模型目录、主／小模型和变体 |
| 02.04.10 | OpenChamber | `openchamber` | 复用 OpenCode 的 Provider，单独配置主／小模型 |
| 02.04.11 | MiMo Code | `mimocode` | 主／小模型 |
| 02.04.12 | DevEco Code | `deveco` | 主／小模型、独立请求身份 |
| 02.04.13 | Pi | `pi` | 模型目录、协议和推理档位 |
| 02.04.14 | StepCode | `stepcode` | 模型与目录 |
| 02.04.15 | MothX | `mothx` | 模型与推理强度 |
| 02.04.16 | PenguinHarness | `penguin` | 项目级 Responses Provider 与默认模型 |
| 02.04.17 | Aside | `aside` | 账号、主模型、推理、角色及生图模型 |
| 02.04.18 | OmO | `omo` | Pi 系配置和模型目录 |
| 02.04.19 | Prime Agent | `prime-agent` | 模型、推理、独立请求身份 |
| 02.04.20 | mu | `mu` | CLI 与桌面共用的模型与推理 |
| 02.04.21 | Goose | `goose` | 自定义模型与推理 |
| 02.04.22 | Cursor CLI | `cursor` | CLI 模型 |
| 02.04.23 | Cursor Private Inference | `cursor-local` | 本机推理运行时的网关环境与专用目录 |
| 02.04.24 | Zed | `zed` | OpenAI 兼容 Provider 与模型菜单 |
| 02.04.25 | VS Code Chat | `vscode` | Custom Endpoint 模型目录、默认模型及用户方案 |
| 02.04.26 | VS Code Insiders | `vscode-insiders` | 独立 Chat 目录和请求身份 |
| 02.04.27 | VSCodium Chat | `vscodium` | Chat 目录、默认模型和 OpenAI Compatible 兼容 |
| 02.04.28 | Zoo Code | `zoo-code` | VS Code 扩展配置导入与模型切换 |
| 02.04.29 | Copilot（JetBrains） | `copilot-jetbrains` | Copilot Chat 的 BYOK 目录，兼容共用配置的客户端 |
| 02.04.30 | JetBrains Air | `air` | 通过 OpenCode ACP 提供模型和路由组 |
| 02.04.31 | Air（JetBrains IDEs） | `air-ide` | IDE 插件的 ACP 入口，可注册 WSL 版本 |
| 02.04.32 | Copilot CLI | `copilot` | 模型与推理 |
| 02.04.33 | Crush | `crush` | 大／小模型与推理 |
| 02.04.34 | DeepSeek Harness | `dsh` | CLI／桌面模型、推理、网关搜索 |
| 02.04.35 | DS Bot | `ds-bot` | 新 Bot 的默认模型，可使用网关搜索 |
| 02.04.36 | Reasonix Studio／CLI | `reasonix` | Executor、Planner、模型和推理 |
| 02.04.37 | Command Code | `commandcode` | 模型与 Provider 接入 |
| 02.04.38 | fx | `fx` | 本机 Provider、模型与启动 |
| 02.04.39 | oh-my-pi | `omp` | 主模型、多角色、Advisor 和命名配置 |
| 02.04.40 | Devin | `devin` | 自定义模型接入 |
| 02.04.41 | Hermes Agent | `hermes` | 模型、Provider 和命名配置 |
| 02.04.42 | Mister Morph | `morph` | Responses 模型和推理 |
| 02.04.43 | Kimi Code | `kimi` | 自定义 Provider 与 `/model` |
| 02.04.44 | Qwen Code | `qwen` | 模型、认证模式和环境配置 |
| 02.04.45 | Muse Code | `muse` | 网关模型目录 |
| 02.04.46 | Empryo | `empryo` | Provider 及默认模型 |
| 02.04.47 | nanobot | `nanobot` | 默认 Provider、模型和上下文窗口 |
| 02.04.48 | miniQ | `miniq` | Chat Provider、模型及守护进程设置 |
| 02.04.49 | Paimon | `paimon` | LiteLLM Provider、模型和压缩窗口 |
| 02.04.50 | Ante | `ante` | 本机 Provider、模型目录及默认值 |
| 02.04.51 | AstrBot | `astrbot` | Provider、模型目录和默认聊天模型 |
| 02.04.52 | QwenPaw | `qwenpaw` | 可用工作区的自定义 Provider、模型和推理 |
| 02.04.53 | OpenClaw | `openclaw` | Provider、模型目录、默认模型和模型策略 |
| 02.04.54 | jcode | `jcode` | 兼容 Provider、模型目录和默认值 |
| 02.04.55 | Mistral Vibe | `vibe` | 自定义 Provider、模型和推理配置 |
| 02.04.56 | MiniMax Code | `minimax-code` | 自定义 Provider 与模型菜单 |
| 02.04.57 | Droid | `droid` | Factory CLI 的 BYOK 模型 |
| 02.04.58 | Cline CLI | `cline` | 兼容 Provider、模型和推理 |
| 02.04.59 | Qoder | `qoder` | 国际版 BYOK 模型和推理 |
| 02.04.60 | Qoder CN | `qoder-cn` | 中国版 BYOK 模型和推理 |
| 02.04.61 | Grok Build | `grok` | 模型、推理及上下文窗口 |
| 02.04.62 | Kigi | `kigi` | Grok Build 分支的模型和推理 |
| 02.04.63 | Grok App | `grok-app` | 自定义账号通道、模型和推理 |
| 02.04.64 | ZCode | `zcode` | Provider 与模型菜单 |
| 02.04.65 | WorkBuddy | `workbuddy` | Provider 与模型菜单 |
| 02.04.66 | WorkBuddy AI | `workbuddy-ai` | 国际版的 Provider 与模型菜单 |
| 02.04.67 | CodeBuddy | `codebuddy` | CLI 模型与 IDE 模型目录 |
| 02.04.68 | Pencil | `pencil` | 设计应用的自定义模型 Provider |
| 02.04.69 | Paseo | `paseo` | Claude Code 路线的自定义 Provider 与模型 |
| 02.04.70 | OpenPencil | `openpencil` | 聊天 Agent 的自定义 Provider 和模型 |
| 02.04.71 | OpenBot | `openbot` | 应用专属路径的本机 Provider |
| 02.04.72 | Craft Agents | `craft-agents` | PI 兼容的连接及默认模型 |
| 02.04.73 | Obsidian | `obsidian` | 对已发现资料库的 Copilot 插件提供模型和默认值 |
| 02.04.74 | Tuanjie Cowork | `tuanjie-cowork` | 自定义 Provider 与聊天模型 |
| 02.04.75 | NewMax | `newmax` | 向本地 SQLite 设置写入模型 Provider |
| 02.04.76 | LiveAgent | `liveagent` | Chat、Responses 和 Messages 三个原生模型通道 |
| 02.04.77 | Raycast | `raycast` | Raycast AI Custom Providers |
| 02.04.78 | Kiro Crew | `kirocrew` | 选择 ACP harness，并配套连接其执行 Agent |
| 02.04.79 | T3 Code | `t3code` | Claude Code 和 Codex 两种 Provider 实例 |
| 02.04.80 | OpenMausBot | `openmausbot` | Claude 网关引擎、独立配置和模型目录 |
| 02.04.81 | Avibe | `avibe` | 通过运行时控制接口登记模型源 |
| 02.04.82 | Kun | `kun` | 通过运行时管理接口登记连接与默认模型 |
| 02.04.83 | Nowledge Mem | `nowledge-mem` | 调用本地接口切换其 Provider 和模型 |
| 02.04.84 | OpenHanako | `hanako` | 应用主 Agent 的模型和目录 |
| 02.04.85 | AtomCode | `atomcode` | Provider 账号、模型目录和推理 |
| 02.04.86 | Open Code Review | `open-code-review` | `ocr` 的自定义 Provider 和默认模型 |
| 02.04.87 | Snow CLI | `snow` | 模型方案，支持交给 Snow App 同步 |
| 02.04.88 | Alma | `alma` | 本地 API 导入 Provider，默认对话与生图模型 |
| 02.04.89 | Shelley | `shelley` | 本地 Socket 的模型目录、默认模型和推理 |
| 02.04.90 | Cindy | `cindy` | 通过深链接将网关作为自定义 Provider 交给应用 |
| 02.04.91 | AionUi | `aionui` | 深链接打开添加模型表单并检测已有连接 |
| 02.04.92 | Cherry Studio | `cherrystudio` | 深链接导入 Provider 与模型 |
| 02.04.93 | Lody | `lody` | 深链接导入本机 Claude、Codex、Pi、DSH、Kimi Code、Grok 和 Bub Provider |

### 02.05 WSL 接入

- **02.05.01 发行版扫描和配置**。Windows 可分别检测运行中的 WSL 发行版，保留上次检测结果，处理 NAT、镜像网络和配置目录符号链接。可全局关闭 WSL 扫描。支持独立 Agent 配置、会话来源和适用 CLI 版本更新。宿主的 Codex 可连接符合条件的 WSL Codex。 [Agent 设计][src-agent] [WSL 注册表][src-wsl]
- **02.05.02 WSL 固定适配（42 项）**。Claude Science、Codex、Pi、OmO、Prime Agent、mu、StepCode、Claude Code、OpenCode、MiMo Code、Kimi Code、Qwen Code、omp、Crush、Hermes、Mister Morph、Grok Build、Kigi、Droid、fx、Command Code、MiniMax Code、DeepSeek Harness、Empryo、nanobot、Paimon、miniQ、Ante、Muse Code、Qoder、Qoder CN、CodeBuddy、Cline、AtomCode、Open Code Review、Snow、Gemini CLI、Antigravity CLI、Goose、MothX、PenguinHarness、Reasonix。另有 Agent 插件的 WSL 声明、Copilot 登录读取和 Antigravity 桌面会话读取。 [WSL 注册表][src-wsl] [Agent 设计][src-agent]

## 03 Provider 配置与凭据管理

- **03.01 添加和编辑**。通过固定预设、动态合作伙伴、局域网／本地服务、远程 Magpie、订阅或插件添加。自定义 Provider 按协议填写一个或多个 Base URL，也可以粘贴完整请求 URL 或 cURL 命令提取地址、API、Key、模型和标头。允许手动添加模型。 [Provider 设计][src-providers] [Provider CLI][src-provider-cli]
- **03.02 管理和展示**。保存、复制、重命名及修改 ID、排序、启用／禁用、隐藏、删除、标记本机专用，编辑图标、官网、取 Key 链接及模型家族。可查看使用该 Provider 的 Agent 和路由组。修改 ID 时迁移旧引用，并保留用量归属。 [Provider 设计][src-providers] [Provider CLI][src-provider-cli]
- **03.03 测试、识别和刷新**。测试连通性、Key、指定模型及各端点协议，探测支持的 API 和本地服务，读取／刷新模型列表，可指定列表 URL、禁用自动拉取、定时刷新和用 glob／正则纳入新增模型。 [Provider 设计][src-providers] [Provider CLI][src-provider-cli]
- **03.04 第三方导入**。扫描 Alma、Antigravity CLI、CC Switch、Claude Code 和 Codex，OpenCode 的认证文件在用户进入导入时读取。兼容 CC Switch 的旧 JSON 与 SQLite，覆盖其 Claude Code、Claude Desktop、Codex、Gemini CLI、OpenCode、OpenClaw、Pi 和 Hermes 类型的条目。可预览、筛选、识别重复，逐项新增、重命名、替换或追加到现有 Provider，同配置的多个 Key 可合并。支持 CC Switch 分享链接和入站 `magpie://import`。桌面打开导入确认页，终端可用 `magpie import`。 [导入注册表][src-import-apps] [导入交互][src-import-preview] [导入命令][src-provider-cli]
- **03.05 多 API Key**。添加、批量粘贴、复制／导出、替换、命名、排序、开关、移除，按 Key 设置协议、套餐／地区、可用模型、权重、独立代理、并发和预算／余额，Provider 可对每个 Key／账号施加 RPM 上限。替换可保留绑定，按来源归并同一通道的重复条目。支持自定义鉴权头、预设授权格式与本机或内网无 Key 服务。 [Provider 设计][src-providers] [Provider CLI][src-provider-cli]
- **03.06 上游请求选项**。根据 Provider 设置发送标头、允许透传的客户端／回复标头、User-Agent、额外 JSON 字段、TLS 客户端证书、代理、域名解析覆盖、HTTP 和 Responses WebSocket 偏好、等待／超时、原生压缩、搜索能力、请求图片限额及文件上传方式。标头和额外字段可引用会话、线程及子代理 ID。 [Provider 设计][src-providers] [Provider CLI][src-provider-cli]
- **03.07 计费与余额配置**。选择套餐或按量计费、测算或填写余额，设置自定义余额接口与 JSON 取值路径，按 Provider、Key 或时段设倍率、按上游分组读费率，配置能查看额度所需的供应商辅助凭据。费用、余额和限额见第 15 节。 [Provider 设计][src-providers]
- **03.08 云鉴权**。Azure OpenAI 使用用户资源和部署名、资源 Key。Vertex AI 支持 Google Cloud 项目、位置、应用默认凭据、服务账号文件、身份模拟（impersonation）和 Express Mode API Key，覆盖 Gemini、Vertex Claude 和发布商模型。Amazon Bedrock runtime 与 Mantle 使用 Bedrock API Key、各自地域和模型 ID。 [Provider 设计][src-providers] [Vertex AI 参考][src-reference]
- **03.09 上游兼容策略**。迁移已有模型 ID、地区和端点。处理第三方 Messages 的鉴权头选择、GLM Coding Plan 套餐识别和错误映射、OpenCode Go／Zen 免费模型及免费池、各厂商列表修整、请求体与错误透传等。 [Provider 设计][src-providers] [网关设计][src-routing]

## 04 内置 Provider 厂商与接入目录

固定预设表共有 **69 项**，表中另列出预设内的 **65 个地区和套餐选项**。固定预设包括 37 个厂商产品、20 个中转或聚合服务、6 个决策专用服务、5 个本地服务和 1 个远程 Magpie。代码的原始类型计数为 `vendor` 41、`relay` 22、`local` 5、`remote` 1。决策专用条目中有 4 个 `vendor` 和 2 个 `relay`。桌面实际显示可能随动态合作伙伴和订阅迁移状态变化。 [固定预设表][src-presets] [预设读取入口][src-presets-read]

### 04.01 厂商产品预设（37 项）

| 编号 | 厂商或产品 | 预设 ID | 地区、套餐或接入细节 |
| --- | --- | --- | --- |
| 04.01.01 | Anthropic | `anthropic` | Messages API，支持工作区标头 |
| 04.01.02 | OpenAI | `openai` | 官方 API，Chat 与 Responses |
| 04.01.03 | Google Gemini | `google` | Gemini Developer API，Google AI Studio Key |
| 04.01.04 | Google Vertex AI | `google-vertex` | Google Cloud 项目与位置，Gemini、Claude、合作发布商模型，支持 Google 凭据及 Express Mode |
| 04.01.05 | DeepSeek | `deepseek` | Chat、Responses、Anthropic 兼容接口 |
| 04.01.06 | xAI | `xai` | 官方 API，Chat、Responses、Messages，另有搜索与媒体能力 |
| 04.01.07 | Kimi | `moonshot` | 国际版 API |
| 04.01.08 | Kimi（中国） | `moonshot-cn` | 中国版 API |
| 04.01.09 | Kimi Code | `kimi-code` | 国际版会员 API |
| 04.01.10 | Kimi Code（中国） | `kimi-code-cn` | 中国版会员 API |
| 04.01.11 | 智谱 GLM | `zhipu` | 按量 `api`、Coding Plan `coding`，Key 可分套餐 |
| 04.01.12 | Z.ai | `zai` | 按量 `api`、Coding Plan `coding`，Key 可分套餐 |
| 04.01.13 | MiniMax | `minimax` | 国际版 API |
| 04.01.14 | MiniMax（中国） | `minimax-cn` | 中国版 API |
| 04.01.15 | 阶跃星辰 StepFun | `stepfun` | 国际版 Step Plan `plan`、按量 `api` |
| 04.01.16 | 阶跃星辰 StepFun（中国） | `stepfun-cn` | 中国版 Step Plan `plan`、按量 `api` |
| 04.01.17 | 小米 MiMo | `xiaomi` | Token Plan 中国 `plan-cn`、新加坡 `plan-sgp`、欧洲 `plan-ams`，以及按量 `api` |
| 04.01.18 | 美团 LongCat | `longcat` | LongCat API，Chat、Responses、Messages |
| 04.01.19 | 百度千帆 | `baidu-qianfan` | Token Plan 个人 `personal`、企业 `team`、按量 `api` |
| 04.01.20 | 腾讯云 TokenHub | `tencent-cloud` | 中国 Token Plan `plan`（个人版及企业版），中国按量 `cn`，国际按量 `intl`，国际企业套餐 `enterprise-intl` |
| 04.01.21 | 华为云 MaaS | `huaweicloud` | 西南-贵阳一，Token Plan `plan`、按量 `api` |
| 04.01.22 | 火山方舟 Volcengine Ark | `volcengine` | Coding Plan `coding`、Agent Plan `agent`、按量 `api`，套餐的向量、图片和视频能力各自登记 |
| 04.01.23 | 通义千问 Qwen | `qwen` | 国际 DashScope API |
| 04.01.24 | 通义千问 Qwen（中国） | `qwen-cn` | 中国 DashScope API |
| 04.01.25 | Qwen Token Plan | `qwen-token-plan` | 通义千问 AI 开放平台套餐，含文本、图像、视频、语音 |
| 04.01.26 | 阿里云百炼 Token Plan | `bailian-token-plan` | 中国百炼套餐，含文本、图像、视频、语音及 System One 决策 |
| 04.01.27 | Alibaba Cloud Token Plan | `alibaba-token-plan` | 国际 Model Studio 新加坡套餐 |
| 04.01.28 | Qwen Cloud Token Plan | `qwencloud-token-plan` | Qwen Cloud 新加坡套餐，含额外图像模型 |
| 04.01.29 | Qwen Cloud | `qwencloud` | 按量地区 `ap-southeast-1`、`us-east-1`、`eu-central-1`、`ap-northeast-1`、`cn-hongkong`、`cn-beijing` |
| 04.01.30 | Mistral | `mistral` | 官方 API |
| 04.01.31 | Voyage AI | `voyage` | Embeddings 与 Rerank 模型目录 |
| 04.01.32 | Groq | `groq` | 云推理，Chat 与 Responses |
| 04.01.33 | Amazon Bedrock runtime | `bedrock` | `us-east-1`、`us-east-2`、`us-west-2`、`eu-central-1`、`eu-west-1`、`eu-west-3`、`ap-northeast-1`、`ap-southeast-1`、`ap-southeast-2`、`ap-south-1` |
| 04.01.34 | Amazon Bedrock Mantle | `bedrock-mantle` | `us-east-1`、`us-east-2`、`us-west-2`、`eu-central-1`、`eu-central-2`、`eu-north-1`、`eu-south-1`、`eu-west-1`、`eu-west-2`、`ap-northeast-1`、`ap-northeast-2`、`ap-south-1`、`ap-southeast-1`、`ap-southeast-2`、`ap-southeast-3`、`ap-southeast-4`、`sa-east-1` |
| 04.01.35 | Azure OpenAI | `azure` | 用户自己的资源域名、Key 和部署名 |
| 04.01.36 | Ollama Cloud | `ollama-cloud` | Ollama 云模型、API Key、决策模型 |
| 04.01.37 | Nous Portal | `nous` | Nous Research 的 Hermes 与第三方模型 |

### 04.02 中转、聚合和模型计划预设（20 项）

| 编号 | 产品 | 预设 ID | 变体或说明 |
| --- | --- | --- | --- |
| 04.02.01 | OpenRouter | `openrouter` | 聊天、多厂商模型、免费池、System One 决策 |
| 04.02.02 | Vercel AI Gateway | `vercel` | Chat、Responses、Messages |
| 04.02.03 | GMI Cloud | `gmicloud` | Chat 兼容 |
| 04.02.04 | OpenCode Go | `opencode-go` | 编程模型计划，支持多协议端点 |
| 04.02.05 | ClinePass | `clinepass` | 编程模型计划，专属 `cline-pass/` 模型目录 |
| 04.02.06 | OpenCode Zen | `opencode-zen` | 免费模型支持无 Key，另有 System One 决策模型 |
| 04.02.07 | Kilo Gateway | `kilo` | Kilo 的 OpenRouter 兼容入口，免费模型支持无 Key |
| 04.02.08 | Command Code | `commandcode` | Provider API Key，按模型选择 Chat、Responses 或 Messages |
| 04.02.09 | Together AI | `together` | 兼容 Chat 模型服务 |
| 04.02.10 | Fireworks | `fireworks` | Inference API |
| 04.02.11 | Fireworks Nexus | `fireworks-nexus` | Nexus Auto，Pro／Team／Enterprise，支持上游 Claude 和 OpenAI Key 标头 |
| 04.02.12 | 硅基流动 SiliconFlow | `siliconflow` | 中国 `cn`、国际 `intl`，独立账户、Key 和余额接口 |
| 04.02.13 | NVIDIA NIM | `nvidia` | 托管 NIM 模型 |
| 04.02.14 | 魔搭 ModelScope | `modelscope` | API-Inference，使用 ModelScope Access Token |
| 04.02.15 | AiHubMix | `aihubmix` | Chat 和 Messages |
| 04.02.16 | PipeLLM | `pipellm` | Chat，多模型的 Responses 和 Messages 原生通道 |
| 04.02.17 | 302.AI | `302ai` | Chat 和 Messages |
| 04.02.18 | CherryIN | `cherryin` | Chat、Responses、Messages |
| 04.02.19 | 鱼鱼连线 | `yylx` | 自动 `auto`、国际 `global`、中国大陆 `cn` |
| 04.02.20 | AIGoCode | `aigocode` | Chat、Responses、Messages，兼容 sub2api 余额 |

### 04.03 意图决策专用预设（6 项）

| 编号 | 产品 | 预设 ID | 决策接口／地区 |
| --- | --- | --- | --- |
| 04.03.01 | TypeSafe Jev | `typesafe` | System One，决定路由组模型和推理档位 |
| 04.03.02 | Jev · Vercel AI Gateway | `vercel-jev` | Vercel 托管的 Jev |
| 04.03.03 | Cloudflare Workers AI · Jev, Clef | `cloudflare-jev` | Jev、Clef 与 Clef Flash |
| 04.03.04 | 百炼决策模型 | `bailian-decision` | 北京工作空间 `cn-beijing`、新加坡工作空间 `ap-southeast-1`、北京 Token Plan `token-plan` |
| 04.03.05 | Qwen 决策模型 | `qwen-decision` | Qwen AI 平台按量端点 |
| 04.03.06 | 火山方舟决策模型 | `volcengine-decision` | 方舟按量 System One Beta |

### 04.04 本地与自托管服务（5 项）

| 编号 | 产品 | 预设 ID | 默认端口和接入能力 |
| --- | --- | --- | --- |
| 04.04.01 | Ollama | `ollama` | 11434，支持可选 Key、本地模型与决策模型 |
| 04.04.02 | LM Studio | `lmstudio` | 1234，支持可选 Key 和自定义服务地址 |
| 04.04.03 | oMLX | `omlx` | 8000，支持可选 Key、三种文本 API 与决策模型 |
| 04.04.04 | GPUStack | `gpustack` | 80，兼容 OpenAI 模型接口 |
| 04.04.05 | MLX-Serve | `mlx-serve` | 11234，支持可选 Key、三种文本 API 与决策模型 |

### 04.05 远程服务与目录兼容

- **04.05.01 Remote magpie**（`remote-magpie`）。输入另一台 Magpie 的地址和网关 Key，可读取它的模型和路由组，按客户端协议转发。共享详情见第 11 节。 [固定预设表][src-presets] [Provider 设计][src-providers]
- **04.05.02 旧预设 ID**。`qianfan-token-plan` 归到 `baidu-qianfan`。`tencent-token-plan` 对应 `tencent-cloud` 的 `plan`，`tencent-tokenhub-cn` → `cn`，`tencent-tokenhub` → `intl`。旧地区 `enterprise` 归到 `plan`，旧 TokenHub 地址按预设迁移。 [预设别名与兼容规则][src-presets-read]

### 04.06 官网下发的合作伙伴（当前提交记录 6 项）

应用从 `/api/partners` 获取名单，按语言、起止时间和目录类型展示，缓存历史已见方案。它也支持在插件发现页展示插件型合作伙伴。跟随当前部署时名单可能不同。以下 ID 和变体以本提交 `site/partners.js` 为准。 [合作伙伴客户端][src-partners] [官网名单][src-site-partners]

| 编号 | 产品 | ID | 变体 |
| --- | --- | --- | --- |
| 04.06.01 | Kimi Code | `kimi` | 中国 `cn`、国际 `global`、中国按量 `api-cn`、国际按量 `api` |
| 04.06.02 | APIKEY.FAN | `apikeyfan` | Default `main`、Direct `slb` |
| 04.06.03 | WandAPI | `wandapi` | 单通道 |
| 04.06.04 | CoreCode | `corecode` | 单通道 |
| 04.06.05 | Sidrune AI | `sidrune` | 中国 `cn`、国际 `global` |
| 04.06.06 | FastAIToken | `fastai` | 单通道 |

## 05 订阅账号与迁移

### 05.01 仍由内置代码服务的订阅（5 项）

| 编号 | 订阅 | ID | 接入方式 |
| --- | --- | --- | --- |
| 05.01.01 | Claude | `claude` | Claude Pro、Max、Team 等，识别本机登录或添加账号，经本机真实 Claude Code 和 MCP 桥接请求 |
| 05.01.02 | ChatGPT／Codex | `codex` | 读取已有 Codex 登录或单独登录，使用 ChatGPT 订阅的 Codex 模型目录、Responses 和额度窗口 |
| 05.01.03 | ChatGPT API | `chatgpt-api` | Sign in with ChatGPT，使用该登录对应的 OpenAI API 访问方式 |
| 05.01.04 | GitHub Copilot | `copilot` | GitHub.com 及 GHE.com，设备码登录和既有 Copilot CLI 登录，支持个人及组织档位 |
| 05.01.05 | Gemini CLI | `gemini` | 复用或添加 Google OAuth 登录，使用 Code Assist，支持 Google Cloud 项目设置 |

[内置订阅注册函数][src-accounts] [订阅登录前端][src-subscriptions]

### 05.02 退役内置订阅及现行接管插件（14 个旧 ID）

旧 ID 用于账号迁移和兼容。插件安装后承接登录、刷新、模型、请求和用量。Antigravity 的历史认证插件仅存量可用，新增入口指向通过本机 agy CLI 的 ACP 插件 `@magpie-community/opencode-agy-cli-auth`。 [订阅归属设计][src-provider-plugins] [退役注册表][src-retired] [迁移插件映射][src-oss-agents]

| 编号 | 订阅 | 旧 ID | 接管插件 |
| --- | --- | --- | --- |
| 05.02.01 | Antigravity | `antigravity` | `@magpie-community/opencode-antigravity-auth`（存量） |
| 05.02.02 | Command Code 订阅 | `commandcode-plan` | `@magpie-community/opencode-commandcode-auth` |
| 05.02.03 | Cursor | `cursor` | `@magpie-community/opencode-cursor-auth` |
| 05.02.04 | Devin | `devin` | `@magpie-community/opencode-devin-auth` |
| 05.02.05 | Factory | `factory` | `@magpie-community/opencode-factory-auth` |
| 05.02.06 | Grok／SuperGrok | `grok` | `@magpie-community/opencode-grok-auth` |
| 05.02.07 | Kiro | `kiro` | `@magpie-community/opencode-kiro-auth` |
| 05.02.08 | 小米 MiMo App | `mimo-app` | `@magpie-community/opencode-mimo-auth` |
| 05.02.09 | Qoder 国际版 | `qoder` | `@magpie-community/opencode-qoder-auth` |
| 05.02.10 | Qoder 中国版 | `qoder-cn` | `@magpie-community/opencode-qoder-auth` |
| 05.02.11 | WorkBuddy | `workbuddy` | `@magpie-community/opencode-workbuddy-auth` |
| 05.02.12 | WorkBuddy AI | `workbuddy-ai` | `@magpie-community/opencode-workbuddy-auth` |
| 05.02.13 | ZCode／GLM Coding Plan | `zcode` | `@magpie-community/opencode-zcode-auth` |
| 05.02.14 | Zed | `zed` | `@magpie-community/opencode-zed-auth` |

### 05.03 账号管理

- **05.03.01 自动发现与独立登录**。识别用户现有 Agent 登录、认证文件、macOS 钥匙串及适用的 WSL 登录。支持浏览器回调、仅复制登录链接、设备码、手动凭据输入和插件自己的认证流程。可通过设置、`accounts discovery` 或单次运行的环境变量关闭订阅发现。 [Provider 设计][src-providers] [账号命令][src-accounts-cli]
- **05.03.02 导入与导出**。Codex 读取 `auth.json`、codexbar、Cockpit Tools、CLIProxyAPI 和 Sub2API。Claude 读取 `.credentials.json`、CLIProxyAPI、claude-swap 和 setup-token。保留 Antigravity 历史凭据迁移、Factory Key 交给插件、插件自定义导入。可按账号导出 Claude 与 Codex 登录为兼容文件。Codex 另有仅保持 access token 的导入和续期选项。 [账号命令][src-accounts-cli] [订阅归属设计][src-provider-plugins]
- **05.03.03 多账号与工作区**。显示账号、套餐、标签、席位、团队和剩余额度，支持重登录、刷新、区别同邮箱不同席位、改名、排序、切换、移除及开关。可按账号设置模型、代理、权重、并发、用量限额、项目和选用范围。 [Provider 设计][src-providers]
- **05.03.04 刷新与失效处理**。定期续期、请求失败后的刷新、过期与撤销状态、账号失效提示和重登。Claude、Codex 支持直接切换 Agent 自身登录的 switch-only 模式。Codex 另支持额度耗尽后接管和在重置后归还。 [Provider 设计][src-providers] [账号命令][src-accounts-cli]
- **05.03.05 已迁移订阅的生命周期**。管理迁移提示、存量账号转移、账号未迁移原因、重试及插件最低版本，自动维护已迁移插件，随插件启停或卸载变更可用性，保留重装后恢复入口。 [订阅归属设计][src-provider-plugins]

## 06 模型目录与单模型设置

- **06.01 模型来源**。合并厂商实时列表、订阅账号目录、插件模型、已保存的远端列表、内置与缓存的 models.dev 元数据、自填模型、路由组及决策模型。支持列表拉取、计划更新、失败回退、带鉴权的自定义列表 URL、条件更新和远端目录变化跟随。 [Provider 设计][src-providers] [模型目录实现][src-models]
- **06.02 暴露范围**。Provider 可用厂商目录、仅所选、每族最新或仅额度查询。也可按 Key、账号、模型类型和 Agent 限定显示及接入范围。支持手动纳入、移除、下架与重新上架、列表变动保留选择，文本、工具用途、媒体、检索和决策各有适用目录。 [Provider 设计][src-providers]
- **06.03 模型身份**。区分本地 ID、上游实际 ID、显示名、家族、别名、统一统计 ID 和所选协议。支持改名、上游映射、裸模型名和通配引用、模型后缀及推理选择、上游协议检测和显式 API 绑定。 [模型 CLI][src-model-cli] [参考手册][src-reference]
- **06.04 能力与规格**。读取模型的输入／输出模态及用途。`model spec` 可查看及覆盖上下文、最大输出、视觉支持和推理档位。模型选项还包括默认推理、Fast／Ultra、压缩点、价格及阶梯价格、系统提示词、自定义标头、禁用和统计别名。 [模型 CLI][src-model-cli] [Provider 设计][src-providers]
- **06.05 长对话与缓存设置**。全局、Agent、Provider、模型和组的窗口及压缩规则，支持完整窗口、最长上下文上限、自定义压缩提示及选择压缩模型。支持 Codex 原生远端压缩或网关代压缩，Claude Prompt Cache TTL、模型缓存兼容，以及基于本机历史的「为你调优」建议、应用和撤销。 [Agent 设计][src-agent] [网关设计][src-routing]

## 07 本地网关、协议转换与兼容客户端

- **07.01 模型服务入口**。可配置监听地址和端口，默认 `127.0.0.1:3425`。提供服务发现与按 Agent、Key 权限返回的模型列表和详情。支持聊天、图像、视频、向量、重排和决策模型目录，以及纯文本、Antigravity、OpenCode 1／2 等格式。条目可携带能力、价格、窗口、推理和原生协议。标准目录支持 ETag 及最长 50 秒的变更长轮询。 [实际路由表][src-gateway] [目录长轮询][src-model-wait]
- **07.02 OpenAI Chat Completions**。`/v1/chat/completions` 与无 `/v1` 别名，支持普通请求及 SSE，消息、工具、图片、推理、用量和取消。 [实际路由表][src-gateway] [网关设计][src-routing]
- **07.03 OpenAI Responses**。`/v1/responses` 支持 HTTP、SSE 和 WebSocket，含无 `/v1` 别名。支持 Responses 的 item 和工具事件形状。独立 `/responses/compact` 走 API Key Provider 的原生 Responses 压缩，后续请求可匹配压缩条目的签发方。Codex 后端另支持订阅原生压缩或网关摘要。 [实际路由表][src-gateway] [原生压缩接口][src-responses-compact] [网关设计][src-routing]
- **07.04 Anthropic Messages**。`/v1/messages` 与无 `/v1` 别名，支持流式或普通消息、工具、extended／adaptive thinking、提示词缓存标记、原生搜索和引用转换。`/v1/messages/count_tokens` 支持上游计数及本地估算回退。 [实际路由表][src-gateway] [网关设计][src-routing]
- **07.05 Gemini 兼容**。`/v1beta/models` 列表，模型级 `generateContent`、`streamGenerateContent` 和本地估算的 `countTokens`。支持生成请求和响应形状、图片、thinking、函数调用、适用的 Google 原生工具和 grounding。 [实际路由表][src-gateway] [网关设计][src-routing]
- **07.06 协议转换与原样转发**。同协议在条件允许时直接转发，跨协议转换角色、系统与开发者提示词、函数 Schema、工具调用及结果、附件、流式事件、推理字段、缓存、引用、停止原因、错误和用量。支持 gzip 和 zstd 请求体，常规请求按解压后 512 MiB 限制，Codex 原生后端转发可按可用内存放宽，最高 2 GiB。按厂商适配参数、上下文和图片数量。 [网关设计][src-routing] [请求容量][src-request-bounds]
- **07.07 Codex 专用兼容**。`/backend-api/codex/*`、`/v1/codex/models` 和 `/alpha/search`，支持原生模型目录、Responses、原生搜索、生图和压缩等入口。包括 Codex 自有账号池、会话与线程续接、加密历史及标准／Fast／Ultrafast 兼容。可识别或单独路由标题、描述、压缩摘要、提交信息、预测、提示建议、记忆、自动审查和子代理等任务。 [实际路由表][src-gateway] [Codex 网关][src-codex-gateway] [网关设计][src-routing]
- **07.08 Claude 订阅桥接**。支持用户安装或 Magpie 管理的 Claude Code，以及 Windows 上的 WSL 版本。默认交互模式，可选 `claude -p` 并在适用情况回退。支持 MCP 工具回调、运行和已保存会话复用、客户端缓存标记、结构化回复、精简提示词、账号回退、桥接进程并发及资源上限、额外用量和出口地区控制。 [Claude 订阅桥接][src-claude-bridge] [命令入口][src-cli]
- **07.09 Ollama 与其他客户端兼容**。Ollama 提供 `/api/version`、`/api/tags`、`/api/show`、`/api/chat`、`/api/generate`。原生聊天支持 NDJSON、图片、推理、工具与结果、Schema 和采样参数。另有 `/muse-code/models`、`/api/hello`、客户端专属 `/agent/<id>` 前缀，以及各 Agent 需要的目录形状。 [实际路由表][src-gateway] [网关设计][src-routing]
- **07.10 上游原生 API**。`/v1/magpie/native/{provider}/{path…}` 支持 `GET`、`POST`、`PUT`、`PATCH`、`DELETE`，转发上游主机的路径、请求体、查询与响应，由网关使用 API Key Provider 的上游凭据签名。检查网关权限与目标地址，应用脱敏，按能解析的响应记录用量。兼容火山方舟旧原生图片／视频路径。 [原生转发][src-native] [网关设计][src-routing]
- **07.11 网关聊天页**。`/deepseek-chat/` 提供集成的浏览器对话，可选本机或共享 Key 可用的模型，支持 Web 搜索、读取链接、引用、图像／PDF／文本附件、语音输入和朗读。接入本机网关的路由、限额、脱敏和用量。 [聊天页源文件][src-chat-page] [聊天页设计][src-routing]
- **07.12 Responses 续接与 WebSocket 控制**。支持 `response.create`、`generate:false` 本地预热和 `response.interrupt`。同一连接内可按 `previous_response_id` 续接，每轮重新校验权限。HTTP 续接状态按调用方隔离，通常最多保留 6 小时和共 256 MiB，遵循 `store:false`。适用上游可启用 Responses WebSocket 与 HTTP 回退。 [WebSocket 处理][src-responses-ws] [续接状态][src-response-state] [网关设计][src-routing]
- **07.13 调用方路由标头**。`X-Magpie-Account` 可固定账号或上游 Key，`X-Magpie-Session` 可指定会话。`X-Magpie-Provider` 和 `X-Magpie-Model` 报告实际承接者。调用者可用 `X-Magpie-Response-Model` 选择正文中的请求名、路由成员名或厂商名。 [模型标头][src-model-header] [网关设计][src-routing]

## 08 路由组、账号选择与请求恢复

### 08.01 路由组和规则

- **08.01.01 路由组管理**。以 `group/<id>` 作为一个模型供 Agent 选择，支持创建、查看、修改、复制、启停、排序、改名、删除、分享及导入，选择备注、模型家族、上下文、压缩、推理档位、是否单独展示成员和网关 Key 绑定。 [组命令][src-group-cli] [网关设计][src-routing]
- **08.01.02 成员组成**。支持模型、嵌套组、裸模型、按 glob 或正则动态加入模型及免费成员筛选。可为成员固定账号或 Key、推理及可选档位、Fast／Ultra、权重。嵌套成员按自身策略展开，组有深度和循环约束。 [组命令][src-group-cli] [网关设计][src-routing]
- **08.01.03 自动组和配方**。发现多个 Provider 供应的同一模型，自动生成 `auto/<model>`，兼容旧的 `group/auto-<slug>`，支持全局开关、排除 Provider、隐藏、恢复及转为用户配置。支持 `smart`、`thrifty`、`steady`、`plan`、`fast`、`even` 六种配方。 [组命令][src-group-cli] [网关设计][src-routing]
- **08.01.04 条件路由**。按输入长度、图片、所请求推理、Agent、子代理、文本和系统提示词、当前工作目录／排除目录、时段、星期及时区、压缩请求和用户意图选路。可指定一个或多个优先成员与强度、暂停某个成员，支持条件比较、正则、规则次序和编辑。 [路由规则命令][src-rule-cli] [网关设计][src-routing]
- **08.01.05 意图分类和自动推理**。每轮按需调用普通模型、路由组或 Jev／Clef 等 System One 决策模型，可参考上一轮、合并重复分类、设置置信度和超时并自动选择推理档位。分类调用计入用量及路由观察。`/v1/systemone` 和 `/v1/decisions` 分别提供 System One 和 OpenAI Decisions 形状，支持两种格式转换、Levelled Intents 及决策模型目录。 [网关设计][src-routing] [决策处理][src-decide]

### 08.02 路由策略（13 种内置）

策略适用于路由组及同 Provider 的多 Key／多账号。其中 `cheap`、`expiring`、`fit`、`manual` 属于组策略。插件还可以注册自己的排序策略。 [路由策略实现][src-strategies] [命令枚举][src-routing-names]

| 编号 | 策略 | 行为 |
| --- | --- | --- |
| 08.02.01 | Smart `smart` | 考虑可用额度、重置时间、限额和账号状态 |
| 08.02.02 | 顺序 `order` | 按设定次序尝试 |
| 08.02.03 | 轮换 `rotate` | 在可用成员、Key 或账号间轮转 |
| 08.02.04 | 用量 `usage` | 按额度余量及使用情况调整顺序 |
| 08.02.05 | 周额度节奏 `pace` | 依据周额度余量和离重置的时间排序 |
| 08.02.06 | 加权 `weight` | 按成员、账号或 Key 的权重分配 |
| 08.02.07 | 免费优先 `free` | 优先使用免费模型或额度 |
| 08.02.08 | 速度优先 `fast` | 按近期首 Token 与输出速率表现排序 |
| 08.02.09 | 价格优先 `cheap` | 按请求时的价格、时段和适用费率排序 |
| 08.02.10 | 用尽再换 `drain` | 当前成员或账号额度用尽后按顺序更换，已换走的旧账号重置时继续用当前项 |
| 08.02.11 | 免费额度先到期 `expiring` | 优先花将过期的免费额度，之后考虑付费用量 |
| 08.02.12 | 最小合适窗口 `fit` | 优先使用仍装得下当前请求的较小上下文窗口 |
| 08.02.13 | 手动 `manual` | 路由组只走手选成员 |

### 08.03 账号、会话和容错

- **08.03.01 候选筛选与固定**。候选结合模型实际可用性、窗口和模态、账号与 Key 的授权、专属协议、并发、额度、余额、限流及繁忙程度。支持 Provider 优先、上游负载偏好、套餐和 Key 池、指定账号和代用范围／禁止作为替补。 [网关设计][src-routing] [Provider 设计][src-providers]
- **08.03.02 会话黏性**。`auto` 根据供应商缓存寿命保留账号、`session` 按会话、`turn` 按轮次、`off` 随请求重选、`strict` 固定直到会话结束。支持缓存续接、跨重启恢复部分黏性，以及同轮工具调用保持路由。 [网关设计][src-routing] [命令枚举][src-routing-names]
- **08.03.03 额度用完、限流和错误回退**。按同 Provider 的 Key／账号、显式备用链、路由组成员和适用的同模型代用尝试。区分额度耗尽、临时限流、余额／信用额度、上游故障、取消、拒绝和已开始输出等状态，按条件冷却、复位和提前失败。可设置原样透传错误、等待、首 Token 时限、冷却上限、额度恢复点、队列和限流候选后排。 [网关设计][src-routing] [Provider 设计][src-providers]
- **08.03.04 并发与排队**。Provider、Key／账号、入口网关 Key 分别控制并发，Provider 可限制每个账号／Key 的 RPM 和同时活跃数，设置排队长度与超时、账户窗口比例或固定用量上限、账号池保守模式和用尽时是否停止回退。可手动休息／恢复并查看当前并发、原因和剩余冷却。 [网关设计][src-routing] [Provider 设计][src-providers]
- **08.03.05 侧模型选择**。为压缩、子代理、视觉补足、联网搜索、标题等用途选择适用模型。按能力、上下文、账户余量和路径进行选择。请求用途、实际执行目标、匹配规则、候选跳过原因和回退在路由观测中可查。 [网关设计][src-routing] [会话设计][src-gateway-sessions]
- **08.03.06 流式回复故障恢复**。按条件重试空回复、处理重复输出和内容拒绝。对支持预填助手文本的上游，工具调用开始前的断流可用已发送文本有限续接。常规备用路由在向客户端交付回复前切换。 [流式续接][src-continuation] [网关设计][src-routing]

## 09 联网搜索、网页读取与浏览器

### 09.01 联网搜索

- **09.01.01 模型原生搜索与代搜**。优先或按配置调用模型原生搜索、另一模型、专用搜索 API 或插件。可配置顺序、仅 API／优先模型、多个后备模型、原生搜索开关、结果数和搜索侧模型推理。能依 Google Gemini／Vertex、Claude、Codex、DeepSeek、xAI、百炼、第三方兼容服务或插件的能力处理原生工具与结果。 [搜索实现][src-search] [网关搜索设计][src-routing]
- **09.01.02 多搜索源和多个 Key**。增删、禁用／启用、排序、改 Base URL、批量设置 Keys、轮询或固定顺序、失败后排、组合并行搜索与去重合并。支持逐 Key 开关，默认每次返回 6 条结果，可设置 1–20 条。支持快速检查各搜索器、Tavily 的单 Key 额度、You.com 和 SearXNG 的适用无 Key 方式，记录查询过程和耗时。 [搜索命令][src-search-cli] [网关搜索设计][src-routing]
- **09.01.03 搜索注入与引用**。识别客户端的原生、兼容及函数式 Web Search，必要时执行多轮工具调用并返回搜索结果与引用。适配 Codex `alpha/search`、DSH 自有工具、Gemini grounding 和 Messages 或 Responses 引用，支持 GLM Coding Plan 等服务的搜索 MCP。 [网关搜索设计][src-routing] [Codex 网关][src-codex-gateway]
- **09.01.04 网页阅读 MCP**。`/mcp/magpie/web-search` 或 stdio 提供 `web_search` 和 `web_fetch`。搜索可按后端能力指定结果数、域名筛选、时间范围、图片和上下文量。网页工具将 HTML 转为 Markdown，也可读取纯文本并按偏移续读长页。HTTP(S) 抓取和重定向受地址允许策略、时间和大小限制。 [搜索 MCP][src-search-mcp] [网页读取][src-web-fetch] [网关搜索设计][src-routing]

### 09.02 内置搜索 API（10 项）

| 编号 | 服务 | ID |
| --- | --- | --- |
| 09.02.01 | Tavily | `tavily` |
| 09.02.02 | Brave Search | `brave` |
| 09.02.03 | Exa | `exa` |
| 09.02.04 | Firecrawl | `firecrawl` |
| 09.02.05 | You.com | `you` |
| 09.02.06 | DeepSeek Search | `deepseek` |
| 09.02.07 | 火山引擎豆包搜索 | `volcengine` |
| 09.02.08 | 腾讯云元宝搜索 | `wsa` |
| 09.02.09 | TinyFish | `tinyfish` |
| 09.02.10 | SearXNG | `searxng` |

[搜索适配器][src-search-api] [搜索命令][src-search-cli]

### 09.03 Magpie Browser

- **09.03.01 浏览器扩展和连接**。Chrome／Edge 等 Chromium 扩展连接网关，支持本机解包或从远程 Web UI 下载扩展，显示连接状态，按调用者／会话分配标签组。支持多个浏览器或配置文件、选择连接、独立工作标签，扩展可用专用浏览器 Key。可经直连或统一 MCP 路由器提供。 [浏览器服务][src-browser] [MCP 路由器设计][src-mcp-router]
- **09.03.02 读取与操作**。`browser` 工具可列出、打开、切换、关闭标签并导航，读取跨 frame 的可访问性树、页面文本、控制台和网络错误，截图及等待页面。支持点击、输入、按键、悬停、选择、滚动、拖拽、上传、表单对话框和页面脚本。保留旧版工具名的兼容。 [浏览器工具表][src-browser-tools] [浏览器服务][src-browser]
- **09.03.03 操作录像**。通过 `record_start`／`record_stop` 记录当前浏览器会话中 Agent 的操作，生成带步骤标记的 MP4 或 GIF。 [单工具接口][src-browser-one] [浏览器录制][src-browser-record]

## 10 图像、视频、语音、向量与工具入口

- **10.01 图像理解与视觉补足**。客户端图片随本身支持图像的模型处理，适用请求可交给另一个视觉模型描述再送给文本模型。支持视觉模型及推理强度选择、用量记录与缓存复用。`analyze_image` 可通过视觉 MCP 或 CLI 单独调用，支持 URL、data URL 和本机调用的图像文件。 [网关视觉设计][src-routing] [视觉 MCP][src-vision-mcp]
- **10.02 图像生成和编辑**。OpenAI 兼容的 `/v1/images/generations`、`/v1/images/edits`，支持 JSON／multipart、默认或指定模型、参考图、遮罩、尺寸／比例／分辨率、质量和背景。按上游能力适配 OpenAI 兼容图像 API、ChatGPT 订阅、Grok 订阅、Copilot、Muse Code、火山方舟、Gemini API／订阅／Vertex、OpenRouter、DashScope／魔搭、MiniMax、WorkBuddy 插件和远程 Magpie。 [生图路由][src-draw] [媒体网关设计][src-routing]
- **10.03 视频生成与取回**。`/v1/videos` 提交任务，按 ID 查询状态及下载内容，支持文生视频、首帧、尾帧、参考图、时长、尺寸和厂商扩展字段。查询与下载沿用创建任务的账号或 Key。覆盖提供该能力的 OpenAI 兼容上游、Grok 订阅、MiniMax H3、火山方舟、DashScope、插件及另一台 Magpie。 [实际路由表][src-gateway] [媒体网关设计][src-routing]
- **10.04 转录、音频翻译与合成**。提供 `/v1/audio/transcriptions`、`/v1/audio/translations`、`/v1/audio/speech` 及无版本前缀别名。上传音频做转录或翻译，或用文本、音色和速度等参数生成音频。可用适配的 DashScope、OpenAI 兼容端点或插件，按上游能力返回音频、文本、字幕或流式结果。 [实际路由表][src-gateway] [媒体网关设计][src-routing]
- **10.05 Realtime 语音与双向流**。`/v1/realtime` 和 `/realtime` 为单个模型建立双向 WebSocket 会话，支持 OpenAI 兼容及 DashScope Realtime，验证入口 Key 并按响应统计用量。 [Realtime 实现][src-realtime] [Realtime 设计][src-routing]
- **10.06 Embeddings 与 Rerank**。`/v1/embeddings`、`/v1/rerank` 及无版本前缀别名，按模型及 Key 权限处理向量输入、批量请求与重排，保留上游响应形态。适配 Voyage AI、OpenAI 兼容服务、火山 `doubao-embedding-vision` 或插件。向量和重排模型可从用途目录选用。 [实际路由表][src-gateway] [检索实现][src-embeddings]
- **10.07 媒体 MCP 与异步结果**。`generate_image`、`generate_video` 和 `generation_result`，每次可选模型及参数。支持 1–4 张图，媒体暂存优先使用本机磁盘，可内联小图片或用一小时签名链接下载。长任务可先返回 ID，再查询状态及结果。 [媒体 MCP][src-image-mcp] [网关设计][src-routing]
- **10.08 Tool CLI 与入口发现**。`magpie tools` 列出内置及插件提供的工具与参数，`magpie tool` 接收位置参数或命名参数，可 JSON 输出、将图像／视频保存到文件或目录。`GET /v1/magpie/mcp` 按权限发现可用的内置 MCP 服务。`magpie mcp` 有 image、vision、search、browser、memory、sessions 的 stdio 入口。 [命令入口][src-cli] [实际路由表][src-gateway]
- **10.09 视频、音频和 PDF 输入**。可识别多协议表示的视频附件并选择支持的视频模型，兼容 Chat 音频到 Gemini 和 Anthropic PDF 内容块。所选协议无法传递最新视频时返回可辨识错误。 [视频输入][src-video-input] [协议网关][src-gateway]

## 11 局域网、远程实例、网关权限与管理

- **11.01 共享网关**。网关默认监听 `127.0.0.1:3425`，可用设置改端口并更新已接入的 Agent 地址，也可用 `MAGPIE_ADDR` 指定监听。开启局域网共享可限制连接 IP／网段、复制地址及共享凭据。设置加入密码后，客户端可经 `/join` 提交名称与密码，领取独立 Key 和接入配置。密码保存为加盐哈希，加入尝试受节流，已发 Key 可逐一管理。共享 Key 的自助页 `/me` 显示服务器、可用模型、使用量和额度。另可为信任的网页授权调用网关。 [网关设计][src-routing] [网关端口][src-gateway-port] [加入页][src-join] [加入密码][src-join-config]
- **11.02 命名网关 Key**。可生成 Key 或登记客户端正在使用的值，支持复制、命名、启用／停用、重排、轮换、移除。可按模型、通配符、客户端可见别名、允许或排除的账号、命名账号组、MCP 服务器／工具、用量查询、只读／管理／签发权限独立限制。还可为 Key 绑路由、服务档位和隐私规则，指定是否可访问 Magpie Memory。 [入口命令][src-cli] [网关设计][src-routing]
- **11.03 入口限额和权限边界**。同一 Key 可叠加最多 5 条累计、日／周／月、自定义小时或天数、订阅账号周期等限额，独立设置 Token、美元花费、模型匹配范围和是否计缓存读。支持请求预留用量、完成后按记录结算、查询、重置、并发和排队。网关与管理页可按 IP／CIDR 限制网络访问，`MAGPIE_ALLOW_IPS` 优先。网关支持 Host 检查、重绑定防护、为授权网页设置 CORS、配置可信反代、TLS 和证书绑定。管理页 API 有同源检查。 [预算实现][src-budget] [限额配置][src-access-limits] [网关设计][src-routing] [IP 白名单][src-allow]
- **11.04 HTTPS 与设备证书**。局域网可用 Magpie 本地 CA 或导入自己的证书，支持替换和移除、下载 CA 和查看指纹。网关与独立 Web 监听可用 PEM 证书及私钥，支持证书变更后重新读取。mTLS 支持设备证书签发、列表、重发、验证和吊销，Remote magpie 可为目标配置客户端证书。 [HTTPS 与 mTLS 参考][src-tls-reference] [网关设计][src-routing] [命令入口][src-cli]
- **11.05 短期网关 Key 与 CI**。命令或 API 可签发 1 分钟至 30 天有效的 Key，受签发者权限和期限约束，支持列出或吊销。CI 可用 OIDC 作为交换凭据，配置受信发行者、audience、仓库、分支、环境及额外声明，按规则签发有期限的网关 Key。 [网关设计][src-routing] [命令入口][src-cli]
- **11.06 Remote magpie**。在本机添加远端作为 Provider，沿用远端模型、路由组、账号与额度、定价和档位，协议按次透传。本机 Agent 可经本机配置，也可参考远端同名 Agent 的模型选择。支持远端目录实时跟随、历史／额度卡片刷新、Codex 重置、共享技能和提示词及远端 MCP 路由器、自定义代理和请求头。跨节点可保留请求来源、续接会话状态、避免重复脱敏及转发环路，并用已有 Key 验证移动后的私网地址。 [Provider 远程设计][src-providers] [网关远程设计][src-routing]
- **11.07 远程应用与监控 API**。设置中的「另一台 magpie」接收管理链接或地址和网页登录密钥，登录检查通过后以独立原生窗口打开。可命名实例以区分不同部署。网关提供经过鉴权和作用域限制的账户列表、额度和历史、用量／请求导入、并发和 Key 限额、状态栏、会话选路、trace、路由快照／流式事件。在授权范围内可请求远端更新。 [远程窗口][src-remote-window] [应用外壳设计][src-gui] [网关实际入口][src-gateway]
- **11.08 管理 API**。`/v1/magpie/admin/` 提供 Provider、凭据／账号、浏览器外发的授权流程、网关 Key／账号组、路由组与模板等查改。管理权限可按 Key 设为关闭、仅本机或从获准的网络来源访问。 [管理路由][src-admin] [管理 API 参考][src-reference]
- **11.09 Web 单端口反代**。管理页端口可同时承载网关的模型、Gemini、Codex、MCP、共享加入页等入口，转接请求按外部调用授权。适用于反向代理及容器的单一外部地址，可用 `MAGPIE_PUBLIC_URL` 配置对外网关地址，也可用 `MAGPIE_WEB_URL` 单独指定管理页链接。Ollama `/api/*`、Claude Desktop 探测及 Claude 桥接回调走网关自身端口。 [单端口转接][src-oneport] [Web 命令][src-web-cli] [Docker 参考][src-docker-reference]
- **11.10 桌面开放浏览器管理**。桌面「网络与共享 → 浏览器访问」可选关闭、仅本机或局域网，支持独立端口、复制管理链接和重置网页登录密钥。桌面密钥跨重启保留，重置后旧登录失效，控制入口位于原生窗口。仅本机监听时可经 SSH 或 Cloudflare Tunnel 访问。独立 Web 可使用单次运行密钥或固定 `MAGPIE_WEB_KEY`，固定密钥的登录状态最长保留 400 天。登录链接可换取 Cookie，也可在登录页粘贴密钥。 [桌面管理页][src-app-browser] [应用外壳设计][src-gui] [Web 登录][src-web-login]

## 12 插件系统

### 12.01 安装与运行

- **12.01.01 发现市场**。Plugins 分为 Discover、Installed 和 Built-in。Discover 合并社区线上 registry、随包快照、其他作者条目、带 `magpie-plugin` 主题的 GitHub 项目、npm 搜索及动态合作伙伴。GitHub 条目会核对包清单和入口并标明来源，npm 搜索覆盖 OpenCode 与相关 Pi 包。支持按类型、来源和安装状态筛选，按热门、点赞或名称排序，查看介绍、README、安装数和更新提示。 [市场实现][src-plugin-market] [发现界面][src-plugin-discover]
- **12.01.02 安装来源**。支持社区短名、npm 包名及指定版本、Git／GitHub 地址、社区 `dist`、本地目录及单文件 JS／TS 中间件或异步 hook。桌面可选择目录，Web 可填路径。按需下载并校验 Bun，可单独设置插件下载代理。Bun 安装包时跳过生命周期脚本。npm Registry 依次取 Magpie 显式配置、进程或登录 shell 环境、Bun／npm 配置、国内镜像或默认 npm Registry。 [插件命令][src-plugin-cli] [包安装][src-plugin-install] [Registry 选择][src-plugin-registry] [插件源码][src-plugin-dir]
- **12.01.03 安装生命周期**。支持列出、检查更新、单项或批量更新、固定版本、启停、卸载、清理遗留依赖与重载。自动更新已开启且未固定版本的社区 npm 包，Git 包按提交提示更新。Installed 或 `magpie plugin options` 可管理包的 JSON 参数，Provider 编辑器可显示插件声明的布尔设置和确认提示。可查看插件状态、调用结果与耗时。插件可复用另一插件的已登录 Provider。 [插件命令][src-plugin-cli] [自动更新][src-plugin-updates] [订阅归属设计][src-provider-plugins] [插件运行时设计][src-plugin-runtime]
- **12.01.04 Provider 插件**。Bun 宿主支持 OpenCode `auth`，可从 Providers 添加和登录，支持浏览器 OAuth、问答式登录、API Key、账号导入和续期。可贡献模型及协议、已认证请求、额度、用量、账号签到、服务负载和外部请求回报。多个插件声明同一 Provider 时，可在 Installed 或用 `magpie plugin use` 选择。插件模型和账号参与统一网关路由，兼容公共无登录插件与存量订阅迁移。 [插件命令][src-plugin-cli] [OpenCode 宿主][src-plugin-opencode] [订阅归属设计][src-provider-plugins]
- **12.01.05 Agent 插件**。通过 `magpie.agent` 或 `.agent.js`／`.agent.mjs` 模块注册，由 moejs 加载，出现在 Agents 页和 `magpie <id>`。包也可同时提供由 Bun 加载的模块。可声明 ID、别名、检测条件、配置格式、原生协议、模型与其他角色字段、推理档位、接入和恢复、启动包装及环境变量，并指定 WSL 与资料库指令、MCP 和技能的目标位置。`@magpie-community/agent-agy` 可接替关联的内置 Agent 接入。 [Agent 插件入口][src-plugin-agent] [Agent 设计][src-agent] [内置接替项][src-agent-mover]
- **12.01.06 Pi Provider 包**。识别 Pi manifest、`pi-package`、Pi SDK 依赖或匹配的本地扩展，由 Bun 宿主调用 Pi 加载器接入 `registerProvider`、登录交互和模型请求流。宿主的 Pi 状态默认放在 Magpie 配置目录。Pi 客户端自身的包和扩展可从 Library 管理，见 13.02.10。 [Pi 包识别][src-plugin-pi-detect] [Pi Provider 宿主][src-plugin-pi]

### 12.02 网关与界面扩展点

- **12.02.01 同步中间件**。`magpie.middleware`、兼容的 `magpie.gateway` 或单文件模块由网关进程内的 JavaScript 运行时加载，受内置 `middleware` 开关控制。`onRequest` 可检查、改写或拒绝请求，`onAccount` 可跳过订阅候选，`onProvider` 可按每次上游尝试改写请求体，`onEvent` 和 `onResponse` 处理流事件或完整回复。支持参数、启停、顺序、调用统计、执行超时及失败时回退。 [中间件装载][src-plugin-middleware] [网关中间件设计][src-middleware]
- **12.02.02 异步请求 Hooks**。`magpie.hooks` 或独立 `.hooks.js`／`.hooks.mjs`／`.hooks.ts`／`.hooks.mts` 由 Bun 宿主加载。`onRequest` 可等待外部 I/O，在路由前根据来源补上下文，网关校验模型、流式选项和客户端工具声明，非法改写或超时会回退。`onResponse` 在响应结束后异步通知插件，`onSignIn` 可订阅需要重新登录的账号及登录即将到期的 Claude 账号。已安装页可查调用诊断，安装包可独立启停。 [异步 Hooks 装载][src-plugin-hooks] [异步 Hooks 设计][src-async-hooks]
- **12.02.03 排序、统计与搜索**。中间件可注册 `<plugin>/<strategy>` 路由策略及后台 `onUsage` 观察器，观察器只接收获准字段。插件可注册 `<plugin>:<id>` 搜索 API，在模型设置中选择，支持独立 Key、自定义 URL 或复用登录。内置运行时还有生命周期、服务依赖、设置 Schema、网关观察、脱敏及预算注册点。 [网关中间件设计][src-middleware] [插件运行时设计][src-plugin-runtime] [插件工具与搜索][src-plugin-tools]
- **12.02.04 插件工具**。内置 `tools` 可把 OpenCode `tool` 通过 `/mcp/magpie/tools`、单插件端点及 CLI 提供，聚合工具名为 `<plugin>_<tool>`。插件工具可生成 Library 的本机 MCP 条目，分发给 Agent、纳入 Router、停用个别工具或停止分发该条目。支持作用域授权、限额、统计与结果回传。 [插件工具与搜索][src-plugin-tools] [实际路由表][src-gateway]
- **12.02.05 窗口扩展**。`magpie.page` 提供沙箱侧栏页、标题、多语言、申报的读取权限及可选局部服务。`magpie.panels` 可扩展 Agents／Usage／Settings／Provider，`page.replaces` 可替换 Sessions／Library／Routing／Usage，`magpie.actions` 可在 Agent 或 Provider 行菜单添加带上下文的入口。界面有独立加载及错误边界，插件页可通过桥接管理自己的 options。 [插件运行时设计][src-plugin-runtime] [页面插件契约][src-plugin-page]

### 12.03 随二进制注册的内置插件（14 项）

新装默认使用 `all`。`essentials` 默认开启下表标记的 9 项。`plugins.yml` 可按项覆盖预设和设置，使用计数在零以上时保持开启，界面和 CLI 的逐项关闭会受该条件约束。运行时按服务依赖启用与释放并刷新配置。可通过 Plugins › Built-in、`magpie plugin builtin`、`magpie plugin preset essentials|all` 和 `magpie plugin dump` 管理及查看状态。 [内置插件注册][src-builtins] [预设与在用规则][src-builtins-config] [内置设置入口][src-builtins-ui] [插件运行时设计][src-plugin-runtime]

| 编号 | 插件 ID | Essentials 默认 | 能力 | 在用条件 |
| --- | --- | --- | --- | --- |
| 12.03.01 | `budget` | 开 | 网关 Key 预算和限额 | 存在带限额的网关 Key |
| 12.03.02 | `gateway` | 开 | 网关管理页、连接、密钥及共享设置入口，近期调用每批 10／20／50／100 条，默认 20 | 存在网关 Key |
| 12.03.03 | `groups` | 关 | 路由组加载和运行 | 存在具名可见的自定义路由组 |
| 12.03.04 | `library` | 关 | 资料库与 Agent 同步 | 有 MCP、技能、hook、项目或已分配的共享指令 |
| 12.03.05 | `middleware` | 开 | 同步 JS 网关中间件、路由策略和用量观察 | 有启用的 JS 网关中间件 |
| 12.03.06 | `otel` | 关 | OpenTelemetry 导出 | 有配置或环境要求导出 |
| 12.03.07 | `redact` | 开 | 隐私脱敏 | 开启脱敏设置 |
| 12.03.08 | `rotation` | 开 | Smart 之外的内置路由排序 | Provider 或路由组选用扩展策略 |
| 12.03.09 | `routing` | 开 | Routing 和 Routing groups 界面 | 存在具名可见的自定义路由组 |
| 12.03.10 | `search` | 开 | Web 搜索能力 | 已配置搜索 API 或明确选择搜索模型 |
| 12.03.11 | `sessions` | 关 | 会话功能与录制入口 | 开启网关会话录制 |
| 12.03.12 | `tools` | 开 | 插件工具暴露 | 有启用的插件发布工具 |
| 12.03.13 | `usage` | 开 | 用量界面 | 可直接逐项启停 |
| 12.03.14 | `warmups` | 关 | 订阅预热和每日签到 | 开启相应预热或签到设置 |

### 12.04 随包发布的插件市场快照（17 项）

快照提供发现与安装入口，线上市场可另外更新内容。Provider 列为该快照声明的 ID。 [市场快照][src-plugin-snapshot]

| 编号 | 展示名称 | npm 包 | Provider ID 或用途 |
| --- | --- | --- | --- |
| 12.04.01 | OpenCode Zen Free | `@magpie-community/opencode-zen-free-auth` | `opencode-zen-free` |
| 12.04.02 | ZCode | `@magpie-community/opencode-zcode-auth` | `zcode` |
| 12.04.03 | Qoder | `@magpie-community/opencode-qoder-auth` | `qoder`、`qoder-cn`、`qwenwork`（千问办公公有云）、`qwenwork-enterprise`（企业旗舰版） |
| 12.04.04 | Devin | `@magpie-community/opencode-devin-auth` | `devin` |
| 12.04.05 | Zed | `@magpie-community/opencode-zed-auth` | `zed` |
| 12.04.06 | Factory | `@magpie-community/opencode-factory-auth` | `factory` |
| 12.04.07 | Grok | `@magpie-community/opencode-grok-auth` | `grok` |
| 12.04.08 | Command Code | `@magpie-community/opencode-commandcode-auth` | `commandcode-plan` |
| 12.04.09 | Xiaomi MiMo | `@magpie-community/opencode-mimo-auth` | `mimo-app` |
| 12.04.10 | Cursor | `@magpie-community/opencode-cursor-auth` | `cursor` |
| 12.04.11 | Kiro | `@magpie-community/opencode-kiro-auth` | `kiro` |
| 12.04.12 | WorkBuddy | `@magpie-community/opencode-workbuddy-auth` | `workbuddy`、`workbuddy-ai` |
| 12.04.13 | Param Override | `@magpie-community/middleware-param-override` | 按条件设置、移动、删除或改写参数 |
| 12.04.14 | Model Map | `@magpie-community/middleware-model-map` | 模型名映射或重定向 |
| 12.04.15 | System Prompt | `@magpie-community/middleware-system-prompt` | 全局或按 Agent／模型追加提示词 |
| 12.04.16 | Word Guard | `@magpie-community/middleware-word-guard` | 对请求和回复做词语过滤 |
| 12.04.17 | Think Tags | `@magpie-community/middleware-think-tags` | 在可见正文和推理字段间处理思考标签 |

## 13 资料库、项目资源与 MCP／技能路由器

### 13.01 用户、Agent 和项目范围

- **13.01.01 共享资料与同步**。桌面和 Web 的 Library 集中管理资源，在无 Agent 或 Web 网关模式下显示 Instructions、MCP 和 Skills，首次进入默认打开 MCP。`magpie library` 可简写为 `lib`，TUI 提供指令、MCP、Skills、RTK 及适用的导入和分发操作。可按资源、Agent、组或批次选择，查看冲突及兼容原因。资料库保存分配和写入归属，按客户端原生格式同步与撤回，并可打开改写前备份。支持原生或插件 Agent、共享目录和 WSL，WSL 发行版停止运行时可保留已知目标的选择，恢复运行后写入。 [资料库设计][src-library] [资料库标签][src-library-tabs] [资料库命令][src-library-cli] [TUI 资料库][src-library-tui]
- **13.01.02 项目范围**。注册项目目录后可分配 Instructions、Skills、MCP、Subagents、Hooks、Claude／Library 插件和 Pi 包。可按 Agent 选择、启停、用链接或副本，并查看项目原有资源。Claude Code 和 Codex 项目可停用全局 MCP，有项目增减时可使用项目 Router 入口。Claude Code 项目可停用全局直发技能。兼容 Git worktree，Magpie 分发的项目文件可登记到仓库的本地排除项。支持移除资料库管理时保留项目文件。 [项目命令][src-library-project] [项目覆盖][src-library-project-scope] [项目 Git 配置][src-library-project-git]
- **13.01.03 项目资源导出与应用**。`magpie library project export <dir> [file]` 生成 `magpie-project` JSON，包含资源分配、指令、关闭项、可重建的 hook／子代理定义及技能和内容包来源，MCP 按名称引用。`magpie library project apply <file|-> <dir>`（别名 `import`）可将清单合并到目标目录，重新生成写入归属，列出缺件及可用来源。缺件时 CLI 返回非零退出码。 [项目清单格式][src-library-project-export] [迁移命令][src-library-project-move]
- **13.01.04 远程资料库与 MCP 桥接**。Remote magpie 的「添加其 MCP」把远端 Router 接入本机一条 MCP 记录，可停用及撤回，转接有防环处理。「使用其技能和提示词」从 `/v1/magpie/library` 借入技能及指令集，按远端来源管理，定期刷新，并依据内容改动保留本机编辑。两个开关可独立使用。 [远程 MCP][src-library-remote-mcp] [技能和指令借用][src-library-borrow]

### 13.02 资源类型

- **13.02.01 Instructions**。可编辑和切换多套命名共享指令，为 Agent 另选指令集、附加专属文本或导入原有指令。支持绑定用户文件并跟踪改动，按客户端约定写入标记块，支持项目指令及记忆摘要。CLI 可查看指令、从文件或 stdin 设置文本和分配目标。 [资料库设计][src-library] [指令实现][src-library-instructions] [资料库命令][src-library-cli]
- **13.02.02 MCP Servers**。可用表单或 JSON 编辑 stdio、Streamable HTTP、SSE 服务器，设置命令、参数、环境变量引用、请求头和备注，按 Agent 原生格式复制配置。集中 OAuth 登录、续期，可自备 OAuth App 并切换多套登录或请求头。健康检查可显示工具和失败步骤，支持逐工具停用，直连按 Agent 能力生效。单服务器全局暂停可停止向 Agent、项目和 Router 分发，开启后恢复原分配。支持 Codex 启动超时、宿主／WSL 执行、本机专用服务器或本机启动配置覆盖。 [资料库设计][src-library] [服务器开关][src-library-mcp-on] [MCP 登录][src-library-mcp-signin] [资料库命令][src-library-cli]
- **13.02.03 Skills**。创建／编辑 `SKILL.md` 和其他技能文本，支持本机 Agent、共享目录、Git 仓库／固定版本、本地目录及市场导入，CC Switch 目录可作为只读技能来源。可按来源和自定义组整理，按 Agent 链接或复制，也可将启用技能放入 `~/.agents/skills`。支持手动调用标识、同名冲突处理、批量操作、接管或交还共享技能及仅在本机停用。可检查更新、发现来源新增或移除，自动更新默认关闭并保护本地编辑。 [资料库设计][src-library] [CC Switch 来源][src-library-ccswitch] [技能自动更新][src-library-skill-updates] [资料库命令][src-library-cli]
- **13.02.04 Hooks**。管理命令、事件、matcher、超时及说明。通用事件包括会话开始、提示、工具前／后和轮次结束，支持客户端专有事件和适用的工具或会话开始方式筛选。可发现及接管兼容的原生 hook，按 Agent 分发给 Claude Code、Codex、Gemini CLI、Cursor、DeepSeek Harness、Grok Build、Grok App。项目 hook 适配 Claude Code 和 Codex，界面显示 WSL 兼容条件。 [Hook 适配][src-library-hooks] [资料库设计][src-library] [项目命令][src-library-project]
- **13.02.05 环境变量**。按 Agent 分发名称和值。Claude Code 使用原生 `settings.json` 的 `env`，Codex 使用 shell 环境配置，Pi 通过 `magpie-env.ts` 注入。已有自定义值优先，冲突可在分发结果中查看。MCP 启动配置可引用环境变量。 [环境变量适配][src-library-env] [资料库设计][src-library]
- **13.02.06 Subagents**。管理名称、说明、提示词、关联技能和 MCP，Codex 的角色可指定模型。可从本地或 Git 批量导入带 front matter 的 Markdown，识别上游更新和本机编辑，也可绑定外部文件。按全局 Agent 或项目分发，适配 Claude Code、Codex、OpenCode、Gemini CLI、Qwen Code、Droid、Grok Build、Cursor 和 Copilot 的相应范围。 [子代理适配][src-library-subagents] [资料库设计][src-library] [项目命令][src-library-project]
- **13.02.07 Slash Commands**。管理 `/name`、描述、`$ARGUMENTS` 和兼容客户端的按位参数，可从已有文件发现或导入。适配 Claude Code、OpenCode、Pi、Gemini CLI、Qwen Code 和 Droid 的原生格式。Codex 对应的内容入口为 Skills。 [命令适配][src-library-commands] [资料库设计][src-library]
- **13.02.08 Rules**。管理和分发 Markdown 规则以及可选文件 glob，支持编辑及撤回。适配 Claude Code、Cline 和 Kiro CLI，Cline 接收全局规则。 [规则适配][src-library-rules] [资料库设计][src-library]
- **13.02.09 Claude Code／Codex 插件内容**。从本地目录、Git 或 Claude marketplace 导入受支持的 `.claude-plugin`、`.codex-plugin` 或 Pi 内容包，将技能、MCP、命令型 hooks 和子代理作为一组启停、分发、更新及移除，界面列出导入范围。支持项目分配、Codex 专属 hook、在项目中启用 Claude Code 原生插件，以及加载受支持的 Pi 包扩展。 [内容包识别][src-library-content-plugin] [资料库设计][src-library] [项目命令][src-library-project]
- **13.02.10 Pi 扩展和包**。枚举本机与运行中的 WSL Pi 的扩展文件、内置能力、npm／Git 包及用户和项目声明。支持启停、复制扩展文件和包声明、市场安装、更新与卸载，项目 Pi 包可接管既有声明。在缺少 Pi CLI 的场景可保存包声明，交给 Pi 下次启动安装。 [Pi 包操作][src-library-pi] [资料库设计][src-library]
- **13.02.11 RTK**。识别版本、安装和升级 RTK，辅助配置 PATH，逐 Agent 管理命令输出压缩 hook 并查看节省量。支持 Claude Code、Codex、Gemini CLI、OpenCode、Cursor、Copilot CLI、agy、Pi、oh-my-pi、Droid、Hermes，按目标检查 RTK 版本。运行中的 WSL 可单独安装和开关。 [RTK 适配][src-library-rtk] [资料库命令][src-library-cli]
- **13.02.12 billion-context**。可安装 npm CLI、查看折叠及节省量，逐 Agent 启用或撤回压缩。Pi、oh-my-pi、OpenCode 和 Claude Code 走插件接入，Zed、Hermes 和 DeepSeek Harness 走 `/bili/` 网关转发。可调整触发增长阈值、是否要求 nudge、摘要模型、压缩提示词和可见标记。 [适配清单][src-library-bili] [网关转发][src-library-bili-url] [资料库设计][src-library]
- **13.02.13 原生插件清单**。资料库各相关标签和 `magpie library native` 可只读查看 Claude Code、Codex 原生安装的插件和 Pi 包，显示来源、作用范围、声明内容和可读的启用标记，实际加载状态记为 `unknown`。 [原生清单][src-library-native] [资料库命令][src-library-cli]

### 13.03 资源发现与市场

- **13.03.01 MCP 市场**。综合精选、官方 MCP Registry、随包热门快照、仓库、包和 URL 搜索。支持按安装和运行方式查看、填写参数、查来源、文档和使用人数，快速添加或复制配置。可从适用的 GitHub 子目录 Python 项目和 PyPI 推导启动配置，也提供手动填写。 [MCP 市场][src-mcp-market] [仓库配置识别][src-library-market-repo] [资料库设计][src-library]
- **13.03.02 随应用提供的精选 MCP（36 项）**。Magpie Image、Magpie Browser、Magpie Web Search、Magpie Image Recognition、Magpie Memory、Magpie Sessions、EverMe、Nowledge Mem、Context7、Playwright、Chrome DevTools、GitHub、DeepWiki、Exa、AnySearch、Filesystem、Fetch、Memory、Sequential Thinking、Git、Time、Sentry、Linear、Notion、Atlassian、Supabase、Stripe、Vercel、Neon、CodeRabbit、Cloudflare Docs、Microsoft Learn、Hugging Face、Brave Search、Firecrawl、Tavily。Magpie Memory 默认分给兼容 Agent，其余五个 Magpie 自有精选由用户选 Agent。 [精选登记表][src-mcp-market] [安装分配][src-library-market-install]
- **13.03.03 Skills 市场**。skills.sh 搜索、排行榜、安装和更新，内列官方 `magpie-setup`、`magpie-quota`、`magpie-sessions`，也支持直接输入 Git 地址。 [资料库设计][src-library] [官方技能登记][src-featured-skills]
- **13.03.04 Pi 和 Claude 插件市场**。Pi 市场提供 npm `pi-package` 的热门列表、搜索、随包回退和按 Pi 安装。Claude 插件市场选择官方仓库中可由 Library 导入的条目，也有随包快照。两者同 MCP 和 Skills 市场共用 Library 的市场入口。 [Pi 市场][src-library-market-pi] [Claude 插件市场][src-library-market-claude] [资料库设计][src-library]

### 13.04 路由器

- **13.04.01 MCP Router**。默认关闭。启用后支持的 Agent 使用 `/mcp/magpie/hub/<agent>`，有项目增减的兼容 Agent 可用带 `~<key>` 的项目入口，其他客户端用 `/mcp/magpie/hub`。以 Streamable HTTP 发布工具，按范围及逐工具权限转发，名称为 `<server>__<tool>`。支持单服务器直连例外及原因提示、按客户端工作区保存媒体、不同浏览器会话、远端 Router 后端、延迟启动、空闲回收、故障恢复及 OAuth 转发。可设 Router 名称、复制连接 JSON，或为 Cursor／VS Code 打开安装链接。CLI 可全局启停或逐服务器选择 `shared`／`direct`。 [MCP 路由器设计][src-mcp-router] [资料库命令][src-library-cli]
- **13.04.02 MCP 工具按需和代码模式**。Router 启用后，这两项默认打开，可按本机分别关闭。工具超过 10 个时，为依赖 Router 搜索的 Agent 提供 `find_tools`／`call_tool`，拥有原生工具搜索的 Agent 继续收到完整列表，其他客户端可加 `?tools=on-demand` 请求按需。沙箱 `run_code` 可组合已授权的工具并筛选结果，也可调用技能里的 `code.js`，用 `save_as` 将成功执行的代码保存成新技能。 [MCP 路由器设计][src-mcp-router] [工具按需条件][src-library-hub-ondemand] [代码模式][src-library-hub-code]
- **13.04.03 Skill Router**。默认关闭。`magpie-skills` 索引列出已分配技能和 `SKILL.md` 路径，支持逐项 `routed`／`direct`，仅手动调用的技能可直接分发。Claude Code 有 `/name` 命令兼容层，Codex、Pi、Droid 和 DeepSeek Harness 可生成仅供用户调用的占位技能。拷贝模式、共享目录和名称冲突按适配保留分发方式并显示原因。支持 CLI 开关、技能路径和会话用量识别。 [技能路由器设计][src-skill-router] [资料库命令][src-library-cli]
- **13.04.04 单服务器 MCP 转接**。`/mcp/{name}` 复用已登录的上游 OAuth，保持流式传输和原会话并可续期。`/mcp/run/{name}` 为本机 Agent 启动 Library 配置的命令服务，独立应用服务器和工具权限。 [MCP 转接实现][src-mcp-proxy]

## 14 跨 Agent 共享记忆

- **14.01 本机记忆库**。每条记忆以 Markdown 文件和 YAML 元数据存放在应用配置的 `memory/` 目录。保留手工编辑识别和 `memory.json` 迁移，索引可重建，多文件更新有日志恢复。范围为全局、项目和 Agent，项目可按 Git 身份归并 clone 及 worktree。支持用户信息、偏好、规则、参考、事实、流程和经历，有标签、来源和置顶，状态包括候选、生效、归档及被替代，也记录删除。 [记忆设计][src-memory] [本机记忆存储][src-memory-store]
- **14.02 使用入口**。Library › Memory 支持创建、编辑、搜索、按状态和范围筛选，以及批量接纳、归档、恢复和删除。`/mcp/magpie/memory`、Router、`magpie mcp memory` 的 stdio 入口及 `magpie tool memory_*` 提供 `memory_search`、`memory_save`、`memory_forget`、`memory_context`。可理解调用者及项目归属，并按工具参数搜索或保存指定项目。跨设备接入需共享网关，为符合条件的长期个人网关 Key 单独开启 Magpie Memory，可用 `magpie gateway-key memory <id> on`。 [记忆设计][src-memory] [Memory 工具][src-memory-mcp] [个人密钥授权][src-memory-key]
- **14.03 注入与摘要**。默认向已勾选接收共享指令的 Agent 分发 Memory 摘要，可在 Memory 关闭或重新开启。摘要按全局、项目与 Agent 范围及长度预算编排，优先保留重要记忆。用户在界面改动后立即发布，Agent 陆续写入的记忆由后台按日汇总发布。 [摘要发布][src-memory-publish] [记忆设计][src-memory]
- **14.04 会话提炼**。默认关闭。启用后经本网关用所选模型和推理档位提炼获准的 Agent 转录和网关会话，回看可选 7／30／90／365 天或全部，最多检查最新 400 个会话。可立即读取、停止及查看进度，每会话最多提出 5 条含用户原文引证的候选，在待复核列表中接纳或拒绝。 [提炼实现][src-memory-distill] [记忆设计][src-memory]
- **14.05 自动整理**。夜间模型整理默认关闭，开启后可自本地 03:00 起每日执行，也可立即运行及撤销最近一次。支持合并同范围重复记忆、归档过时项，保护手写及置顶内容。独立保留策略会归档超过 30 天未审核的适用候选，并清理超过保留期的适用归档和被替代记忆。 [夜间整理][src-memory-dream] [保留策略][src-memory-prune] [记忆设计][src-memory]
- **14.06 本机语义搜索**。默认关闭，开启后下载约 135 MB 的多语言 `paraphrase-multilingual-MiniLM-L12-v2` 量化模型。本机生成及缓存向量，与关键词结果融合排序，界面与 MCP 共用搜索。可查看下载和建索引进度，关闭时清理模型目录。 [本机向量模型][src-memory-embed] [记忆设计][src-memory]
- **14.07 提升与技能转化**。可接受或拒绝推荐，将跨项目反复出现的相似记忆提升为全局记忆，或把被搜索返回至少 5 次的活跃流程转为 Library Skill。 [记忆推荐][src-memory-promote] [转为技能][src-library-memory-skill] [记忆设计][src-memory]
- **14.08 外部记忆集成**。EverMe Memory 可用 `everme-memory` stdio 服务，以 Agent ID 和 Agent Token 接入默认托管地址或自定义地址。Nowledge Mem 可用 `nowledge-mem` 的本机或 Access Anywhere MCP，也有独立 Agent 接入，可把其搜索、提炼及聊天模型交给 Magpie。MCP 市场还提供 `@modelcontextprotocol/server-memory` 知识图谱服务。外部服务管理各自的记忆。异步请求 hook 文档以 PowerContext 举例说明召回和采集的接入。 [记忆设计][src-memory] [精选登记表][src-mcp-market] [外部 Hooks 示例][src-async-hooks]
- **14.09 记忆备份与跨设备合并**。加密备份及 WebDAV／S3／GitHub 同步可独立勾选 Memory，界面默认纳入。按条合并各状态的记忆、项目、拒绝与删除记录，维护手动编辑和置顶属性。删除记录保留 180 天，摘要和语义向量在各设备重建。 [记忆合并][src-memory-sync] [同步设计][src-sync]

## 15 用量、账单、额度与通知

### 15.01 统计、计算与导出

- **15.01.01 用量记录**。记录请求端 Agent 和入口 Key、请求模型／上游 ID／实际模型、Provider 和账号／Key、请求用途、输入输出 Token、缓存读写、推理 Token、花费、状态及耗时。涵盖主请求、失败尝试和识别出的搜索、媒体、分类、MCP、预热等内部用途。 [用量账本][src-usage-ledger] [网关会话及用量设计][src-gateway-sessions]
- **15.01.02 多种统计来源**。组合本机网关日志、获准读取的 Agent 文件、其他设备同步用量、插件补报、供应商外部调用和兼容客户端上报。原生记录与网关记录按调用匹配去重。总计根据客户端最终结果计算请求次数，重试的计量和原因可查。供应商测试及 API 探测可出现在请求列表，单独于用量总计展示。 [网关会话及用量设计][src-gateway-sessions] [用量账本][src-usage-ledger]
- **15.01.03 聚合与展示**。用量分总览、请求、会话和上下文四页。可按 Agent、模型、Provider、组、账号、上游 Key、入口 Key、设备和会话统计，展示请求量、缓存命中、成本、流量和 53 周活动热图。支持自然日、滚动窗口、自选日期、切日时刻及 Web 的浏览器时区，还有卡片、账号和指标的隐藏及排序。 [用量界面 API][src-usage-gui] [用量时区及查询][src-usage-api] [参考手册][src-reference]
- **15.01.04 价格及币种**。自定义价格依次匹配 `provider/model`、`provider/*`、`*/model`，随后回退到适用目录价。分别按输入、输出、缓存读和 5 分钟／1 小时缓存写计价，并处理上下文阶梯、Fast 等服务档、厂商峰谷价、Provider 和 Key 倍率及费率时段。价格区分未知和免费，按调用时间及账号／Key 归属计算。用量、合计和托盘可分别配置币种。 [覆盖优先级][src-model-prices] [Provider 计费设计][src-providers] [账本实现][src-usage-ledger]
- **15.01.05 过滤和导出**。按请求用途、模型、Agent、账号、Key、Provider、状态、来源、日期、关键词或路由 ID 查请求详情。页面及 CLI 可导出 CSV，CLI 也支持按账号及自然日、近时段筛选。 [用量界面 API][src-usage-gui] [用量时区及查询][src-usage-api] [命令入口][src-cli]
- **15.01.06 状态栏与网关查询**。为 Claude Code 提供状态栏命令，显示当前会话模型与账号额度。其他客户端可用 JSON 查询用量、请求历史、额度和重置时间。 [实际路由表][src-gateway] [命令入口][src-cli]
- **15.01.07 用量增量读取与上报**。`GET /v1/magpie/usage/requests` 可分页，或通过游标读取具有稳定行 ID 的新增、更新和删除。受限 Key 只读自己的请求。具备权限的客户端可向同一路径批量 POST 补录历史用量，经整批校验并按请求 ID 去重后入账。 [用量查询实现][src-gateway-usage] [用量上报实现][src-usage-ingest] [增量账本][src-usage-feed]
- **15.01.08 报表清除与 Provider 历史整理**。可为整体或指定 Provider 的模型设置新的报表起点。原始账本继续用于预算及额度估算。支持已删除 Provider 的历史改名、并到当前 Provider 显示及拆回，费用按实际调用归属计算。 [报表清除实现][src-usage-cleared] [用量界面 API][src-usage-gui] [Provider 计费设计][src-providers]

### 15.02 额度、余额与用量上限

- **15.02.01 订阅／套餐额度**。读取账号与 API Key 的各个周期、分模型用量窗口、额度池、重置／到期、续约、积分／额外信用及账套。可自动或仅手动查询、单卡刷新、查看采样时间和上次额度、切换剩余量／已用量以及折叠或重排。支持历史曲线、等待额度恢复 (`quota wait`)、按账号及周期限制。 [额度汇总][src-quotas] [Provider 设计][src-providers] [命令入口][src-cli]
- **15.02.02 API 套餐额度接入**。支持 GLM Coding Plan（智谱和 Z.ai）、Kimi Code、MiniMax Coding Plan、Command Code、OpenCode Go、Ollama Cloud、Mistral Vibe、StepFun Step Plan、火山方舟 Coding／Agent Plan、腾讯云 TokenHub、阿里云 Token Plan、通义千问 AI 平台 Token Plan、百度千帆 Token Plan 等适用的账号或 Key，部分计划需额外签名凭据或登录。 [套餐额度实现][src-plan-quota]
- **15.02.03 API Key 余额接入**。支持 DeepSeek、Kimi、OpenRouter、SiliconFlow、StepFun、Command Code、ModelScope、Ollama Cloud、AiHubMix 的相应余额／额度入口，以及 New API、sub2api 和旧 credit 接口等中转服务。可设置自定义余额 URL、GET／POST、JSON 字段及不同的查询凭据，也可手填美元或人民币余额并按账本估扣，设置花费上限、按日／周／月补充和多笔到期赠金。 [余额实现][src-balance] [Provider 设计][src-providers]
- **15.02.04 额度历史、限额与重置**。本机保留 45 天的额度读数与实测余额历史，支持按账号／窗口查询、估算整窗容量和显示近 14 天余额趋势。支持账号累积及窗口限制、Codex 额外信用额度的消耗顺序，以及手动用重置卡或在周额度耗尽、卡将到期时按设置自动使用。`magpie quota` 可刷新、等待恢复、看历史、调提醒和管理 Codex 重置。 [额度历史][src-quota-history] [余额历史][src-balance-history] [额度命令][src-quota-cli]

### 15.03 预热、签到和提醒

- **15.03.01 Claude／ChatGPT 窗口预热**。可在周窗口重置后预热，也可包含五小时窗口。可设每日一个或多个时间点，并为 Codex 账号单独指定时段或关闭。可查看状态并手动预热单个或全部账号。 [Claude 预热][src-claude-warmup] [Codex 预热][src-codex-warmup] [设置项][src-settings]
- **15.03.02 每日签到**。WorkBuddy、Trae CN、MiniMax Code、Qoder 和声明签到的插件。支持按服务商及账号开关、自定义时间、手动单个或全部签到、状态／奖励／连续天数／失败原因、临时活动和重试。 [签到实现][src-checkin] [订阅归属设计][src-provider-plugins]
- **15.03.03 通知**。可提示额度／余额临界值、重置前的未用额度、在用账号需要重登录、长轮次完成和首次遮盖敏感值。支持系统通知、独立的 Bark 通知渠道、自定义服务与测试推送，以及定时推送今日用量、花费与临近限额摘要。 [设置项][src-settings] [Bark 摘要][src-bark]

## 16 路由观测、请求上下文与会话历史

### 16.01 请求观测

- **16.01.01 Routing 实时视图**。按会话、Agent、Provider、组、账号及请求用途观察请求，查看上游候选、规则／意图、等待、重试、降级、最终实际模型、首 Token、Tokens/s、请求进度、缓存与成本。支持路由事件流、历史视图、连接和并发概况、冷却查看与恢复。 [路由观测 API][src-trace] [网关设计][src-routing]
- **16.01.02 Requests 明细**。查看逐次请求、尝试及返回，按日期、设备、Agent、模型、账号、Key、状态或用途细分。界面支持展开详情、相关原文或日志、导出和查看近期调用。可区分探测、自动侧调用、MCP 及主会话流量。 [用量界面 API][src-usage-gui] [网关会话及用量设计][src-gateway-sessions]
- **16.01.03 Context 检查**。查看系统指令、技能、记忆、对话、文件和工具定义及输出等 Token 组成。按 Agent 查看中位数、P90、增长、压缩与缓存，按会话查看上下文占用曲线和具体调用。可回看可用文本与回复，依据历史模拟压缩和缓存 TTL，应用或撤销「为你调优」的建议。 [上下文 API][src-context] [Agent 设计][src-agent]
- **16.01.04 原始请求归档**。可选保存到本机 `archive/` 或已配置的 S3 桶。归档包含客户端的请求及响应头和正文、上游尝试的请求及响应头，入库前处理已识别的凭据。单侧正文默认最多 32 MiB，支持容量设置、清理旧对象、预览和下载 JSON。该开关与会话录制各自配置。 [归档入口][src-archive] [网关归档实现][src-gateway-archive] [同步设计][src-sync]
- **16.01.05 OTLP**。通过 OTLP/HTTP JSON 导出请求及各上游尝试的 trace，可接入调用方的 W3C `traceparent`。模型调用的 span 可携带 Langfuse 估算成本。时长／Token 直方图、请求／回复样本或全文，以及新发生的本机会话 span 各自选择是否导出。会话适配包括 Codex、Pi、omp、Claude Code／Cowork、OpenCode 和 Gemini CLI，符合条件的本机记录与网关 trace 去重。支持自定义 collector URL、请求头、资源属性和 Langfuse 配置。 [OTLP 参考][src-otel-reference] [OTLP 实现][src-otlp]
- **16.01.06 近期请求诊断**。在内存中保留最近 40 条调用的请求和回复样本，默认单侧最多 256 KiB，供请求详情、路由和上下文查看。 [近期诊断实现][src-capture] [应用外壳设计][src-gui]

### 16.02 会话历史

- **16.02.01 本机和 WSL 会话**。读取获准的原生会话，聚合时间、标题、项目目录、模型、用量、缓存、工具、技能、子代理和上下文。可按目录、Agent、模型及日期查看列表、日统计和会话排行。新装采用逐 Agent 或统一授权，兼容已有历史缓存的旧安装。 [网关会话及用量设计][src-gateway-sessions] [会话读取入口][src-session-reads]
- **16.02.02 网关会话聚合**。按 Agent 和会话 ID 从网关账本聚合请求及重试，支持 `X-Magpie-Session`、客户端原生标头和旧 ID，归并可匹配的原生会话、子代理及分叉记录。独立网关会话可在 Web 网关模式及会话统计中查看。 [网关会话及用量设计][src-gateway-sessions] [会话管理 API][src-session-manage]
- **16.02.03 搜索和转录**。支持按标题、目录、ID、模型或发言正文搜索，跨 Agent 使用 SQLite FTS5 索引。可预览命中、展开对话、工具与子代理、读取片段及导出 Markdown。CLI `sessions search`、`sessions show` 和本机获准的 Magpie Sessions MCP `search_sessions`、`read_session` 提供相应能力。 [会话 API][src-sessions-gui] [会话 MCP][src-sessions-mcp] [命令入口][src-cli]
- **16.02.04 打开、继续和迁移**。从原项目目录恢复到兼容的 CLI 或桌面 Agent，支持选择终端、复制续接命令、Pi 会话到 omp、Claude Code 与 Codex 双向转换。Claude 项目搬迁可预览并备份，支持同一 WSL 发行版。可迁移 Codex 历史会话绑定的 Provider，支持备份和撤销。 [网关会话及用量设计][src-gateway-sessions] [Claude 会话迁移][src-session-relocation] [会话管理 API][src-session-manage]
- **16.02.05 历史维护**。按会话类型提供单条或批量移入回收站、恢复、永久删除和清空回收站。支持旧记录格式，由会话来源、可写性和是否有进行中的写入决定可用动作。 [会话管理 API][src-session-manage]
- **16.02.06 已登记的原生来源**。会话列表读取 Claude Code、Claude Desktop 的 Code／Cowork、Codex、OpenCode、Pi、Raft、Cindy、ZCode、DeepSeek Harness、Cline、Qoder、Qoder CN、Grok Build、WorkBuddy、WorkBuddy AI、CodeBuddy、Droid、omp、Cursor、Hermes、Alma、OpenMausBot、LiveAgent、Kimi Code、Antigravity CLI、Antigravity 桌面，以及相应 WSL 记录。用量还可读取 MiniMax Code 和 Devin，另有 Gemini CLI 等 Agent 的 trace。各来源支持的会话动作取决于读取器。 [会话来源入口][src-session-sources] [用量文件入口][src-session-calls] [网关会话及用量设计][src-gateway-sessions]
- **16.02.07 网关会话录制**。默认关闭，可单独启用。为有会话 ID 的请求录制客户端看到的用户、助手和工具交换，清理已识别的秘密值后存到本机。保留 7 天、总容量软上限 256 MiB，转录可读最近 128 次交换。可停止录制并清理已保存的内容。 [本机录制实现][src-session-record] [网关会话及用量设计][src-gateway-sessions]

## 17 隐私、脱敏与遥测控制

- **17.01 本地脱敏**。可开启机密及个人数据检测，在发往上游前用稳定占位符替换命中值，并在响应的文本、流式分片和工具参数中复原。支持结构化内容、保留密钥外形、重复值一致、缓存和签名兼容，以及按规则阻断请求。 [隐私说明][src-privacy] [脱敏实现][src-redact]
- **17.02 类型和自定义规则**。识别 API Key、Token、密钥、密码、邮箱、电话、身份证和银行卡等。可独立选择 SSN、护照、IBAN、生日、MAC、序列号、用户目录名、登录用户／主机、IP、存储桶。支持用户词、大小写／整词、正则规则、豁免清单及 `Mask`／`Warn`／`Block`。 [类别登记][src-redact-types] [设置项][src-settings]
- **17.03 本地检测模型与策略覆盖**。可下载并管理 OpenAI Privacy Filter 或 AstrLink Guard，补充姓名、地址、账号、密码等检测，可设目录和置信度。自动选择时默认 AstrLink Guard，符合条件时由规则检测接替。支持 Provider／网关 Key 覆盖、把命中请求交给明确允许接收原文的模型，脱敏链失效时可返回 503。 [本机检测模型][src-pii] [应用隐私说明][src-privacy] [设置项][src-settings] [脱敏实现][src-redact]
- **17.04 脱敏观察与试跑**。支持 7／30 天概览和流向、按类别及检测方式、Agent、Provider、是否拦截和关键词筛选。可试脱敏、查看单条记录和发送内容、加豁免项或清理。磁盘摘要保留 30 天，容量 100 MiB，保留类型、占位符、长度和提示字符。原值映射和近期完整发送样本驻留内存。 [脱敏界面 API][src-masking-gui] [脱敏记录][src-mask-record] [应用隐私说明][src-privacy]
- **17.05 Magpie 遥测**。发布版提供每日匿名安装与使用统计、被采用的内置 Agent／厂商／模型、市场插件及精选 MCP、合作伙伴曝光及操作计数。可细分关闭，也可通过 `DO_NOT_TRACK` 或 `MAGPIE_NO_STATS` 停止每日产品计数。第三方 Agent 自己的遥测管理见 02.02.06。 [应用隐私说明][src-privacy] [统计实现][src-stats]
- **17.06 运行时隐私选择**。分别管理订阅自动发现、本机会话访问、网关会话录制、原文归档、对自有 collector 的 OTLP、私有地址读取的允许名单等。敏感数据文件及导出有各自的权限、遮蔽和范围设置。 [应用隐私说明][src-privacy] [设置项][src-settings] [网关会话及用量设计][src-gateway-sessions]

## 18 本地备份、还原、数据迁移与同步

- **18.01 手动备份和还原**。设置页与 `magpie backup`／`magpie restore` 共用口令保护的备份文件。可按范围选取 Provider、API Key、设置、方案、Agent 模型选择、Library、Memory 和用量，明确选取后也可纳入订阅／插件登录。还原可跳过相应类别，报告结果，支持旧备份及用量合并去重。备份创建时排除 Key，恢复时会保留对应的本机 Key。 [备份命令][src-backup-cli] [备份实现][src-backup] [同步设计][src-sync]
- **18.02 定时本机备份**。默认每 24 小时检查，内容变化时生成版本，保留 7 份。可调整目录、周期及份数或立即备份。默认写去除凭据的 JSON，可另设口令加密纳入登录信息。支持列出、校验和还原备份，还原前保存当前配置快照。 [定时备份][src-auto-backup] [同步设计][src-sync]
- **18.03 跨机器同步后端**。WebDAV（如坚果云、Nextcloud）、S3 兼容存储（如 AWS、R2、B2、MinIO）或私有 GitHub 仓库保存加密同步包。S3 可配端点、区域与路径式寻址，GitHub 可选仓库、分支和目录。支持访问凭据、代理、保存不同后端的配置、防冲突写入与失败恢复。默认每 3 分钟同步，可切至 15、30、60 分钟或纯手动。 [同步设计][src-sync] [同步命令][src-sync-cli]
- **18.04 同步范围与预览**。分别选择 Provider／Key、Settings、Profiles、Agents、Library、Memory、Usage、Sign-ins，可双向按部分合并，也可设为只跟随服务器。可用口令加密的 `magpie-sync:` 文本在设备间复制连接设置。预览显示本机和服务器将被新增、移除或替换的部分。支持按预览执行、从服务器还原、撤销最近同步或还原。可修复的远端同步文件可保留旧副本后替换。 [同步设计][src-sync] [同步预览][src-sync-plan] [连接设置文本][src-sync-setup]
- **18.05 跨设备用量**。单独同步加密的逐日用量、余额及额度历史，支持来源命名、合并与去重，并可选 S3 请求归档。 [同步设计][src-sync] [用量账本][src-usage-ledger]
- **18.06 登录和插件搬迁**。可保存和同步 npm／Git 插件的安装声明、开关、选项及适用的路由配置。本地文件或目录安装的插件留在本机，插件登录可在独立的 Sign-ins 选项中纳入。加密还原时按上游凭据的生命周期处理，可保留本机专用 MCP 等资源。 [同步设计][src-sync] [插件携带规则][src-plugin-backup]
- **18.07 数据目录迁移**。「同步与备份 → 数据目录」及 `magpie data` 可查看、迁移、迁回默认位置或取消待执行的迁移。迁移在下次启动执行，配置和缓存的旧路径保留链接，Windows 支持目录联接。便携模式可使用程序旁的 `data` 或 `.portable` 标记，让配置、缓存和日志随目录走。支持环境变量指定数据位置。 [同步设计][src-sync] [目录迁移][src-data-move] [文件参考][src-reference]
- **18.08 设备独立设置**。窗口、字体、代理、端口、局域网、允许地址、HTTPS／mTLS、常驻和托盘偏好留在本机。Provider 可标记仅此设备，Agent 可关闭选型同步，或把单个同步选型恢复为本机值再选择「跟随其他电脑」。网页登录密钥在本机保存。 [同步设计][src-sync] [本机选型][src-sync-own] [桌面管理页][src-app-browser]
- **18.09 资料库资源备份与同步**。加密备份及同步可携带指令、MCP、Skills、hooks、环境变量、子代理、命令、规则、内容插件、便携的 Claude 市场与启用声明和 billion-context 配置。可从来源重取未修改的远端资源，也可按文件携带并标记超限内容。项目路径、写入归属、技能分组和链接／拷贝偏好、Router 开关、本机停用及设备专用 MCP 属于本机状态。备份排除 Key 时会去除相应 MCP 秘密值及环境变量的值。 [资料库携带格式][src-library-carry] [资料库设计][src-library] [同步设计][src-sync]

## 19 安装部署、运行设置与运维

### 19.01 安装和常驻

- **19.01.01 平台与交付**。macOS、Windows、Linux 提供 `amd64`／`arm64` 的桌面与终端产物，终端产物含 TUI、Web 和 CLI。另有 Android `arm64` 的 Termux 构建。macOS 桌面应用的打包配置声明最低 12.0，Windows 图形版依赖 WebView2，缺失时提示安装及 Web／TUI 入口。Linux 图形版依赖 GTK 3 和 WebKitGTK 4.1。提供官网下载、Shell 安装脚本、`go install`、源码构建和便携模式。脚本可按 Linux 环境选择图形版／终端版、安装适用系统依赖，也可显式选择 `--gui` 或 `--tui`，指定命令目录、代理及镜像，并校验下载的 SHA-256。脚本在 macOS 安装应用并链接命令，在 Linux 图形版登记菜单、图标和 `magpie://` 协议，Termux 默认安装到 `$PREFIX/bin`。 [构建目标][src-makefile] [macOS 打包配置][src-macos-min] [WebView2 提示][src-webview2] [安装脚本][src-install-script]
- **19.01.02 独立网关与后台服务**。`magpie serve` 单独运行，可同时提供 Web UI。`magpie daemon` 用 macOS launchd 或 Linux systemd 用户服务，支持安装、卸载、启动、停止、重启、状态及启停服务 Web 页面。Linux 可配 linger 在用户登录前启动，服务 Web 的密钥跨重启保留。桌面支持登录自启，Termux 使用 Termux:Boot。Linux TUI 自己提供网关且有接入 Agent 时，符合条件可在退出后交给系统服务或后台 `serve`。 [命令入口][src-cli] [服务部署][src-daemon-reference] [TUI 网关交接][src-tui-keep]
- **19.01.03 Docker／NAS**。GHCR 提供 Linux `amd64`／`arm64` 镜像，默认以非 root 用户运行 `serve`。`/config` 卷保留应用设置、账号登录、用量和运行时缓存。内置健康检查，支持端口映射、公开访问地址、容器内外接入、反代、Web 管理和浏览器扩展下载。容器外调用需要启用的网关 Key。提供 NAS、Compose 与 SSH 管理说明，可按具体版本或 `latest`／`daily`／`stable` 更新并复用数据卷。 [Dockerfile][src-dockerfile] [Docker 参考][src-docker-reference]
- **19.01.04 卸载和还原**。桌面「关于」、Windows「已安装的应用」、`magpie uninstall` 及安装脚本提供卸载，可恢复 Agent 原配置后移除服务、自启、快捷方式和程序文件。CLI 支持 `--yes` 与 `--keep-data`，脚本 `--uninstall` 保留数据，`--purge` 一并清除。 [卸载命令][src-uninstall-cli] [安装脚本][src-install-script] [Windows 注册][src-win-registration]
- **19.01.05 Windows 安装登记与控制台入口**。Windows 发布版首次交互安装可选目录，默认 `%LOCALAPPDATA%\Programs\magpie`。登记开始菜单、App Paths 和系统卸载入口，发布版附带供终端调用的 `magpie.com`。 [安装目录选择][src-win-install] [Windows 注册][src-win-registration] [控制台构建][src-win-launcher]
- **19.01.06 Kubernetes 部署与请求排空**。Kubernetes 部署指南提供就绪探针、滚动更新和共享卷示例，服务锁用于交接独占后台任务。持有网关的 `serve` 或 `web` 收到 `SIGTERM` 时撤销就绪并让在途请求完成，排空总时长由 `MAGPIE_DRAIN` 设置。默认普通环境 7 秒，Kubernetes 20 秒，后者包含等待 Service 摘除流量的时间。 [Kubernetes 部署示例][src-k8s-guide] [请求排空实现][src-serve-drain]
- **19.01.07 懒猫微服平台登录**。部署可使用盒子的应用域名，并通过 `MAGPIE_WEB_SIGN_IN=lazycat` 让从盒子入口访问的管理员沿用登录态打开 Web 管理页。模型客户端继续用网关 Key 接入。参考手册提供应用 manifest 示例及入口条件。 [懒猫网页登录][src-lazycat] [部署参考][src-lazycat-reference]

### 19.02 应用设置、网络和运维

- **19.02.01 设置与引导**。General、Usage、Network、Models、Privacy、Observability、Sync、Plugins、About 对应功能设置。上手卡显示模型来源、Agent 连接与可选的路由设置，可隐藏或重新打开。`⌘K`／`Ctrl+K` 搜索并定位设置，桌面可用 `⌘,`／`Ctrl+,` 打开设置。`magpie settings` 支持 `list`、`get`、`set` 和 `reset`，可查询当前值及默认值。查询支持 JSON，写入与图形界面共用设置逻辑。可设置本机名称、终端、快捷键、任务中保持唤醒或屏幕常亮，以及 Windows 上运行中的 WSL 发行版的 Agent 探测。轻量模式可在窗口关闭后延迟释放 WebView，网关和后台任务继续运行。 [桌面设置入口][src-settings-view] [保存的设置][src-settings-api] [应用外壳设计][src-gui]
- **19.02.02 网络与代理**。系统、环境、直连及自定义代理，支持命名及带认证的 HTTP／HTTPS／SOCKS 代理，也可保存核对主机指纹的 SSH 隧道代理。代理可分配给应用、插件、更新、Provider 及账号或 Key。模型上游按账号／Key、Provider、全局的优先顺序使用。支持代理与直连的出口 IP、地区和耗时对照。 [Provider 代理设计][src-providers] [SSH 代理][src-proxy-ssh] [代理诊断][src-proxy-check] [设置项][src-settings]
- **19.02.03 网关状态与管理**。`magpie status --json` 和运行时 `gateway.json` 提供监听地址、版本、PID 和服务角色，`magpie healthcheck` 提供健康检查退出码。桌面可启动、重启或接管占用中的网关。暂停时恢复接入 Agent 的原配置，恢复网关时重新接回，暂停状态跨重启及升级保留。退出前可列出仍在使用网关的 Agent，也可设为退出时恢复原配置并在下次启动时重新接入。 [应用外壳设计][src-gui] [命令入口][src-cli] [网关暂停][src-gateway-pause]
- **19.02.04 自更新**。支持手动或按周期检查、只提示、自动下载或重启、将更新提示暂藏三天和查看跨版本的多语言发行说明。`magpie update` 可只检查、指定代理或镜像、定位运行实例、等在途请求结束或立即重启。支持 `stable`、`daily`、`every`、紧急版本、站点／GitHub 更新源及自定义来源。校验版本绑定的 Ed25519 签名和 SHA-256，支持的发布版另验 Sigstore 构建来源证明，macOS 另核对应用签名团队。部分转译运行的 macOS／Windows 发行版可更新为原生 ARM64。macOS 和 Linux 在满足条件时可在更新重启中交接监听套接字。包管理器安装和容器环境会显示各自的更新方式。 [安装与更新说明][src-install-reference] [构建来源证明][src-update-attest] [监听交接][src-gui] [包管理器检测][src-update-packaged] [发布工作流][src-release]
- **19.02.05 诊断和修复**。可查看应用和服务日志的路径、尾部或跟随轮转。桌面 `app.log` 在 5 MiB 轮转并过滤常见凭据，可记录崩溃栈。本机运行的网关可导出 Go heap、CPU 和 goroutine profile，CPU 可设采样时长。配置损坏时可从有效的 `.bak` 副本读取。支持修复本机配置目录权限、单个或批量实测模型调用、出站网络和订阅桥接进程诊断，以及收集版本和运行环境供反馈。 [桌面日志][src-app-log] [命令入口][src-cli] [配置回退][src-lastgood] [目录权限修复][src-config-repair] [模型快检][src-quick-check] [反馈诊断][src-feedback]
- **19.02.06 命令行集成**。桌面「关于 → 命令行」检查受支持的 shell 能否找到 `magpie`，以及是否指向当前应用。支持添加到 PATH 或将当前应用设为终端入口，部分 shell 可直接写入对应的配置文件。 [命令行设置][src-cli-link]

## 20 官网、发布和目录的配套服务

- **20.01 多语言网站与文档**。官网首页有英语、简体中文、繁体中文、日语和德语，产品文档有英语、简体中文和日语。提供产品和 Agent／Provider 指引、开发者集成、隐私与社区入口，支持语言选择、按浏览器偏好定位、旧路径跳转及浅色、深色和 Omarchy 主题。文档支持按语言全文搜索、快捷键唤起、目录和代码复制，并提供 `llms.txt` 与 `llms-full.txt`。 [站点源码][src-site] [网站服务入口][src-site-worker] [文档搜索][src-site-search]
- **20.02 版本、更新流和镜像**。官网下载按平台和架构显示产物，可切换 Latest／Stable 及复制安装命令。Worker 提供 `/api/latest`、`/api/notes`、按版本区间取说明以及按平台和渠道下载。Daily 以每天 20:00 UTC 为界选产物齐全且提交通过 CI 的最新版本，Stable 每周选择在周一 00:00 UTC 前已发布至少三天的最新版本。紧急版本可提前进入两者。站点维护版本台账并镜像产物和证明，R2 文件支持区间下载，缺失时可回退 GitHub。 [网站服务入口][src-site-worker] [Daily 规则][src-daily] [Stable 规则][src-stable] [文件服务][src-site-files]
- **20.03 市场和公共目录**。发布动态合作伙伴／赞助链接、社区插件 GitHub 标签索引、插件 README、插件和精选 MCP 的流行度、外部图标安全代理、公共仓库与下载源的地区镜像路径。 [网站服务入口][src-site-worker] [合作伙伴目录][src-site-partners] [插件统计][src-site-plugin-stats]
- **20.04 发布和分发自动化**。仓库工作流触发 `magpie-releases` 构建、签名、公证和发布，完成后同步发布产物，另有 Docker stable／daily 镜像、发行说明镜像、原生隐私模型组件、UI 预览和验证。 [发布工作流][src-release] [工作流目录][src-workflows]
- **20.05 第三方导入链接与网页预览**。官网指南可为自定义或预设 Provider 生成网页链接、应用链接、HTML 按钮及 Markdown。`/import#…` 在浏览器从 URL 片段预览目标、模型及是否携带 Key，尝试唤起 `magpie://import`，并提供手动打开与下载入口。 [链接生成器][src-site-import-builder] [导入网页][src-site-import]
- **20.06 贡献墙**。从已发布版本所含的提交和关联反馈生成贡献者名单，展示每人的贡献记录，支持从名单退出。 [贡献墙生成][src-site-credits]

[src-accounts]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/provider/account.go#L953
[src-accounts-cli]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/cli/accounts_cli.go
[src-admin]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/admin.go#L38
[src-agent]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/docs/subsystems/agent-wiring.md
[src-agent-matrix]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/docs/reference.md#L91
[src-agent-mover]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/agent/plugged_moved.go#L20
[src-agent-registry]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/agent/agents.go#L321
[src-allow]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/allow.go
[src-archive]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/archive.go#L108
[src-async-hooks]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/docs/subsystems/gateway-request-hooks.md
[src-auto-backup]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/backup/auto.go
[src-backup]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/backup/backup.go
[src-balance]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/provider/balance.go#L50
[src-bark]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/bark_daily.go
[src-browser]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/browser.go
[src-browser-one]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/browser_one.go
[src-browser-record]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/browser_record.go
[src-browser-tools]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/browser_tools.go
[src-builtins]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/plugins/all/all.go
[src-chat-page]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/chatpage.go
[src-checkin]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/provider/checkin.go#L271
[src-claude-agent]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/agent/claude.go
[src-claude-bridge]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/docs/subsystems/claude-subscription-bridge.md
[src-claude-warmup]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/provider/claude_warmup.go
[src-cli]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/cli/main.go#L49
[src-cli-update]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/agent/cliupdate.go#L129
[src-codex-agent]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/agent/codex.go
[src-codex-gateway]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/codex_backend.go
[src-codex-warmup]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/provider/codex_warmup.go
[src-config-repair]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/config_repair.go
[src-context]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/context.go#L1036
[src-decide]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/decide.go
[src-docker-reference]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/docs/reference.md#L3791
[src-dockerfile]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/Dockerfile
[src-draw]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/draw.go
[src-embeddings]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/embeddings.go
[src-featured-skills]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/market.go#L985
[src-feedback]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/feedback.go
[src-gateway]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/gateway.go#L1107
[src-gateway-sessions]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/docs/subsystems/gateway-sessions.md
[src-group-cli]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/cli/groups_cli.go
[src-gui]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/docs/subsystems/gui-shell.md
[src-image-mcp]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/image_mcp.go
[src-import-apps]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/provider/importapps.go#L79
[src-install-reference]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/docs/reference.md#L3455
[src-library]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/docs/subsystems/library.md
[src-library-cli]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/cli/library_cli.go
[src-library-project]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/cli/library_project_cli.go
[src-makefile]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/Makefile#L15
[src-masking-gui]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/masking.go#L140
[src-mcp-market]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/market.go#L97
[src-mcp-router]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/docs/subsystems/mcp-router.md
[src-memory]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/docs/subsystems/memory.md
[src-middleware]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/docs/subsystems/gateway-middleware.md
[src-model-cli]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/cli/model_cli.go
[src-models]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/provider/models.go
[src-native]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/native.go
[src-oss-agents]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/AGENTS.md
[src-otlp]: https://github.com/yetone/magpie/tree/1ee91da9373be41c27a3f20067f019f7851dee97/internal/otlp
[src-otel-reference]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/docs/reference.md#L4360
[src-partners]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/provider/partners.go
[src-plan-quota]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/provider/planquota.go
[src-plugin-cli]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/cli/plugins_cli.go
[src-plugin-dir]: https://github.com/yetone/magpie/tree/1ee91da9373be41c27a3f20067f019f7851dee97/internal/plugin
[src-plugin-market]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/plugin/market.go
[src-plugin-page]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/plugin/page.go
[src-plugin-runtime]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/docs/subsystems/plugin-runtime.md
[src-plugin-snapshot]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/plugin/market.json
[src-plugin-tools]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/docs/subsystems/plugin-tools.md
[src-presets]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/provider/presets.go#L199
[src-presets-read]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/provider/presets.go#L870
[src-privacy]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/site/public/docs/privacy.html
[src-profile]: https://github.com/yetone/magpie/tree/1ee91da9373be41c27a3f20067f019f7851dee97/internal/profile
[src-provider-cli]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/cli/providers_cli.go
[src-provider-plugins]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/docs/subsystems/provider-plugins.md
[src-providers]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/docs/subsystems/providers-accounts.md
[src-proxy-check]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/proxycheck.go
[src-quotas]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/provider/quotas.go
[src-realtime]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/realtime.go
[src-redact]: https://github.com/yetone/magpie/tree/1ee91da9373be41c27a3f20067f019f7851dee97/internal/redact
[src-redact-types]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/redact/more.go#L42
[src-reference]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/docs/reference.md
[src-release]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/.github/workflows/release.yml
[src-retired]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/provider/migrate.go#L318
[src-routing]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/docs/subsystems/gateway-routing.md
[src-routing-names]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/cli/groups_cli.go#L154
[src-rule-cli]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/cli/groups_rules_cli.go
[src-search]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/search.go
[src-search-api]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/search_api.go#L403
[src-search-cli]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/cli/search_cli.go
[src-search-mcp]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/search_mcp.go
[src-session-calls]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/sessions/calls.go#L320
[src-session-manage]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/sessions_manage.go
[src-session-reads]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/sessions/access.go
[src-session-relocation]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/docs/session-relocation.md
[src-session-sources]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/sessions/sessions.go#L1001
[src-sessions-gui]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/sessions.go
[src-sessions-mcp]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/sessions_mcp.go
[src-settings]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/settings/settings.go#L65
[src-settings-api]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/settingsapi/settingsapi.go#L29
[src-settings-view]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/assets/app.js#L20064
[src-site]: https://github.com/yetone/magpie/tree/1ee91da9373be41c27a3f20067f019f7851dee97/site
[src-site-partners]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/site/partners.js#L46
[src-site-plugin-stats]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/site/pluginstats.js
[src-site-worker]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/site/worker.js#L93
[src-skill-router]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/docs/subsystems/skill-router.md
[src-stats]: https://github.com/yetone/magpie/tree/1ee91da9373be41c27a3f20067f019f7851dee97/internal/stats
[src-strategies]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/routes/strategies.go
[src-subscriptions]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/assets/app.js#L12722
[src-sync]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/docs/subsystems/sync-backup.md
[src-trace]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/trace.go
[src-tui]: https://github.com/yetone/magpie/tree/1ee91da9373be41c27a3f20067f019f7851dee97/internal/tui
[src-usage-gui]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/usage.go
[src-usage-ledger]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/usage/ledger.go
[src-vision-mcp]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/vision_mcp.go
[src-workflows]: https://github.com/yetone/magpie/tree/1ee91da9373be41c27a3f20067f019f7851dee97/.github/workflows
[src-wsl]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/agent/wsl.go#L472
[src-balance-history]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/provider/balance_history.go#L36
[src-budget]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/budget/budget.go#L11
[src-capture]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/capture.go#L13
[src-gateway-archive]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/archive.go#L50
[src-gateway-mode]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/gatewaymode.go#L95
[src-gateway-usage]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/usage_api.go#L55
[src-mask-record]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/maskrec/maskrec.go#L34
[src-model-prices]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/provider/models.go#L2215
[src-pii]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/pii/pii.go#L249
[src-quota-cli]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/cli/quota_cli.go#L17
[src-quota-history]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/provider/quota_history.go#L44
[src-session-record]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/sessions/gateway.go#L27
[src-usage-api]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/usageapi/usageapi.go#L91
[src-usage-cleared]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/usage/cleared.go#L11
[src-usage-feed]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/usage/feed.go#L212
[src-usage-ingest]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/usage_ingest.go#L94
[src-access-limits]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/access/limit.go#L75
[src-continuation]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/continuation.go#L3
[src-mcp-proxy]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/mcp.go#L47
[src-model-header]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/member.go#L46
[src-model-wait]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/models_wait.go#L44
[src-oneport]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/oneport.go#L24
[src-proxy-ssh]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/netproxy/ssh.go#L3
[src-request-bounds]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/request_bounds.go#L29
[src-response-state]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/prev_response.go#L40
[src-responses-compact]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/responses_compact.go#L33
[src-responses-ws]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/responses_ws.go#L37
[src-video-input]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/video_input.go#L68
[src-web-fetch]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/search_fetch.go#L36
[src-app-browser]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/apppage.go#L288
[src-app-log]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/applog/applog.go#L39
[src-backup-cli]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/cli/backup_cmd.go#L19
[src-cli-link]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/assets/app.js#L20163
[src-daily]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/site/worker.js#L845
[src-daemon-reference]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/docs/reference.md#L3717
[src-data-move]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/appdir/move.go#L197
[src-desktop-nav]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/assets/app.js#L23925
[src-gateway-pause]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/gatewaypause.go#L22
[src-gateway-port]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/port.go#L64
[src-import-preview]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/assets/app.js#L11030
[src-install-script]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/site/public/install.sh#L4
[src-join]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/join.go#L133
[src-join-config]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/access/join.go#L74
[src-k8s-guide]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/site/public/docs/zh/docker.html#L286
[src-lastgood]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/lastgood/lastgood.go#L64
[src-lazycat]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/web_lazycat.go#L49
[src-lazycat-reference]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/docs/reference.md#L3992
[src-macos-min]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/build/darwin/Info.plist#L14
[src-phone-tabs]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/assets/phonetabs.js#L1
[src-quick-check]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/assets/index.html#L455
[src-remote-window]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/remote.go#L91
[src-serve-drain]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/cli/serve_drain.go#L14
[src-site-credits]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/site/credits-cli.mjs#L110
[src-site-files]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/site/files.js#L38
[src-site-import]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/site/public/import.html#L64
[src-site-import-builder]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/site/public/docs/zh/import.html#L212
[src-site-search]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/site/public/docs-search.js#L1
[src-stable]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/site/worker.js#L774
[src-sync-cli]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/cli/webdav_cli.go#L22
[src-sync-own]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/davsync/own.go#L238
[src-sync-plan]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/davsync/plan.go#L88
[src-sync-setup]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/davsync/setuptext.go#L54
[src-tls-reference]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/docs/reference.md#L994
[src-tui-keep]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/tui/keep.go#L52
[src-tui-run]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/tui/tui.go#L162
[src-uninstall-cli]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/cli/uninstall_cli.go#L28
[src-update-attest]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/update/attest.go#L35
[src-update-packaged]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/update/packaged.go#L14
[src-web-cli]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/cli/web_cli.go#L20
[src-web-login]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/web.go#L204
[src-webview2]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/webview2.go#L35
[src-win-install]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/installdir_windows.go#L33
[src-win-launcher]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/Makefile#L129
[src-win-registration]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/shortcut/shortcut_windows.go#L22
[src-builtins-config]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/pluginrt/config.go#L126
[src-builtins-ui]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/builtins.go#L146
[src-library-bili]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/bili.go#L77
[src-library-bili-url]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/bili_url.go#L60
[src-library-borrow]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/borrow.go#L216
[src-library-carry]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/carry.go#L25
[src-library-ccswitch]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/ccswitch.go#L11
[src-library-commands]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/commands.go#L99
[src-library-content-plugin]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/plugin.go#L264
[src-library-env]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/env.go#L52
[src-library-hooks]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/hooks.go#L73
[src-library-hub-code]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/hub_code.go#L57
[src-library-hub-ondemand]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/hub_ondemand.go#L43
[src-library-instructions]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/instructions.go#L631
[src-library-market-claude]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/market_claude.go#L238
[src-library-market-install]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/market.go#L820
[src-library-market-pi]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/pimarket.go#L223
[src-library-market-repo]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/market_repo.go#L144
[src-library-mcp-on]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/mcp_on.go#L16
[src-library-mcp-signin]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/mcp_signin.go#L102
[src-library-memory-skill]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/memory_skill.go#L22
[src-library-native]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/native.go#L69
[src-library-pi]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/piext.go#L752
[src-library-project-export]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/project_export.go#L30
[src-library-project-git]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/project_git.go#L120
[src-library-project-move]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/cli/library_project_export.go#L13
[src-library-project-scope]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/project_scope.go#L31
[src-library-remote-mcp]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/bridge_mcp.go#L124
[src-library-rtk]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/rtk.go#L85
[src-library-rules]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/rules.go#L82
[src-library-skill-updates]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/skill_autoupdate.go#L23
[src-library-subagents]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/subagents.go#L119
[src-library-tabs]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/assets/plugins/library/client.js#L92
[src-library-tui]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/tui/library.go#L42
[src-memory-distill]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/memdistill/memdistill.go#L45
[src-memory-dream]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/memdistill/dream.go#L25
[src-memory-embed]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/memembed/memembed.go#L1
[src-memory-key]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/access/access.go#L1127
[src-memory-mcp]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gateway/memory_mcp.go#L39
[src-memory-promote]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/memory/promote.go#L21
[src-memory-prune]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/memory/prune.go#L15
[src-memory-publish]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/library/instructions.go#L184
[src-memory-store]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/memory/store.go#L3
[src-memory-sync]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/memory/sync.go#L16
[src-plugin-agent]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/plugin/agent.go#L10
[src-plugin-backup]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/provider/backup.go#L154
[src-plugin-discover]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/gui/assets/plugins.js#L671
[src-plugin-hooks]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/plugin/gateway.go#L20
[src-plugin-install]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/plugin/store.go#L865
[src-plugin-middleware]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/plugin/middleware.go#L15
[src-plugin-opencode]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/plugin/host.js#L1476
[src-plugin-pi]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/plugin/pi.js#L643
[src-plugin-pi-detect]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/plugin/store.go#L975
[src-plugin-registry]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/plugin/registry.go#L57
[src-plugin-updates]: https://github.com/yetone/magpie/blob/1ee91da9373be41c27a3f20067f019f7851dee97/internal/plugin/updates.go#L207
