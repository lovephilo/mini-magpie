# Integrating your app or agent with magpie

For developers of an AI app, agent or client who want it to work well with
magpie. There are three levels, from no work on magpie's side to a row of
your own on the Agents page. The web version is
<https://usemagpie.ai/docs/integrate>.

| You want                                              | Route                          | Change to magpie |
| ----------------------------------------------------- | ------------------------------ | ---------------- |
| Your app's requests served by magpie, counted under its own name in Usage | [Talk to the gateway](#1-talk-to-the-gateway) | none |
| A row on the Agents page: detected, its model picked there, put back on disconnect | [An agent plugin](#2-a-row-on-the-agents-page) | none |
| A new model source (a subscription, a vendor), or rewriting requests | [A plugin](#3-plugins) | none |

## 1. Talk to the gateway

magpie runs a local LLM gateway. Every model the user has in magpie
(subscriptions, API keys, local models, routing groups) is served there
under one id each, so your app needs one provider entry, not one per
vendor.

**Find it.** The gateway listens on `127.0.0.1:3425`, or on the port in
`port` of magpie's `settings.json` (`~/.config/magpie/settings.json`, the
same path under the user's folder on Windows; `$XDG_CONFIG_HOME/magpie`
when that is set). `GET /api/hello` answers
`{"name":"magpie","version":"…"}` when it is magpie. Read that file, never
write it. magpie must be running (the app or `magpie serve`). An app that
finds nothing there should offer its own providers as usual.

**Endpoints.** Requests go straight through when the vendor speaks your
API, and are translated otherwise, streaming, tool calls, images and
reasoning included:

| Path | API |
| ---- | --- |
| `/v1/chat/completions` | OpenAI Chat Completions |
| `/v1/responses` | OpenAI Responses |
| `/v1/messages`, `/v1/messages/count_tokens` | Anthropic Messages |
| `/v1beta/models/{model}:generateContent` (and `:streamGenerateContent`) | Google Gemini |
| `/v1/models` | the catalog |

So the base URL is `http://127.0.0.1:<port>/v1` for an OpenAI client and
`http://127.0.0.1:<port>` for an Anthropic or Gemini one.

**The key names your app.** On this machine the gateway takes any key.
Send `magpie-<your-app-id>` (`Authorization: Bearer magpie-acme`, or
`x-api-key`) and every call is counted as `acme` in Usage, the Requests
log and the routing rules that match on agents. Without it, magpie counts
the call by the first word of your `User-Agent` (`Acme/1.4 (darwin)` is
`Acme`); an SDK's own User-Agent (`OpenAI/JS …`, `ai-sdk/…`) would count it
as that SDK. From another computer (Settings → Network and sharing → Share on local network) the
key must be one of the user's gateway keys, and the User-Agent names your
app.

**Models.** `GET /v1/models` lists what the user has turned on: `id`
(`provider/model`, or a routing group's name, which you send as it is),
`display_name`, `owned_by` (the provider), `reasoning` and
`supported_reasoning_levels` (`[{"effort":"low"},…]`, and the same as
plain names in `reasoning_levels`), `context_window`
and `max_output_tokens` when known, `modalities` when magpie knows whether
it takes images. List them from there rather than shipping a list: the
user adds and removes providers in magpie. Reasoning is asked in your
API's own field (`reasoning_effort`, `reasoning.effort`, Anthropic's
`thinking` or `output_config.effort`). `?format=text` gives the ids one a
line. The list holds chat models only. Ask for image, video, embedding
and rerank models with `?kind=image,video,embedding,rerank` (or
`?kind=chat,image`, any of them, or `?kind=all`). Each of them is marked
`"kind": "image"`, `"video"`, `"embedding"` or `"rerank"` and goes to
`/v1/images/generations`, `/v1/videos`, `/v1/embeddings` or `/v1/rerank`,
never to a chat route. Cherry Studio, which can't ask and tells an image
or embedding model from a chat one by its id, is listed every kind.

**A vendor's own fields.** `/v1/images/generations` and `/v1/videos`
take OpenAI's fields and pass the others on to a vendor that takes them:
Volcengine Ark's `content` (reference video and audio, `draft_task`),
`ratio`, `resolution`, `duration: -1`, `tools`, `watermark`,
`sequential_image_generation` and the rest. A video's answer carries
Ark's own fields too (`content.last_frame_url`, `usage`, `resolution`).
For the rest of a vendor's API use
`/v1/magpie/native/<provider>/<path>`: GET, POST, PUT, PATCH or DELETE,
with `<path>` joined to the provider's host (not its base URL), sent and
answered in the vendor's own shape on the user's key for that provider,
a stream as it comes. So Ark's task list is `GET
/v1/magpie/native/ark/api/v3/contents/generations/tasks`. It serves a
provider added with an API key, not a subscription or sign-in. Ark's
short paths (`images/generations`, `contents/generations/tasks[/<id>]`)
still work under the key's base. It takes the same gateway key as every
route, and a key held to models, accounts or a budget is refused it.

**Optional.** Send `X-Magpie-Session: <id>` with a conversation's requests
and `GET /v1/magpie/route?session=<id>` says which model a routing group
picked for the turn and the fallbacks it tried, before the first token
(long-poll with `after=<seq>&wait=<s>`). `GET /v1/magpie/quotas` lists the
user's subscription allowances, and `GET /v1/magpie/usage` and
`/v1/magpie/usage/requests` the Usage page's numbers and its requests
(with `session`, and `subagent`/`parent_agent` for a Claude Code
subagent's call). They answer only this machine, or another with a gateway
key; a key held to a budget, models or accounts sees its own calls and
routes alone, and is refused the quotas unless its owner lets it see
those of what it may use (`magpie gateway-key quotas <id> on`, #2216;
its own limit, and what holds it, is `GET /v1/magpie/limit`).
To keep a ledger of your own, read the requests as changes with `GET
/v1/magpie/usage/requests?cursor=start` (stable `id`s, the vendors' ids
under `original_ids`, `next_cursor`; `cursor=now` for what comes after).
Calls your app makes to its vendor itself can be reported with `POST
/v1/magpie/usage/requests` (one record or up to 5000 a post, in
`usage.jsonl`'s shape, each with a `rid`; past times are kept, so a
history can be backfilled). They show on the Usage page as reported, and
never count against a key's limit. [Connecting anything else](reference.md#connecting-anything-else)
has the details.

**Keep the user's providers.** Add magpie as one more provider (named
Magpie) beside the ones the user set up in your app, rather than replacing
them, so turning magpie off is picking another provider.

## 2. A row on the Agents page

mini-magpie includes Pi's integration and two [Agent plugins](reference.md#agent-plugins),
[Philo](../internal/agentplug/bundled/philo.js) and
[OpenCode v2](../internal/agentplug/bundled/opencode.js). To add your app,
declare its ID, executable, configuration path, model key and optional
launch settings in a plugin. Its `connect` hook returns the settings for
the gateway URL, key and models.

Once magpie detects the executable or configuration, the Agents page
shows the controls for your app. The user can pick a model and disconnect
there or from the CLI. Disconnect restores the settings magpie owns.
[Agent wiring](subsystems/agent-wiring.md) describes the lifecycle.

## 3. Plugins

Users install plugins from Settings → Plugins or with `magpie plugin add <package>`.
Agent plugins add local clients. Provider plugins add sources of models and
handle sign-in and upstream requests. Gateway middleware handles requests and
replies as they pass through Magpie. [Plugin guide](reference.md#plugins)

## Import links

- `magpie://import` links add a *provider* (a source of models, with its
  key), not an agent or an app; see [Import links](reference.md#import-links).

Questions, or an adapter you'd like to discuss first: open an issue at
<https://github.com/yetone/magpie/issues> or ask on
[Discord](https://discord.gg/vGSnD3ZKQF).
