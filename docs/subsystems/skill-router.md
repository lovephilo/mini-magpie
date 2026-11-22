# Skill router

With the Library's switch "Skill router" on, eligible skills for Pi and for Agent plugins with a declared skills folder are listed in one skill, `magpie-skills`. Its SKILL.md gives each skill's description and the path of its own SKILL.md, which the agent reads when a task fits. The switch is off by default. The [Library](library.md) owns the skills and their assignments.

## Responsibilities and sources of truth

| Part | Responsibility | Source |
| --- | --- | --- |
| Switch | `Library.SkillRouter` (`skillRouter` in library.json), this computer's alone: a sync doesn't carry it. `SetSkillRouter` sets it through `change`, so every agent is written again at once. The page posts `skills/router` `{on}`; the CLI is `magpie library skill router on\|off`. | `SetSkillRouter` in [`skill_router.go`](../../internal/library/skill_router.go); `skills/router` in [`gui/library.go`](../../internal/gui/library.go); [`library_cli.go`](../../internal/cli/library_cli.go) |
| Direct | `Skill.Router == "direct"` (`SkillDirect`) gives the skill its individual entry. Sync carries this setting with the skill's assignments. The page posts `skills/router-direct` with `name` and `on`. The CLI is `magpie library skill router <name> routed\|direct`. | `SkillRouterHow`; `Skill.Router` in [`skills.go`](../../internal/library/skills.go), [`carry.go`](../../internal/library/carry.go) |
| What is listed | `routedFor`: each skill ticked for the agent (or for an agent reading the same folder), but one kept direct, one whose SKILL.md sets `disable-model-invocation` (for the user to type, which a listed skill can't be: `routable`), one the agent finds in `~/.agents/skills` anyway, one blocked, and one where the agent has its own entry by that name. Each of these keeps its own link. | `routedFor`, `routable` |
| Who keeps their links | An agent whose folder can't take the router keeps every link, and `AgentView.SkillRouter` says why (`routerWhy`): `copies` (the target receives copies), `liveagent` (the target uses only the skills picked in its own list), `shared` (its folder is `~/.agents/skills`, which other agents read too), `taken` (a Library skill is called magpie-skills), `own` (the folder has a magpie-skills of the user's). `on` when it is given the router. | `routerWhy` |
| Entry | `placeRouter` writes `routerDir(t.Skills)` (`<settings dir>/skill-router/<sha256 of the folder's real path, 6 bytes>/`): its SKILL.md and, under `.skills/`, a link to each listed skill's folder. The folder's entry `magpie-skills` is a link to it (`routerOurs` knows magpie's by where it leads). `Applied.Router` records it; with nothing listed, the entry and its folder go. | `placeRouter`, `writeRouter`, `routerOurs` |
| Skill stubs | Pi can still offer a routed skill as `/skill:name` through a user-only stub. `placeStubs` links `stubsDir(t.Skills)/<name>` (`routerDir` + `-slash`) into Pi's skills folder. The stub's SKILL.md keeps the name, description and optional `argument-hint`, sets `disable-model-invocation: true` and points to the skill's SKILL.md. `slashFor` skips skills with `user-invocable: false` and skips stubs when another target that puts them in its prompt reads the same folder. Agent plugins receive the router and any direct skills through their declared skills folders. `dropStubs` withdraws old stubs before writing individual links, and `routerOurs` excludes stubs from imported skills. | `slashAgent`, `slashFor`, `placeStubs`, `dropStubs`, `stubText` |
| SKILL.md | Front matter `name: magpie-skills` and a description of at most 1024 bytes (`routerDescMax`), naming the skills with as much of each description as fits, cut on a whole character (`routerDesc`). The body gives each skill's whole description and the path of its SKILL.md through the agent's own folder (`<skills>/magpie-skills/.skills/<name>/SKILL.md`), and for a skill with a `code.js` (`hasCode`) the line ``With code: `skills.<name>(args)` in run_code``, after a paragraph that says the [MCP router](mcp-router.md)'s `run_code` runs it, calling the router's tools. The hidden `.skills` folder keeps listed skills out of recursive discovery. | `writeRouter`, `routerDesc` |
| Older router records | A skill target processed by `placeRouter` withdraws old slash-command files in `Applied.RouterCommands` while their hashes still match. Edited files are kept. `Applied.RouterRules` remains readable as saved ownership data. | `removeRouterCommands` in [`skill_router.go`](../../internal/library/skill_router.go), [`library.go`](../../internal/library/library.go) |
| GUI | At the top of the Library's Skills tab, under its intro and over the install card and the skill list (the owner, 11-21: at the list's foot it went unfound): a row "Skill router" with its switch (`.lib-skillrouter`, `.lib-switch`), and with it on, one line for each reason an agent keeps its own links, naming those agents (`.lib-hub-why[data-why]`). `none` is an agent whose folder takes the router but has no skill listed (`AgentView.SkillRouter`, `routerNone`: nothing ticked for it, or each kept direct), and `found` names the agents whose own folder holds skills the library lacks, which the router can't list and each stays in the prompt. Each skill the router may list has a button (`.lib-routedirect`, `aria-pressed`) that keeps it out of the router or lists it again; a skill kept out shows "Not through the router" (`.lib-direct`). | `skillRouterPart` in [`plugins/library/client.js`](../../internal/gui/assets/plugins/library/client.js) |
| Sessions | In Pi's local session history, reading `…/magpie-skills/.skills/<name>/SKILL.md` records a use of `<name>`. `state.tool` omits `magpie-skills` itself from skill counts. | `piSkillRead` in [`pi.go`](../../internal/sessions/pi.go), `state.tool` in [`sessions.go`](../../internal/sessions/sessions.go) |

## Runtime path

1. The user turns the switch on. `change` saves library.json and runs the sync for every agent.
2. For each eligible skills folder, `syncSkills` selects the routed skills and the Pi stubs. It withdraws stubs that are no longer selected, writes the individual entries, and calls `placeRouter` to write `magpie-skills` and its stubs.
3. The agent starts with `magpie-skills` in its skill list and follows it to the matching SKILL.md. Files named by that skill are in the same folder as its SKILL.md.

## Constraints and failure behavior

- An agent reads its skills when it starts: a change reaches a running agent on its next start.
- A skill kept direct retains its individual entry for the agent's own picker. Skills marked `disable-model-invocation: true` keep their individual entries.
- The user's own `magpie-skills`, in the folder or in the Library, is never written over. The agent keeps every link, and the page says why (`own`, `taken`).
- Turning the switch off restores the individual entries and withdraws the router links, stubs and their generated folders.
- A skill's code runs only in the MCP router's `run_code`, so with the MCP router off, or the agent given no tool, it is a skill to read and follow as any other; the agent can still run its `code.js` itself. A script `run_code` saves (`save_as`) is a skill of the user's like one made on the page, listed by the router on the next sync.
- Reading a listed skill's files follows the agent's own filesystem permissions.

## Verification

```sh
go test -tags nogui ./internal/library -run 'SkillRouter|RouterDesc|HubSkills|HubSaveSkill|SkillSource' -count=1
go test -tags nogui ./internal/sessions -run '^TestPiSkillRead$' -count=1
node --test internal/gui/tests/skill-router.test.cjs
```

`TestSkillRouter` covers routing, direct skills, switch-off, and cleanup of recorded command files while preserving edits and existing permission settings. `TestSkillRouterSlash` covers Pi stubs, plugin skill folders, `user-invocable: false` and restoration of individual links.
