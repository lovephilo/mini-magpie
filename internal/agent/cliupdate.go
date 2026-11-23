package agent

// Pi's command-line program is kept up to date from the Agents page with
// the package manager that installed it (npm, bun, pnpm or Homebrew).
// When the installation source is unknown, only the version is shown.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/lovephilo/mini-magpie/internal/lazyre"
	"github.com/lovephilo/mini-magpie/internal/netproxy"
	"github.com/lovephilo/mini-magpie/internal/proc"
	"github.com/lovephilo/mini-magpie/internal/source"
	"github.com/lovephilo/mini-magpie/internal/update"
)

// CLI is what magpie knows of an agent's command-line program.
type CLI struct {
	Version string `json:"version,omitempty"`
	// Latest is the newest there is, from where it would be updated:
	// Homebrew's for one Homebrew installed, npm's otherwise
	Latest string `json:"latest,omitempty"`
	// Via is what updates it: npm, bun, pnpm or brew; "" when the source
	// cannot be identified.
	Via string `json:"via,omitempty"`
	// Command is the update as a person would type it
	Command string `json:"command,omitempty"`
	// Update: Latest is after Version, and magpie knows how to get it
	Update bool `json:"update,omitempty"`
	// App is the version of the agent's desktop app installed beside it
	// (the Codex app, AppVersion); shown even with no CLI on PATH
	App string `json:"app,omitempty"`
	// Admin: the update needs an administrator, which Windows asks for
	// first (npm's global folder under Program Files)
	Admin bool `json:"admin,omitempty"`
	// Path is where the CLI was found: the file magpie runs, as PATH
	// reached it
	Path string `json:"path,omitempty"`
	// OffPath says the CLI was found in a folder magpie adds to its own
	// PATH (proc.UserPath: ~/.local/bin, npm's prefixes, nvm's default
	// Node, bun, Homebrew, ...) that a terminal opened now doesn't have,
	// so that `which` there doesn't find it. A row of an agent the user
	// believed uninstalled, with a version and nothing to say where it
	// came from, read as magpie making it up (悠悠哥 on Discord: Codex
	// 0.162.1 listed with no codex on PATH and no ~/.codex). False when
	// the terminal's PATH can't be told.
	OffPath bool `json:"offPath,omitempty"`
}

// cliSpec is where an agent's CLI is published.
type cliSpec struct {
	npm  []string // its packages on npm, the current one first
	brew []string // its Homebrew formulae and casks
}

var cliSpecs = map[string]cliSpec{
	"pi": {npm: []string{"@earendil-works/pi-coding-agent", "@mariozechner/pi-coding-agent"}, brew: []string{"pi-coding-agent"}},
}

// updater is how an installed CLI is brought up to date.
type updater struct {
	via  string   // npm, bun, pnpm, brew
	pkg  string   // the npm package, or the Homebrew formula or cask
	cask bool     // pkg is a Homebrew cask
	brew string   // the brew that has it
	cmd  []string // the update
	path string   // a folder to put first on PATH for it (its npm's node)
	// admin: npm's global folder (prefix) is one only an administrator can
	// change, so the update runs after Windows' administrator prompt
	admin  bool
	prefix string
	// reshim is run after the update: the version manager whose shim the
	// CLI was found as making shims for what it installed
	reshim []string
}

// shown is the update as a person would type it.
func (u *updater) shown() string {
	parts := append([]string{filepath.Base(u.cmd[0])}, u.cmd[1:]...)
	for i, p := range parts {
		if strings.ContainsAny(p, " \t") {
			parts[i] = strconv.Quote(p)
		}
	}
	return strings.Join(parts, " ")
}

var brewPath = lazyre.New(`/(Cellar|Caskroom)/([^/]+)/`)

// howInstalled says how the CLI at bin was installed, from where it is;
// nil when that says nothing sure.
func howInstalled(spec cliSpec, bin string) *updater {
	real, err := proc.RealPath(bin)
	if err != nil {
		real = bin
	}
	slash := filepath.ToSlash(real)
	// A Homebrew formula may contain the npm package in its keg; update
	// that formula through Homebrew rather than changing its files with npm.
	m := brewPath.FindStringSubmatch(slash)
	if m != nil && slices.Contains(spec.brew, m[2]) {
		return fromBrew(slash, m)
	}
	// otherwise a package manager's before Homebrew's: npm under Homebrew's
	// node (a keg-only node@20's Cellar/node@20/<v>/lib/node_modules) is npm's
	for _, pkg := range spec.npm {
		if u := fromNodeModules(pkg, bin, slash); u != nil {
			return u
		}
	}
	return nil
}

// fromBrew is the updater of the CLI at real (forward slashes), which m,
// brewPath's match in it, says Homebrew's formula or cask m[2] installed.
func fromBrew(real string, m []string) *updater {
	prefix := real[:strings.Index(real, m[0])]
	brew := filepath.FromSlash(prefix + "/bin/brew")
	if !isFile(brew) {
		var err error
		if brew, err = proc.Look("brew"); err != nil {
			return nil
		}
	}
	u := &updater{via: "brew", pkg: m[2], cask: m[1] == "Caskroom", brew: brew}
	u.cmd = []string{brew, "upgrade", m[2]}
	if u.cask {
		u.cmd = []string{brew, "upgrade", "--cask", m[2]}
	}
	return u
}

// fromNodeModules is the updater of a CLI the package pkg installed in a
// global node_modules: the binary leads there (npm's and bun's links), or
// is a shim that names it (npm's .cmd on Windows, pnpm's scripts).
func fromNodeModules(pkg, bin, real string) *updater {
	mark := "/node_modules/" + pkg + "/"
	modules := ""
	if i := strings.Index(real, mark); i >= 0 {
		modules = real[:i] + "/node_modules"
	} else if shimNames(bin, pkg) {
		modules = filepath.ToSlash(filepath.Join(filepath.Dir(bin), "node_modules"))
		if !isDir(filepath.Join(filepath.FromSlash(modules), filepath.FromSlash(pkg))) {
			modules = "" // pnpm's shims name a store elsewhere
		}
	} else if !bunxNames(bin, pkg) {
		return nil
	}
	lower := strings.ToLower(real + "|" + filepath.ToSlash(bin))
	switch {
	case strings.Contains(lower, "/.bun/") || modules == "" && bunxNames(bin, pkg):
		bun := filepath.Join(filepath.Dir(bin), exe("bun"))
		if !isFile(bun) {
			var err error
			if bun, err = proc.Look("bun"); err != nil {
				return nil
			}
		}
		return &updater{via: "bun", pkg: pkg, cmd: []string{bun, "add", "-g", pkg + "@latest"}}
	case strings.Contains(lower, "/pnpm/") || strings.Contains(lower, "/.pnpm/"):
		pnpm, err := proc.Look("pnpm")
		if err != nil {
			return nil
		}
		return &updater{via: "pnpm", pkg: pkg, cmd: []string{pnpm, "add", "-g", pkg + "@latest"}}
	case strings.Contains(lower, "/.volta/") || strings.Contains(lower, "/yarn/") || strings.Contains(lower, "/.yarn/"):
		return nil // installed by a manager of its own, which magpie leaves to it
	}
	if modules == "" {
		return nil
	}
	// the prefix npm installed it under: …/lib/node_modules on a Mac or
	// Linux, …\node_modules itself on Windows
	m := filepath.FromSlash(modules)
	prefix := filepath.Dir(m)
	npm := filepath.Join(prefix, "npm.cmd")
	if runtime.GOOS != "windows" {
		if filepath.Base(prefix) != "lib" {
			return nil // not a global install
		}
		prefix = filepath.Dir(prefix)
		npm = filepath.Join(prefix, "bin", "npm")
	}
	u := &updater{via: "npm", pkg: pkg, prefix: prefix}
	if !canWrite(m) {
		if !adminNPM {
			return nil // the system's (/usr/lib): npm would want sudo
		}
		// Node.js's own folder, C:\Program Files\nodejs, where npm's
		// prefix was left there (新v学员 on Discord)
		u.admin = true
	}
	if isFile(npm) {
		u.path = filepath.Dir(npm) // its own node, not another on PATH
	} else {
		var err error
		if npm, err = proc.Look("npm"); err != nil {
			return nil
		}
	}
	u.cmd = []string{npm, "install", "-g", "--prefix", prefix, pkg + "@latest"}
	return u
}

// bunxNames says whether bin is bun's Windows shim of pkg's program: a
// small opencode.exe that runs what the opencode.bunx beside it names, in
// UTF-16, from bun's folder: install\global\node_modules\opencode-ai\
// bin\opencode.exe (bun 1.4.3, #2192). The .exe itself names no package.
func bunxNames(bin, pkg string) bool {
	if !strings.EqualFold(filepath.Ext(bin), ".exe") {
		return false
	}
	b, err := os.ReadFile(strings.TrimSuffix(bin, filepath.Ext(bin)) + ".bunx")
	if err != nil || len(b) > 64<<10 {
		return false
	}
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
	}
	named := strings.ReplaceAll(string(utf16.Decode(u)), `\`, "/")
	return strings.Contains(named, "node_modules/"+pkg+"/")
}

// shimNames says whether bin is a small script naming pkg's folder.
func shimNames(bin, pkg string) bool {
	st, err := os.Stat(bin)
	if err != nil || st.Size() > 64<<10 {
		return false
	}
	b, err := os.ReadFile(bin)
	if err != nil {
		return false
	}
	return strings.Contains(strings.ReplaceAll(string(b), `\`, "/"), "node_modules/"+pkg+"/")
}

func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func isFile(p string) bool { dir, ok := statKind(p); return ok && !dir }
func isDir(p string) bool  { dir, ok := statKind(p); return ok && dir }

// ---- versions --------------------------------------------------------------

var versionRe = lazyre.New(`(?:^|[^\w.])v?(\d+\.\d+(?:\.\d+)*(?:-[0-9A-Za-z][0-9A-Za-z.]*)?)`)

// parseVersion is the first version in what a CLI printed.
func parseVersion(out string) string {
	if m := versionRe.FindStringSubmatch(ansiRe.ReplaceAllString(out, " ")); m != nil {
		return strings.TrimRight(m[1], ".")
	}
	return ""
}

// Newer says whether version a is after b: by their numbers, then a release
// after its pre-releases (1.0.87 after 1.0.87-0).
func Newer(a, b string) bool {
	a, b = strings.TrimPrefix(a, "v"), strings.TrimPrefix(b, "v")
	an, apre, _ := strings.Cut(a, "-")
	bn, bpre, _ := strings.Cut(b, "-")
	x, y := strings.Split(an, "."), strings.Split(bn, ".")
	for i := 0; i < len(x) || i < len(y); i++ {
		var p, q int
		if i < len(x) {
			p, _ = strconv.Atoi(x[i])
		}
		if i < len(y) {
			q, _ = strconv.Atoi(y[i])
		}
		if p != q {
			return p > q
		}
	}
	switch {
	case apre == bpre:
		return false
	case apre == "":
		return true
	case bpre == "":
		return false
	}
	return preNewer(apre, bpre)
}

// preNewer orders pre-release tags part by part, numbers as numbers.
func preNewer(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(x) && i < len(y); i++ {
		p, e1 := strconv.Atoi(x[i])
		q, e2 := strconv.Atoi(y[i])
		switch {
		case e1 == nil && e2 == nil:
			if p != q {
				return p > q
			}
		case x[i] != y[i]:
			return x[i] > y[i]
		}
	}
	return len(x) > len(y)
}

// memo keeps an answer that took a process or a request to get, with one
// asking at a time.
type memo struct {
	mu sync.Mutex
	m  map[string]*memoEntry
}

type memoEntry struct {
	v     string
	stamp string
	until time.Time
	ready chan struct{}
}

// get is the answer for key, asked again once stamp changes or it's out of
// date: good for ok, a failure for fail (the answer before kept meanwhile).
func (m *memo) get(key, stamp string, ok, fail time.Duration, ask func() (string, error)) string {
	m.mu.Lock()
	if m.m == nil {
		m.m = map[string]*memoEntry{}
	}
	e := m.m[key]
	if e != nil && e.stamp == stamp && (e.ready != nil || time.Now().Before(e.until)) {
		ready := e.ready
		m.mu.Unlock()
		if ready != nil {
			<-ready
			m.mu.Lock()
			v := e.v
			m.mu.Unlock()
			return v
		}
		return e.v
	}
	old := ""
	if e != nil && e.stamp == stamp {
		old = e.v
	}
	e = &memoEntry{v: old, stamp: stamp, ready: make(chan struct{})}
	m.m[key] = e
	m.mu.Unlock()
	v, err := ask()
	m.mu.Lock()
	if err == nil {
		e.v, e.until = v, time.Now().Add(ok)
	} else {
		e.until = time.Now().Add(fail)
	}
	close(e.ready)
	e.ready = nil
	v = e.v
	m.mu.Unlock()
	return v
}

func (m *memo) forget(key string) {
	m.mu.Lock()
	if e := m.m[key]; e != nil && e.ready == nil {
		delete(m.m, key)
	}
	m.mu.Unlock()
}

// expireAll has every kept answer whose ask isn't running asked again on
// its next read: the Agents page's re-detect. The answer stays as the one
// before, which a failed ask keeps, as get does for an answer out of date.
func (m *memo) expireAll() {
	m.mu.Lock()
	for _, e := range m.m {
		if e.ready == nil {
			e.until = time.Time{}
		}
	}
	m.mu.Unlock()
}

var versions, latests memo

// installedVersion is what the CLI at bin says its version is, asked again
// only once the binary changes: the file its links and junctions lead to,
// its size or its time (an update's release folder is a new path even where
// the archive gave every version's binary the same time).
func installedVersion(bin string) string {
	real, err := proc.RealPath(bin)
	if err != nil {
		real = bin
	}
	st, err := os.Stat(real)
	if err != nil {
		return ""
	}
	stamp := fmt.Sprint(real, st.Size(), st.ModTime().UnixNano())
	return versions.get(bin, stamp, 24*time.Hour, 10*time.Minute, func() (string, error) {
		v := parseVersion(runVersion(bin))
		if v == "" {
			return "", errors.New("no version")
		}
		return v, nil
	})
}

// runVersion is what bin says its version is (proc.Version: read from its
// npm package, else bin --version, not run again after it failed); a var so
// tests can fake it.
var runVersion = proc.Version

// latestVersion is the newest version where u would update from.
func latestVersion(u *updater) string {
	if u.via == "brew" {
		return latests.get("brew:"+u.pkg, "", 6*time.Hour, 15*time.Minute, func() (string, error) { return brewLatest(u) })
	}
	if u.pkg == "" {
		return ""
	}
	return latests.get("npm:"+u.pkg, "", 6*time.Hour, 15*time.Minute, func() (string, error) { return npmLatest(u.pkg) })
}

// npmRegistry is where npm's packages are read; a var so tests can serve one.
var npmRegistry = "https://registry.npmjs.org/"

func npmLatest(pkg string) (string, error) {
	c := &http.Client{Timeout: 8 * time.Second}
	req, _ := http.NewRequest("GET", npmRegistry+pkg+"/latest", nil)
	req.Header.Set("User-Agent", "magpie")
	req.Header.Set("Accept", "application/json")
	resp, err := source.Do(c, req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("npm answered %s", resp.Status)
	}
	var r struct{ Version string }
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&r); err != nil {
		return "", err
	}
	if r.Version == "" {
		return "", errors.New("no version")
	}
	return r.Version, nil
}

// brewLatest is the version Homebrew has for u, as it last updated itself:
// what brew upgrade would install, or newer once it updates first.
var brewLatest = func(u *updater) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	args := []string{"info", "--json=v2", u.pkg}
	if u.cask {
		args = []string{"info", "--json=v2", "--cask", u.pkg}
	}
	cmd := proc.CommandContext(ctx, u.brew, args...)
	cmd.Stdin = nil
	cmd.Env = append(os.Environ(), "HOMEBREW_NO_AUTO_UPDATE=1", "HOMEBREW_NO_ENV_HINTS=1")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return brewVersion(out)
}

// brewVersion is the version brew info --json=v2 says.
func brewVersion(out []byte) (string, error) {
	var r struct {
		Formulae []struct {
			Versions struct{ Stable string }
		}
		Casks []struct{ Version string }
	}
	if err := json.Unmarshal(out, &r); err != nil {
		return "", err
	}
	v := ""
	if len(r.Formulae) > 0 {
		v = r.Formulae[0].Versions.Stable
	} else if len(r.Casks) > 0 {
		v, _, _ = strings.Cut(r.Casks[0].Version, ",") // 1.2.3,build
	}
	if v = parseVersion(" " + v); v == "" {
		return "", errors.New("no version")
	}
	return v, nil
}

// loginPath is the PATH a terminal opened now has (proc.LoginPath); a var
// so tests can fake it.
var loginPath = proc.LoginPath

// offPath reports whether bin's folder is none of dirs, a terminal's PATH;
// false when dirs is nil, a PATH that can't be told.
func offPath(bin string, dirs []string) bool {
	if dirs == nil {
		return false
	}
	at := filepath.Clean(filepath.Dir(bin))
	for _, d := range dirs {
		if d == "" {
			continue
		}
		if abs, err := filepath.Abs(d); err == nil {
			d = abs
		}
		if strings.EqualFold(filepath.Clean(d), at) && (runtime.GOOS == "windows" || filepath.Clean(d) == at) {
			return false
		}
	}
	return true
}

// cliBin is where the agent's CLI is, "" when it has none magpie knows or
// none is installed. Search the user's tool directories when it is not on
// magpie's PATH.
func (a *Agent) cliBin() (string, cliSpec) {
	spec, ok := cliSpecs[a.ID]
	if !ok {
		return "", spec
	}
	if a.Bin == "" {
		return "", spec
	}
	bin := binAt(a.Bin)
	if !a.binsOwn(bin) {
		// a launcher of another program's is not the CLI: where else a
		// user's tools are installed, then (VS Code's copilot shim, #3269)
		if at := proc.FindTool(a.Bin); a.binsOwn(at) {
			bin = at
		} else {
			return "", spec
		}
	}
	if abs, err := filepath.Abs(bin); err == nil {
		bin = abs
	}
	return bin, spec
}

// BinPath is where the agent's own program is, as Detected finds its Bin;
// "" when no program is found.
func (a *Agent) BinPath() string {
	if a.Bin == "" {
		bin, _ := a.cliBin()
		return bin
	}
	if bin := binAt(a.Bin); a.binsOwn(bin) {
		return bin
	}
	if bin := proc.FindTool(a.Bin); a.binsOwn(bin) {
		return bin
	}
	return ""
}

// CLI is the agent's CLI: its version, the newest, and whether magpie can
// update it, with its desktop app's version. ok is false for an agent with
// neither a CLI magpie knows nor its app.
func (a *Agent) CLI() (c CLI, ok bool) {
	bin, spec := a.cliBin()
	if bin == "" {
		return c, false
	}
	real, u := installedAt(spec, bin)
	c.Version = installedVersion(real)
	c.Path = bin
	c.OffPath = a.Bin != "" && offPath(bin, loginPath())
	if u == nil {
		return c, true
	}
	c.Via, c.Command, c.Admin = u.via, u.shown(), u.admin
	c.Latest = latestVersion(u)
	c.Update = c.Version != "" && c.Latest != "" && Newer(c.Latest, c.Version)
	return c, true
}

// InstalledVersion is what the agent's CLI on PATH says its version is: ""
// for an agent without a CLI magpie knows, one not on PATH, or one that
// didn't say. Asked once per binary, like CLI's; nothing is fetched.
func (a *Agent) InstalledVersion() string {
	bin, _ := a.cliBin()
	if bin == "" {
		return ""
	}
	real, _ := throughShim(bin)
	return installedVersion(real)
}

// CLIs is every detected agent's CLI, as far as it is known within wait;
// pending says some are still being asked, and will be ready next time.
func CLIs(wait time.Duration) (out map[string]CLI, pending bool) {
	var mu sync.Mutex
	var wg sync.WaitGroup
	out = map[string]CLI{}
	for _, a := range Detected() {
		kind := a.ID
		if _, ok := cliSpecs[kind]; !ok {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			if c, ok := a.CLI(); ok {
				mu.Lock()
				out[a.ID] = c
				mu.Unlock()
			}
		}()
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(wait):
		pending = true
	}
	mu.Lock()
	defer mu.Unlock()
	snap := make(map[string]CLI, len(out))
	for k, v := range out {
		snap[k] = v
	}
	return snap, pending
}

var updating sync.Map // agent id → an update running

// canWrite is writable, and adminNPM whether an npm whose global folder
// this user can't write in is updated as administrator (on Windows, after
// its prompt) rather than not offered; vars so tests can stand in for
// them.
var (
	canWrite = writable
	adminNPM = update.CanRunElevated()
)

// runAdmin runs an update as administrator; a var so tests never ask for
// one.
var runAdmin = func(ctx context.Context, u *updater) ([]byte, error) {
	home, _ := os.UserHomeDir()
	return update.RunElevated(ctx, home, updateEnv(u), u.cmd...)
}

// AdminError is an install or update that needs an administrator and
// didn't get one: the prompt declined (Canceled), or none to be had (Err).
// The command never ran. Agent is what it installs (an agent, or RTK);
// Prefix the folder only an administrator can change, "" when not known;
// Via the tool, npm or winget, whose fix is said.
type AdminError struct {
	Agent, Prefix, Command, Via string
	Canceled                    bool
	Err                         error
}

func (e *AdminError) Error() string {
	why := "Windows' administrator prompt was declined"
	if !e.Canceled {
		why = "magpie couldn't ask Windows for one (" + e.Err.Error() + ")"
	}
	where := fmt.Sprintf("%s is installed in %s, which only an administrator can change", e.Agent, e.Prefix)
	if e.Prefix == "" {
		where = e.Agent + " needs an administrator here"
	}
	if e.Via == "winget" {
		return fmt.Sprintf("%s, and %s. Try again and allow it, or run %s in a terminal opened as administrator.", where, why, e.Command)
	}
	return fmt.Sprintf(`%s, and %s. Update again and allow it, run %s in a terminal opened as administrator, or move npm's global folder to one of your own (npm config set prefix "%%APPDATA%%\npm") and install %s again.`,
		where, why, e.Command, e.Agent)
}

func (e *AdminError) Unwrap() error { return e.Err }

// runUpdate runs an update with nothing to answer it; a var so tests never
// run a real one.
var runUpdate = func(ctx context.Context, u *updater) ([]byte, error) {
	cmd := proc.CommandContext(ctx, u.cmd[0], u.cmd[1:]...)
	cmd.Stdin = nil
	cmd.Dir, _ = os.UserHomeDir()
	cmd.Env = updateEnv(u)
	return cmd.CombinedOutput()
}

// updateEnv is the environment an update runs in: the proxy magpie's own
// requests take (a SOCKS5 one bridged for bun, which can't use it: #1409),
// and u's PATH first.
func updateEnv(u *updater) []string {
	env := netproxy.Env(os.Environ())
	if u.via == "bun" {
		env = netproxy.EnvForBun(env)
	}
	if u.path != "" {
		for i, kv := range env {
			if k, v, _ := strings.Cut(kv, "="); strings.EqualFold(k, "PATH") {
				env[i] = k + "=" + u.path + string(os.PathListSeparator) + v
			}
		}
	}
	return append(env, "NONINTERACTIVE=1", "HOMEBREW_NO_ENV_HINTS=1", "NO_COLOR=1")
}

// updateGOOS is runtime.GOOS; a var so tests can be Windows.
var updateGOOS = runtime.GOOS

// updateTimeout bounds an update: a download, or Homebrew updating itself first.
var updateTimeout = 10 * time.Minute

// UpdateCLI brings the agent's CLI up to date the way it was installed, and
// says what it is afterwards.
func (a *Agent) UpdateCLI() (CLI, error) {
	bin, spec := a.cliBin()
	if bin == "" {
		return CLI{}, fmt.Errorf("magpie can't find %s's CLI", a.Name)
	}
	real, u := installedAt(spec, bin)
	if u == nil {
		return CLI{}, fmt.Errorf("magpie can't tell how %s was installed at %s — update it the way you installed it", a.Name, bin)
	}
	if _, busy := updating.LoadOrStore(a.ID, true); busy {
		return CLI{}, fmt.Errorf("%s is already being updated", a.Name)
	}
	defer updating.Delete(a.ID)
	before := installedVersion(real)
	ctx, cancel := context.WithTimeout(context.Background(), updateTimeout)
	defer cancel()
	run := runUpdate
	if u.admin {
		run = runAdmin
	}
	out, err := run(ctx, u)
	if u.admin && (errors.Is(err, update.ErrCanceled) || errors.Is(err, update.ErrNoAdmin)) {
		// the prompt declined, or none shown: npm never ran
		return CLI{}, &AdminError{Agent: a.Name, Prefix: u.prefix, Command: u.shown(), Via: "npm", Canceled: errors.Is(err, update.ErrCanceled), Err: err}
	}
	if err == nil && u.reshim != nil {
		// what it installed is kept even when no shim is made for it
		runUpdate(ctx, &updater{via: "reshim", cmd: u.reshim})
	}
	versions.forget(real)
	shimTargets.forget(bin)
	// brew upgrade updates Homebrew first, which may know a newer one
	latests.forget("brew:" + u.pkg)
	c, _ := a.CLI()
	if err != nil {
		msg := lastLines(string(out), 3)
		if msg == "" || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			msg = strings.TrimSpace(msg + " " + err.Error())
		}
		return c, fmt.Errorf("%s: %s", u.shown(), msg)
	}
	if updateGOOS == "windows" && !isFile(bin) {
		// npm took the old shims away and stopped before it wrote the new
		// ones: a file of the old package's was still running (EPERM), and
		// what is left of claude is npm's sh shim, which Windows can't run
		// (CLJY on Discord)
		return c, fmt.Errorf("%s was updated, but %s is gone (a copy of it still running keeps %s from finishing): quit it, and %s", a.Name, bin, u.via, mendHint(u, c.Version))
	}
	if c.Update && c.Version == before {
		return c, fmt.Errorf("%s is still %s after %s; %s is out", a.Name, c.Version, u.shown(), c.Latest)
	}
	// the package says its new version, but that isn't the CLI running: npm
	// leaves out an optional dependency it couldn't fetch and still exits 0,
	// and Claude Code without its native package is a stub that only says
	// "claude native binary not installed" (#2128)
	broken := runsBroken(ctx, bin, u)
	if broken != "" && u.via == "npm" && !u.admin {
		// once more, the version just installed with its optional
		// packages: how the reporter's own install was mended
		again := *u
		again.cmd = append([]string{}, u.cmd...)
		at := c.Version
		if at == "" {
			at = "latest"
		}
		again.cmd[len(again.cmd)-1] = u.pkg + "@" + at
		again.cmd = append(again.cmd, "--include=optional")
		if _, err := runUpdate(ctx, &again); err == nil {
			versions.forget(real)
			shimTargets.forget(bin)
			c, _ = a.CLI()
			broken = runsBroken(ctx, bin, u)
		}
	}
	if broken != "" {
		return c, fmt.Errorf("%s was updated, but %s --version fails: %s — %s", a.Name, filepath.Base(bin), broken, mendHint(u, c.Version))
	}
	return c, nil
}

// runsBroken is what bin --version says when it ran and failed without
// saying a version, "" when it said one or what it is can't be told: it
// didn't start, took too long, or its interpreter wasn't found (127), none
// of which says the update broke it. It runs as the update did, its npm's
// folder first on PATH, so a node CLI finds the node it was installed for.
func runsBroken(ctx context.Context, bin string, u *updater) string {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	out, code, err := runCheck(ctx, bin, updateEnv(u))
	if err == nil || ctx.Err() != nil || code <= 0 || code == 127 || parseVersion(out) != "" {
		return ""
	}
	if msg := lastLines(out, 2); msg != "" {
		return msg
	}
	return fmt.Sprintf("exit status %d", code)
}

// checkTimeout bounds the run after an update: a busy machine's first start
// of a CLI that was just written.
var checkTimeout = 30 * time.Second

// runCheck runs bin --version with nothing on its stdin, and says what it
// printed and its exit code (-1 when it didn't run to one); a var so tests
// can fake it.
var runCheck = func(ctx context.Context, bin string, env []string) (string, int, error) {
	cmd := proc.ProbeContext(ctx, bin, "--version")
	cmd.Stdin = nil
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	code := -1
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	}
	return string(out), code, err
}

// mendHint is how to put back a CLI an update left unable to run.
func mendHint(u *updater, version string) string {
	at := version
	if at == "" {
		at = "latest"
	}
	switch u.via {
	case "npm":
		prefix := u.prefix
		if strings.ContainsAny(prefix, " \t") {
			prefix = `"` + prefix + `"`
		}
		return fmt.Sprintf("its install is incomplete (npm can leave out a native package and still succeed); reinstall it with: npm install -g --prefix %s %s@%s --include=optional", prefix, u.pkg, at)
	case "bun", "pnpm":
		return fmt.Sprintf("its install is incomplete; reinstall it with: %s add -g %s@%s", u.via, u.pkg, at)
	case "brew":
		cask := ""
		if u.cask {
			cask = " --cask"
		}
		return fmt.Sprintf("reinstall it with: brew reinstall%s %s", cask, u.pkg)
	}
	return "run " + u.shown() + " again, or reinstall it the way you installed it"
}

var ansiRe = lazyre.New(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

// lastLines is the last n lines of out with something on them, without
// their colours.
func lastLines(out string, n int) string {
	var keep []string
	lines := strings.Split(ansiRe.ReplaceAllString(out, ""), "\n")
	for i := len(lines) - 1; i >= 0 && len(keep) < n; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			keep = append([]string{l}, keep...)
		}
	}
	return strings.Join(keep, " · ")
}
