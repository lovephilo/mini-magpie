<div align="center">

<img src="internal/gui/icon-256.png" width="112" alt="mini-magpie">

# mini-magpie

A local model gateway for Pi, Philo, OpenCode v2 and compatible clients on macOS and Linux.

**English** · [简体中文](README.zh-CN.md)

</div>

mini-magpie connects your agents to your ChatGPT subscription, providers from installed plugins, your own API endpoints, and other Magpie instances. This repository is based on the upstream Magpie project. [Upstream source](https://github.com/yetone/magpie)

## Build and run

Use the Go version in `go.mod`. Both platforms have arm64 and amd64 build targets. [Go module](go.mod)

```sh
git clone https://github.com/lovephilo/mini-magpie.git
cd mini-magpie
```

Builds embed the [checked-in agent plugins](internal/agentplug/bundled/). Only maintainers refreshing those copies with `make sync-agents` need the sibling `magpie-plugins` repository.

| Platform | Desktop build prerequisites | Build and launch |
| --- | --- | --- |
| macOS | Xcode Command Line Tools | `make app && open magpie.app` |
| Linux | C compiler, `pkg-config`, GTK 3 and WebKitGTK 4.1 development headers (`libgtk-3-dev` and `libwebkit2gtk-4.1-dev` on Ubuntu) | `make build && ./magpie app` |

For a terminal build with the web interface, run `make cli`, then `./magpie web` or `./magpie tui`. Use `./magpie serve` to run the gateway on its own.

The Release artifacts workflow builds this repository's selected revision for both architectures on each platform. Each Actions artifact contains a `.tar.gz` with the desktop build and the corresponding CLI binary. The macOS bundle is a development build. To update, rebuild from a newer revision here or replace your binaries with the corresponding archive. [Release artifacts workflow](https://github.com/lovephilo/mini-magpie/actions/workflows/release.yml)

### Docker on Linux

Build the image from this checkout and use the volume at `/config` to keep your settings. The command prints the Web UI sign-in link. Open the UI at `http://127.0.0.1:3430`.

```sh
docker build -t mini-magpie .
docker run --rm -v mini-magpie:/config \
  -p 127.0.0.1:3425:3425 -p 127.0.0.1:3430:3430 \
  mini-magpie web --addr 0.0.0.0:3430 --no-open
```

## Connect Pi, Philo or OpenCode v2

mini-magpie includes all three integrations and offers to install Pi. Install Philo (`philo`) or the Rust client for OpenCode v2 (`opencode-native`) separately.

The [official OpenCode preview](https://github.com/anomalyco/opencode/releases/tag/cli-rs-v0.1.0-preview.6) includes the `opencode` v2.5.1 server. Keep both programs in the same directory. The `opencode-ai` v1 package is for the older client.

1. Open mini-magpie with your agent installed.
2. On **Providers**, add a model source using one of the options below.
3. On **Agents**, connect your agent and pick a model. The controls appear once mini-magpie detects the program or its configuration. Start a new session to use the model. [Agent wiring](docs/subsystems/agent-wiring.md)

| Model source | How to add it |
| --- | --- |
| ChatGPT subscription | Sign in with ChatGPT under **Providers**, or run `magpie accounts add codex`. The gateway uses the Responses API for this built-in subscription. |
| Plugin provider | Install a provider plugin under **Plugins**, then set up its provider or sign in via `magpie plugin login <provider>`. |
| Your own endpoint | In **Providers**, add a custom endpoint with its API protocol, base URL, and key if required. The CLI also accepts `magpie provider add my-endpoint url=https://api.example.com/v1 key=sk-example`. |
| Remote Magpie | Add **Remote Magpie** with the other instance's address and gateway key. Its models and routing groups become available to local agents. |

Use `./magpie` in the CLI examples when running from the build directory. `magpie models` lists the available models. Pick one with `magpie pi <provider>/<model>`, `magpie philo <provider>/<model>` or `magpie opencode <provider>/<model>`. See the provider reference for configuration details. [Providers and accounts](docs/subsystems/providers-accounts.md)

## Local gateway and plugins

The gateway listens on `127.0.0.1:3425` by default and speaks OpenAI Chat, OpenAI Responses, Anthropic Messages, and Gemini. Clients that accept a compatible base URL can use it directly. For an OpenAI-compatible client, set the base URL to `http://127.0.0.1:3425/v1`. [Gateway routing](docs/subsystems/gateway-routing.md)

A routing group appears as one model to your agent and can send requests to several models, keys, or accounts. The desktop and web interfaces expose routing, usage, and privacy settings. [Gateway routing and fallback](docs/subsystems/gateway-routing.md)

Plugins can supply providers, agent integrations, or gateway middleware. An enabled local plugin with the agent ID `philo` or `opencode` takes precedence over the bundled plugin. Disable it to use the bundled version again. Browse the community registry or install a plugin from a package or local file with `magpie plugin add`. [Community plugins](https://github.com/magpie-community/plugins)

## License

[MIT](LICENSE)
