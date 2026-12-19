# Notes for coding agents

## Architecture roadmap and plugin compatibility

Before structural refactors or upstream-decoupling changes, read the
[architecture roadmap and plugin compatibility contract](docs/architecture-roadmap.md).
Official Magpie plugin ecosystem compatibility (`magpie-community/plugins`,
Bun/moejs plugin hosts, gateway extension points, and `window.magpie` UI slots)
is a hard invariant across all phases.

## Subsystem design and review

Before changing a documented subsystem, read its
[design reference](docs/subsystems/README.md) and verify the linked source.
When preparing or reviewing a PR, follow the same page's documentation update,
semantic change description, and review rules.

## Code standards

Write and review changes against the [code standards](docs/code-standards.md).

## Community PRs

Before reviewing a community PR, read [contributors](docs/contributors.md):
what stops a review for possible harm, what is closed unreviewed, and the
authors whose PRs are closed on sight.

## Lessons

Before changing code, read [LESSONS.md](LESSONS.md): what recent merged
work got wrong and the rule that would have caught it.

## mini-magpie scope

mini-magpie includes Pi's Go integration and bundles Agent plugins for
Philo and OpenCode v2 (Rust). Only Pi is offered for installation.
An enabled local plugin takes precedence over the bundled plugin with
the same Agent ID. Edit the two `agent.js` sources in `../magpie-plugins`
only. Run `make sync-agents` here and keep the generated copies under
version control. Normal builds need only this checkout. Gateway usage
and sessions use registered identities without a built-in list of
retired client aliases. See
[Agent wiring](docs/subsystems/agent-wiring.md).

ChatGPT (`codex`) is the only built-in Provider. The provider editor also
accepts custom API endpoints, installed provider plugins and Remote magpie.
Existing endpoint configurations retain the preset metadata they need for
editing. The account API uses `provider.ManagesLogins` to identify accounts
it can manage. See [Providers and accounts](docs/subsystems/providers-accounts.md).

Build and test for macOS and Linux. The Makefile and the Actions workflows
list the supported platform and architecture combinations.

## Provider plugins

The plugin host and the provider plugin integration handle sign-in, model
lists, usage and upstream requests for provider plugins. Retired built-in
subscriptions do not have their own implementations or migration paths in
mini-magpie. Plugin-specific fixes belong in the affected plugin. See the
[community plugin repository](https://github.com/magpie-community/plugins)
and the [plugin integration design](docs/subsystems/provider-plugins.md).
