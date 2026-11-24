# Agent wiring

mini-magpie runs on macOS and Linux. The Agent list contains Pi and the agents added by installed plugins. Any client that accepts a compatible endpoint can send requests to the gateway.

## Registration and configuration

| Concern | Implementation |
| --- | --- |
| Agent list | `All` combines the built-in Pi definition with enabled agent plugin declarations. `FindIn` resolves IDs and aliases from that list. [agents.go](../../internal/agent/agents.go) |
| Pi | The definition reads `PI_CODING_AGENT_DIR` or Pi's default home. It writes the model catalog under `providers.magpie` with the API each model uses and records the selected model and effort. [agents.go](../../internal/agent/agents.go) · [pi.go](../../internal/agent/pi.go) |
| Plugins | An agent plugin declares its ID, config path, model key and optional launch settings. Its `connect` hook returns settings for the gateway URL, key, and catalog. Its `agent.library` declaration supplies user-wide paths for instructions, MCP servers and skills, including the MCP file format. [agentplug.go](../../internal/agentplug/agentplug.go) · [plugged.go](../../internal/agent/plugged.go) · [Library](library.md) |
| Request identity | Usage matches Pi and enabled plugin agents by their declared IDs, aliases and User-Agent prefixes. A small set of gateway-only clients is also recognized by its current product name for reporting; other clients keep their product name. Retired Agent aliases are not registered, and an enabled plugin supplies its own aliases. [agents.go](../../internal/agent/agents.go) · [usage.go](../../internal/usage/usage.go) · [plugged.go](../../internal/agent/plugged.go) |

Gateway paths such as `/agent/<id>/v1` resolve through the registered client
identities. An installed, enabled Agent plugin can declare the ID or alias
used in its endpoint URL. [Gateway path handling](../../internal/gateway/transport/agentpath.go)

The OpenCode model formats at `/v1/models?format=opencode` and
`?format=opencode2` are gateway interfaces. Existing clients and plugins can
continue to request them. The desktop window can also open supported
external provider import links. [opencode_discover.go](../../internal/agent/opencode_discover.go) · [applink.go](../../internal/agent/applink.go)

Codex can send requests as an external client. Pi supplies the Library's
local project adapters. The ChatGPT (`codex`) account integration is
covered in [Providers and accounts](providers-accounts.md).

## Connection lifecycle

The Agents page and CLI set fields through `Pick`, `Apply`, and `ConnectHow`. An Agent's field determines how to write its config. `Apply` records the values Magpie wrote so later edits can be detected. `OnGateway` captures the connected agents before a port change. `Rewire` reapplies their wiring and retains the original values used for disconnect. Plug-in endpoints inside owned JSON objects participate in port changes. [applied.go](../../internal/agent/applied.go) · [rewire.go](../../internal/agent/rewire.go)

`Disconnect` puts back the original values. The stash records the keys that Magpie owns. Disabling or removing an Agent plugin calls the same restoration path. If the plugin module is unavailable, the stash supplies the recorded file format and values. An unreadable file keeps its stash for retry. [stash.go](../../internal/agent/stash.go) · [plugged_gone.go](../../internal/agent/plugged_gone.go)

`SyncCatalog` updates the connected Agents' model lists after model and provider changes. A model selected by the user remains selected while it is available. [sync.go](../../internal/agent/sync.go)

## Verification

`TestAgentRegistryPiAndPlugin` exercises the registry with Pi and a local plugin. `TestPortMovesPi` and `TestPortMovesNestedAgentPluginEndpoint` cover a gateway port change. `TestPluginOffPutsItsAgentBack` covers disabling an Agent plugin and reconnecting it. [agent_registry_test.go](../../internal/agent/agent_registry_test.go) · [rewire_test.go](../../internal/agent/rewire_test.go) · [plugged_gone_test.go](../../internal/agent/plugged_gone_test.go)
