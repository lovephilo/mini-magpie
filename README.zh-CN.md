<div align="center">

<img src="internal/gui/icon-256.png" width="112" alt="mini-magpie">

# mini-magpie

在 macOS 和 Linux 上为 Pi、Philo、OpenCode v2 和兼容客户端提供本地模型网关。

[English](README.md) · **简体中文**

</div>

mini-magpie 帮你把 Agent 接到 ChatGPT 订阅、已安装插件提供的服务商、自己配置的 API 端点或其他 Magpie 实例。本仓库基于上游 Magpie 项目。 [上游源码](https://github.com/yetone/magpie)

## 构建和运行

使用 `go.mod` 指定的 Go 版本。两个平台都提供 arm64 和 amd64 构建目标。 [Go 模块配置](go.mod)

```sh
git clone https://github.com/lovephilo/mini-magpie.git
cd mini-magpie
```

构建时直接嵌入[本仓库中的 Agent 插件](internal/agentplug/bundled/)。只有维护者用 `make sync-agents` 更新副本时才需要同级的 `magpie-plugins` 仓库。

| 平台 | 桌面版构建依赖 | 构建并启动 |
| --- | --- | --- |
| macOS | Xcode 命令行工具 | `make app && open magpie.app` |
| Linux | C 编译器、`pkg-config`、GTK 3 和 WebKitGTK 4.1 开发头文件（Ubuntu 中对应 `libgtk-3-dev` 和 `libwebkit2gtk-4.1-dev`） | `make build && ./magpie app` |

要构建带 Web 界面的终端版，运行 `make cli`，再运行 `./magpie web` 或 `./magpie tui`。只启动网关时，运行 `./magpie serve`。

Release artifacts 工作流从本仓库选定的源码版本构建两个平台的两种架构。每份 Actions 产物里有一个 `.tar.gz`，包含桌面版和对应架构的终端版。macOS 应用包为开发构建。升级时可从本仓库的新版本重新构建，或用对应归档里的文件替换。 [构建产物工作流](https://github.com/lovephilo/mini-magpie/actions/workflows/release.yml)

### 在 Linux 上用 Docker

从当前源码构建镜像，用 `/config` 对应的卷保存设置。命令会打印 Web 界面的登录链接。通过 `http://127.0.0.1:3430` 打开界面。

```sh
docker build -t mini-magpie .
docker run --rm -v mini-magpie:/config \
  -p 127.0.0.1:3425:3425 -p 127.0.0.1:3430:3430 \
  mini-magpie web --addr 0.0.0.0:3430 --no-open
```

## 连接 Pi、Philo 或 OpenCode v2

mini-magpie 内置这三种 Agent 的接入支持，安装推荐里只有 Pi。Philo（`philo`）和 OpenCode v2 的 Rust 客户端（`opencode-native`）需自行安装。

[OpenCode 官方预览版](https://github.com/anomalyco/opencode/releases/tag/cli-rs-v0.1.0-preview.6) 附带 `opencode` v2.5.1 服务端，请将两个程序保留在同一目录。`opencode-ai` v1 是旧版客户端。

1. 安装要使用的 Agent 并打开 mini-magpie。
2. 在 **Providers** 页用下面任一方式添加模型来源。
3. mini-magpie 检测到程序或配置后，**Agents** 页才会显示相应操作。连接 Agent 并选择模型，再启动一个新会话。 [Agent 接入](docs/subsystems/agent-wiring.md)

| 模型来源 | 添加方式 |
| --- | --- |
| ChatGPT 订阅 | 在 **Providers** 页登录 ChatGPT，或运行 `magpie accounts add codex`。网关通过 Responses API 访问内置的 ChatGPT 订阅。 |
| 插件服务商 | 在 **插件** 页安装服务商插件，再配置它提供的服务商，或用 `magpie plugin login <provider>` 登录。 |
| 自定义端点 | 在 **Providers** 页添加自定义端点，填写协议、Base URL 和所需的 Key。也可以用 `magpie provider add my-endpoint url=https://api.example.com/v1 key=sk-example`。 |
| 远程 Magpie | 添加 **远程 Magpie**，填入对方实例的地址和网关 Key，就能在本机 Agent 中使用远端的模型和路由组。 |

从构建目录运行上述命令时，用 `./magpie`。用 `magpie models` 查看可用模型，用 `magpie pi <provider>/<model>`、`magpie philo <provider>/<model>` 或 `magpie opencode <provider>/<model>` 选择模型。 [服务商和账号](docs/subsystems/providers-accounts.md)

## 本地网关和插件

网关默认监听 `127.0.0.1:3425`，支持 OpenAI Chat、OpenAI Responses、Anthropic Messages 和 Gemini。能配置兼容 Base URL 的客户端可以直接接入，例如在 OpenAI 兼容客户端中填 `http://127.0.0.1:3425/v1`。 [网关路由](docs/subsystems/gateway-routing.md)

Agent 可以把路由组当成一个模型来选，请求由网关分配到组内的模型、Key 或账号。桌面和 Web 界面可查看路由和用量、调整隐私设置。 [网关路由和回退](docs/subsystems/gateway-routing.md)

插件可以提供服务商、Agent 接入或网关中间件。启用 Agent ID 为 `philo` 或 `opencode` 的本地插件时，优先使用本地版本，禁用后恢复内置版本。可以浏览社区插件目录，也可以用 `magpie plugin add` 安装软件包或本地插件文件。 [社区插件](https://github.com/magpie-community/plugins)

## 许可证

[MIT](LICENSE)
