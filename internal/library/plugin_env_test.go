package library

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// copyTree copies testdata's plugin into a folder of the test's own.
func copyTree(t *testing.T, from string) string {
	t.Helper()
	to := filepath.Join(t.TempDir(), filepath.Base(from))
	err := filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		r, _ := filepath.Rel(from, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(to, r), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, r), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return to
}

// ponytail's hooks read CLAUDE_PLUGIN_ROOT from Node's process.env, which
// only Claude Code's plugin runtime sets: given as written, each start of
// the agent printed Node's TypeError (@AXmake110 on X). Its hooks.json is
// the published file's bytes.
func TestPluginHookReadsRootFromItsProgram(t *testing.T) {
	node, _ := exec.LookPath("node")
	sh, _ := exec.LookPath("sh")
	h := sandbox(t)
	src := copyTree(t, filepath.Join("testdata", "ponytail"))

	res := ok(t)(InstallPlugins(src, nil, nil))
	if len(res.Installed) != 1 || res.Installed[0] != "ponytail" {
		t.Fatalf("installed: %+v", res)
	}
	root := filepath.Join(Dir(), "plugins", "ponytail")
	lit := "'" + filepath.ToSlash(root) + "'"

	l := loaded(t)
	for _, want := range []struct{ event, matcher, script string }{
		{"claude:SessionStart", "startup|resume|clear|compact", "ponytail-activate.js"},
		{"claude:SubagentStart", "", "ponytail-subagent.js"},
		{"prompt", "", "ponytail-mode-tracker.js"},
	} {
		hook := importedHook(t, l, "ponytail", want.event)
		if hook.Matcher != want.matcher || hook.Timeout != 15 || !strings.Contains(hook.Command, want.script) ||
			strings.Contains(hook.Command, "CLAUDE_PLUGIN_ROOT") || !strings.Contains(hook.Command, "require('path').join("+lit+".split(") {
			t.Errorf("%s: %+v", want.event, hook)
		}
	}

	// and it runs, with no CLAUDE_PLUGIN_ROOT in its environment
	if node == "" || sh == "" || runtime.GOOS == "windows" {
		t.Log("no node or sh here: the command isn't run")
		return
	}
	write(t, filepath.Join(root, "hooks", "ponytail-activate.js"), "console.log('ponytail on')\n")
	start := importedHook(t, l, "ponytail", "claude:SessionStart").Command
	cmd := exec.Command(sh, "-c", start)
	cmd.Env = []string{"PATH=" + filepath.Dir(node), "HOME=" + h}
	out, err := cmd.CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "ponytail on" {
		t.Fatalf("the hook as written: %v\n%s", err, out)
	}
}

// What a magpie before this wrote, process.env.CLAUDE_PLUGIN_ROOT as it was,
// is resolved at the next sync, with nothing installed again.
func TestPluginHookWrittenBeforeIsResolved(t *testing.T) {
	sandbox(t)
	src := copyTree(t, filepath.Join("testdata", "ponytail"))
	ok(t)(InstallPlugins(src, nil, nil))
	root := pluginDir("ponytail")
	lit := "'" + filepath.ToSlash(root) + "'"
	marker := filepath.Join(root, "local.txt")
	write(t, marker, "local file\n")

	// Recreate the reference an earlier version persisted in library.json.
	before := read(t, path())
	old := strings.ReplaceAll(before, inJSON(lit), "process.env.CLAUDE_PLUGIN_ROOT")
	if old == before {
		t.Fatalf("the saved definitions don't contain %s", lit)
	}
	write(t, path(), old)
	ok(t)(Sync())

	// Read the persisted result directly so load's repair cannot mask it.
	var l Library
	if err := json.Unmarshal([]byte(read(t, path())), &l); err != nil {
		t.Fatal(err)
	}
	start := importedHook(t, &l, "ponytail", "claude:SessionStart")
	if strings.Contains(start.Command, "CLAUDE_PLUGIN_ROOT") || strings.Count(start.Command, "ponytail-activate.js") != 1 || !strings.Contains(start.Command, lit) {
		t.Errorf("stored hook after sync: %+v", start)
	}
	if read(t, marker) != "local file\n" {
		t.Error("sync replaced the installed plugin")
	}
}

func TestPluginEnvRefsEachSpelling(t *testing.T) {
	sandbox(t)
	root, data := filepath.ToSlash(pluginDir("p")), filepath.ToSlash(pluginData("p"))
	nr, nd := pluginDir("p"), pluginData("p")
	for _, c := range []struct{ in, want string }{
		{`node -e "require(process.env.CLAUDE_PLUGIN_ROOT + '/a.js')"`, `node -e "require('` + root + `' + '/a.js')"`},
		{`node -e 'require(process.env.CLAUDE_PLUGIN_ROOT + "/a.js")'`, `node -e 'require("` + root + `" + "/a.js")'`},
		{`node -e "x(process.env['CLAUDE_PLUGIN_DATA'])"`, `node -e "x('` + data + `')"`},
		{`bun -e "x(Bun.env.CLAUDE_PLUGIN_ROOT)"`, `bun -e "x('` + root + `')"`},
		{`deno eval "x(Deno.env.get('CLAUDE_PLUGIN_ROOT'))"`, `deno eval "x('` + root + `')"`},
		{`python3 -c "import os; x(os.environ['CLAUDE_PLUGIN_ROOT'])"`, `python3 -c "import os; x('` + root + `')"`},
		{`python3 -c "import os; x(os.environ.get('CLAUDE_PLUGIN_DATA', '/tmp'))"`, `python3 -c "import os; x('` + data + `')"`},
		{`python3 -c 'import os; x(os.getenv("CLAUDE_PLUGIN_ROOT"))'`, `python3 -c 'import os; x("` + root + `")'`},
		{`ruby -e "x(ENV['CLAUDE_PLUGIN_ROOT'])"`, `ruby -e "x('` + root + `')"`},
		{`& "$env:CLAUDE_PLUGIN_ROOT\a.ps1"`, `& "` + nr + `\a.ps1"`},
		{`& "${env:CLAUDE_PLUGIN_DATA}\a.ps1"`, `& "` + nd + `\a.ps1"`},
		{`"%CLAUDE_PLUGIN_ROOT%\a.cmd"`, `"` + nr + `\a.cmd"`},
		// sh's own spellings are pluginSub's, and a longer name isn't one
		{`"${CLAUDE_PLUGIN_ROOT}"/a.sh $CLAUDE_PLUGIN_DATA`, `"${CLAUDE_PLUGIN_ROOT}"/a.sh $CLAUDE_PLUGIN_DATA`},
		{`node -e "x(process.env.CLAUDE_PLUGIN_ROOTS)"`, `node -e "x(process.env.CLAUDE_PLUGIN_ROOTS)"`},
	} {
		if got := pluginEnvRefs(c.in, "p"); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.in, got, c.want)
		}
	}
}

// A command server is given both variables, as Claude Code gives them; a
// subagent's prompt and a skill's SKILL.md have ${CLAUDE_PLUGIN_ROOT}
// resolved, as Claude Code resolves it in their Markdown.
func TestPluginPartsGetItsFolders(t *testing.T) {
	h := sandbox(t)
	setPiVersion(t, "1.4.0")
	src := filepath.Join(t.TempDir(), "kit")
	write(t, filepath.Join(src, ".claude-plugin/plugin.json"), `{"name":"kit"}`)
	write(t, filepath.Join(src, ".mcp.json"), `{"mcpServers":{"kit-db":{"command":"node","args":["-e","require(process.env.CLAUDE_PLUGIN_ROOT+'/db.js')"]},"kit-web":{"url":"https://example.com/mcp"}}}`)
	write(t, filepath.Join(src, "agents/helper.md"), "---\nname: helper\ndescription: Helps\n---\nRun ${CLAUDE_PLUGIN_ROOT}/bin/help.\n")
	write(t, filepath.Join(src, "skills/use/SKILL.md"), "---\nname: use\ndescription: Use it\n---\nRun `${CLAUDE_PLUGIN_ROOT}/bin/use`.\n")
	ok(t)(InstallPlugins(src, nil, []string{"pi"}))
	root, data := pluginDir("kit"), pluginData("kit")

	l, err := load()
	if err != nil {
		t.Fatal(err)
	}
	db, web := l.server("kit-db"), l.server("kit-web")
	if db == nil || db.Env["CLAUDE_PLUGIN_ROOT"] != root || db.Env["CLAUDE_PLUGIN_DATA"] != data {
		t.Errorf("command server: %+v", db)
	}
	if web == nil || len(web.Env) != 0 {
		t.Errorf("a URL server has no process: %+v", web)
	}
	if s := l.subagent("helper"); s == nil || s.Bundle != "kit" || s.Prompt != "Run "+root+"/bin/help." {
		t.Errorf("subagent: %+v", s)
	}
	if s := read(t, filepath.Join(h, ".pi/agent/skills/use/SKILL.md")); !strings.Contains(s, "Run `"+root+"/bin/use`.") {
		t.Errorf("Pi's skill:\n%s", s)
	}
	entries := piServers(t, filepath.Join(h, ".pi/agent/mcp.json"))
	env, _ := entries["kit-db"]["env"].(map[string]any)
	if env["CLAUDE_PLUGIN_ROOT"] != root || env["CLAUDE_PLUGIN_DATA"] != data {
		t.Errorf("Pi's server env: %+v", env)
	}
	if web := entries["kit-web"]; web["url"] != "https://example.com/mcp" || web["env"] != nil {
		t.Errorf("Pi's URL server: %+v", web)
	}
}
