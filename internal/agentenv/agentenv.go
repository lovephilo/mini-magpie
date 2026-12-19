// Package agentenv names the environment variables through which an agent
// really installed on this machine reaches magpie: the one list a test
// sandbox clears, so that a test meets only the agents it put there itself.
//
// A sandbox fakes magpie's own folders through HOME, USERPROFILE and the XDG
// variables (appdir decides those), and an agent's folder through the
// variable that agent's own CLI reads before it falls back to its folder in
// the home, such as CODEX_HOME and PI_CODING_AGENT_DIR.
// Any one of them left over from the developer's shell points magpie at a
// real agent, whose sessions and settings a test then reads — and, where
// magpie writes what it wires, writes into (#522).
//
// Each package keeps its own sandbox, because a test in internal/sessions
// cannot import internal/agent, which imports it, to ask which variables
// there are; this is the list they all clear. A name here is one magpie
// reads, and TestVarsAreRead says so, so a variable magpie stopped reading
// does not linger — that is how GEMINI_CLI_HOME and OPENCODE_CONFIG came to
// be cleared by a sandbox while OPENCODE_CONFIG_DIR, the one magpie reads,
// was not. What is deliberately not here: APPDATA and LOCALAPPDATA, Windows'
// folders rather than an agent's, which a sandbox sets to a folder of its
// own instead of clearing.
package agentenv

// Vars are the variables, by the agent they belong to. A sandbox clears all
// of them, and sets back the ones its own fixtures need.
var Vars = []string{
	// ChatGPT sign-in
	"CODEX_HOME",
	// Pi config and sessions
	"PI_CODING_AGENT_DIR", "PI_CODING_AGENT_SESSION_DIR",
	// OpenCode v2 global config and optional override file
	"OPENCODE_CONFIG_DIR", "OPENCODE_CONFIG",
	// Bun install dir
	"BUN_INSTALL",
	// the skills CLI's lock ($XDG_STATE_HOME/skills/.skill-lock.json), which
	// the Library groups skills by; the desktop app has it from the login shell
	"XDG_STATE_HOME",
	// nvm's and fnm's folders, which hold the Node versions an agent's CLI
	// is installed under, and which of them a terminal uses
	"NVM_DIR", "FNM_DIR",
	// mise's and asdf's folders, whose shims stand for an agent's CLI and
	// whose installs hold the Node versions it is under
	"MISE_DATA_DIR", "ASDF_DIR",
	// cargo's folder, whose bin holds an rtk cargo installed: the Library
	// finds rtk there and upgrades it with cargo (cargoBins)
	"CARGO_HOME",
}

// NotPaths are the Vars that name no folder or file under the working
// folder: a server's address or a secret.
var NotPaths = map[string]bool{}
