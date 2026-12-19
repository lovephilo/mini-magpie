# Agent wiring

mini-magpie runs on macOS and Linux. It ships Pi's Go integration and two bundled JavaScript Agent plugins, Philo and OpenCode v2. Any client that accepts a compatible endpoint can send requests to the gateway.

## Registration and configuration

| Concern | Implementation |
| --- | --- |
| Agent list | `All` combines Pi with the declarations from `agentplug.List`. Enabled plugins load in `plugins.json` order. The bundled plugins supply `philo` and `opencode` only when no enabled plugin has supplied that ID. `FindIn` resolves IDs and aliases. [agents.go](../../internal/agent/agents.go) · [agent.go](../../internal/agent/agent.go) · [agentplug.go](../../internal/agentplug/agentplug.go) |
| Detection | `DetectedIn` selects agents whose executable, configuration file or agent directory magpie finds. The Agents page shows controls for those agents. Only Pi is offered for installation. mini-magpie neither ships nor installs the Philo or OpenCode executables. [agent.go](../../internal/agent/agent.go) · [api.go](../../internal/gui/api.go) · [install.go](../../internal/agent/install.go) |
| Pi | The definition reads `PI_CODING_AGENT_DIR` or Pi's default home. It writes the model catalog under `providers.magpie` with the API each model uses and records the selected model and effort. [agents.go](../../internal/agent/agents.go) · [pi.go](../../internal/agent/pi.go) |
| Philo | `philo` reads `~/.philo/magpie.json`. The plugin supplies the OpenAI-compatible gateway, key and model catalog. `model` and `effort` set session defaults. [philo.js](../../internal/agentplug/bundled/philo.js) |
| OpenCode v2 | The Rust client `opencode-native` and its `opencode` server share the global configuration and the `opencode` Agent ID. The plugin writes `providers.magpie` and selects `magpie/<model ID>` in `model`. [opencode.js](../../internal/agentplug/bundled/opencode.js) |
| Plugins | An agent plugin declares its ID, config path, model key and optional launch settings. Its `connect` hook returns settings for the gateway URL, key, and catalog. Its `agent.library` declaration supplies user-wide paths for instructions, MCP servers and skills, including the MCP file format. [agentplug.go](../../internal/agentplug/agentplug.go) · [plugged.go](../../internal/agent/plugged.go) · [Library](library.md) |
| Request identity | Usage matches Pi and registered plugin agents by their declared IDs, aliases and User-Agent prefixes. A small set of gateway-only clients is also recognized by its current product name for reporting; other clients keep their product name. Retired Agent aliases are not registered, and an enabled plugin supplies its own aliases. [agents.go](../../internal/agent/agents.go) · [usage.go](../../internal/usage/usage.go) · [plugged.go](../../internal/agent/plugged.go) |

Maintain the two bundled modules only in `../magpie-plugins/packages/philo-magpie/agent.js` and `../magpie-plugins/packages/opencode-magpie/agent.js`. Run `make sync-agents` in mini-magpie and keep the generated [copies](../../internal/agentplug/bundled/) under version control. Normal builds embed these copies without reading the sibling repository. [Makefile](../../Makefile) · [agentplug.go](../../internal/agentplug/agentplug.go)

OpenCode v2 uses `${OPENCODE_CONFIG_DIR:-$XDG_CONFIG_HOME/opencode}` (normally `~/.config/opencode`). `agent.configEnv` names an explicit override. When `OPENCODE_CONFIG` gives an absolute path, the plugin uses it even for a new file. Otherwise `agent.preferConfig` selects the first existing file before `agent.config`, so `opencode.jsonc` takes precedence over `opencode.json`. Adding a higher-priority file during a connection leaves magpie on the file it owns until disconnect. The [Library](library.md) writes MCP servers to the same file. [plugged.go](../../internal/agent/plugged.go)

An agent plugin that reads a session default beside `agent.model` can name its key with `agent.effortKey` (for example, `effortKey: "effort"`). The Agents page offers Default and the selected model's `efforts`. Choosing Default removes the key. Switching models and refreshing the catalog leave the stored value alone. A model without that level shows Default until a compatible model is selected again. The first edit saves the original value for disconnect. The plugin should leave this key out of `connect`.

`agent.effort: true` still applies the chosen level at the gateway. The two declarations are mutually exclusive. A config default lets the agent override the level for individual sessions. [agentplug.go](../../internal/agentplug/agentplug.go) · [plugged.go](../../internal/agent/plugged.go)

Gateway paths such as `/agent/<id>/v1` resolve through the registered client
identities. A bundled or installed Agent plugin can declare the ID or alias
used in its endpoint URL. [Gateway path handling](../../internal/gateway/transport/agentpath.go)

The gateway serves `/v1/models?format=opencode` and `?format=opencode2`.
The bundled OpenCode plugin sets `modelsFormat: "opencode2"` to receive
its catalog as ordered `{ id, entry }` pairs in `connect`. [opencode_discover.go](../../internal/agent/opencode_discover.go) · [opencode_models.go](../../internal/gateway/opencode_models.go)

The desktop window can also open supported external provider import links. [applink.go](../../internal/agent/applink.go)

Codex can send requests as an external client. Pi supplies the Library's
local project adapters. The ChatGPT (`codex`) account integration is
covered in [Providers and accounts](providers-accounts.md).

## Connection lifecycle

The Agents page and CLI set fields through `Pick`, `Apply`, and `ConnectHow`. An Agent's field determines how to write its config. `Apply` records the values Magpie wrote so later edits can be detected. `OnGateway` captures the connected agents before a port change. `Rewire` reapplies their wiring and retains the original values used for disconnect. Plug-in endpoints inside owned JSON objects participate in port changes. [applied.go](../../internal/agent/applied.go) · [rewire.go](../../internal/agent/rewire.go)

`Disconnect` puts back the original values. The stash records the keys that Magpie owns. Disabling or removing an installed Agent plugin calls the same restoration path. If it supplied `philo` or `opencode`, the registry falls back to the bundled plugin. If the plugin module is unavailable, the stash supplies the recorded file format and values. An unreadable file keeps its stash for retry. [stash.go](../../internal/agent/stash.go) · [plugged_gone.go](../../internal/agent/plugged_gone.go)

`SyncCatalog` updates the connected Agents' model lists after model and provider changes. A model selected by the user remains selected while it is available. [sync.go](../../internal/agent/sync.go)

## Verification

`TestPluggedConfigEffort` covers a plugin's session default, model changes, catalog sync and restoration. [plugged_test.go](../../internal/agent/plugged_test.go)

`TestAgentRegistryWithLocalPlugin` exercises the registry with Pi, both bundled plugins and a local plugin. [agent_registry_test.go](../../internal/agent/agent_registry_test.go)

To check registration, OpenCode v2 and local overrides, run the following in the [test sandbox](provider-plugins.md#verification) and check that all three tests run.

```sh
go test -v ./internal/agent -run '^(TestAgentRegistryWithLocalPlugin|TestBundledOpenCode|TestBundledAgentOverride)$'
```

`TestPortMovesPi` and `TestPortMovesNestedAgentPluginEndpoint` cover a gateway port change. `TestPluginOffPutsItsAgentBack` covers disabling an Agent plugin and reconnecting it. [rewire_test.go](../../internal/agent/rewire_test.go) · [plugged_gone_test.go](../../internal/agent/plugged_gone_test.go)
