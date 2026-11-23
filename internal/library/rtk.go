package library

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/lovephilo/mini-magpie/internal/agent"
	"github.com/lovephilo/mini-magpie/internal/appdir"
	"github.com/lovephilo/mini-magpie/internal/lazyre"
	"github.com/lovephilo/mini-magpie/internal/proc"
)

// RTK reduces the shell output Pi reads. The Library manages the Pi
// extension and displays the savings RTK reports from its local history.

// RTKURL is where rtk is installed from.
const RTKURL = "https://www.rtk-ai.app"

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func rtkPiExtension() string {
	return filepath.Join(home(), ".pi", "agent", "extensions", "rtk.ts")
}

// RTKAgent is an agent whose RTK integration is shown in the Library.
type RTKAgent struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Icon string `json:"icon"`
	On   bool   `json:"on"`
	// Blocked is the reason an integration cannot be enabled.
	Blocked string `json:"blocked,omitempty"`
	// NoHook marks an agent without a compatible hook.
	NoHook bool `json:"noHook,omitempty"`
}

// RTKGain is what rtk says it saved, over every command it has recorded.
type RTKGain struct {
	Commands int     `json:"commands"`
	Input    int64   `json:"input"`
	Saved    int64   `json:"saved"`
	Pct      float64 `json:"pct"`
}

// RTKDay is what rtk saved on one day it ran commands.
type RTKDay struct {
	Date     string  `json:"date"` // 2006-01-02, local
	Commands int     `json:"commands"`
	Input    int64   `json:"input"`
	Saved    int64   `json:"saved"`
	Pct      float64 `json:"pct"`
}

// RTKView is the RTK part of the Library page.
type RTKView struct {
	Path    string   `json:"path,omitempty"` // "" when rtk isn't installed
	Version string   `json:"version,omitempty"`
	Gain    *RTKGain `json:"gain,omitempty"`
	// GainErr is why what rtk saved isn't known: rtk gain failed or
	// printed nothing readable
	GainErr string `json:"gainErr,omitempty"`
	// CodexSandbox retains the older RTK response field for callers.
	CodexSandbox string `json:"codexSandbox,omitempty"`
	// Days are what it saved each day it ran commands, oldest first
	Days []RTKDay `json:"days,omitempty"`
	// Latest is rtk's latest release, "" when it isn't known (see
	// CheckLatest); Upgrade the command Upgrade RTK runs, "" when magpie
	// doesn't know how this rtk was installed
	Latest  string `json:"latest,omitempty"`
	Upgrade string `json:"upgrade,omitempty"`
	// NoUpgrade is why there is no Upgrade when magpie knows: "cargo", an
	// rtk cargo installed with no cargo to be found to upgrade it, which
	// the page says with Manual, the command to run in a terminal once
	// there is (新v学员: its Upgrade button only did nothing)
	NoUpgrade string `json:"noUpgrade,omitempty"`
	Manual    string `json:"manual,omitempty"`
	// Admin is the folder rtk is in when only an administrator can change
	// it (winget's for every user, under Program Files): Upgrade asks
	// Windows for one first
	Admin string `json:"admin,omitempty"`
	// Waiting is the package manager this rtk was installed with (winget,
	// Homebrew) when Latest is out but it has nothing newer than this rtk
	// yet, WaitingHas what it has: an upgrade through it would change
	// nothing, so the page offers none (#1025)
	Waiting    string `json:"waiting,omitempty"`
	WaitingHas string `json:"waitingHas,omitempty"`
	// Note is what an upgrade left to say: Homebrew's rtk behind rtk's
	// own release
	Note string `json:"note,omitempty"`
	// OffPath: rtk isn't on the PATH an agent started now gets, so its
	// hooks, which run rtk by name, do nothing (Pi's says "rtk binary not
	// found in PATH"). PathDir is where Put RTK on PATH makes it found — a
	// link to it made in that folder (PathLink), or (Windows) that folder,
	// rtk's own, added to the user's PATH; "" when magpie has nowhere
	PathDir  string     `json:"pathDir,omitempty"`
	PathLink bool       `json:"pathLink,omitempty"`
	OffPath  bool       `json:"offPath,omitempty"`
	Agents   []RTKAgent `json:"agents"`
	URL      string     `json:"url"`
	// Install is the command Install RTK runs, shown before it is clicked
	Install string `json:"install,omitempty"`
	// Restart are the agents a change reached, to be restarted to see it
	Restart []string `json:"restart,omitempty"`
	Backup  string   `json:"backup,omitempty"`
}

var rtkMu sync.Mutex

// rtkPath is rtk's, "" when it isn't installed; one installed since magpie
// started may not be on its PATH yet, so where the installers put it is
// looked in too (Homebrew's are on it from the start: proc.UserPath).
// winget's is in its package folder, linked from WinGet\Links only when
// winget could make the link. Found there, it may not be on the PATH the
// agents get: see rtkReached.
func rtkPath() string {
	if p, err := proc.Look("rtk"); err == nil {
		return p
	}
	name, dirs := "rtk", append([]string{filepath.Join(home(), ".local", "bin")}, cargoBins()...)
	if runtime.GOOS == "windows" {
		winget := filepath.Join(appdir.Getenv("LOCALAPPDATA"), "Microsoft", "WinGet")
		name, dirs = "rtk.exe", append([]string{filepath.Join(winget, "Links")}, cargoBins()...)
		if appdir.Getenv("LOCALAPPDATA") != "" {
			pkgs, _ := filepath.Glob(filepath.Join(winget, "Packages", "rtk-ai.rtk_*"))
			dirs = append(dirs, pkgs...)
		}
	}
	for _, d := range dirs {
		if p := filepath.Join(d, name); exists(p) {
			return p
		}
	}
	return ""
}

func rtkRun(bin string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := proc.CommandContext(ctx, bin, args...)
	// rtk asks before a change it isn't told to make: nothing answers it
	cmd.Stdin = nil
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		if text == "" {
			text = err.Error()
		}
		return text, fmt.Errorf("rtk %s: %s", strings.Join(args, " "), lastLines(text, 4))
	}
	return text, nil
}

// rtkVersion is the version of the installed binary before an upgrade.
func rtkVersion() string {
	bin := rtkPath()
	if bin == "" {
		return ""
	}
	out, err := rtkRun(bin, "--version")
	if err != nil {
		return ""
	}
	if m := semver.FindStringSubmatch(out); m != nil {
		return m[1]
	}
	return ""
}

var semver = lazyre.New(`(?:^|[^\w.])v?(\d+\.\d+\.\d+\S*)`)

func lastLines(s string, n int) string {
	ls := strings.Split(strings.TrimSpace(s), "\n")
	if len(ls) > n {
		ls = ls[len(ls)-n:]
	}
	return strings.Join(ls, " ")
}

// detected is the agents on this machine, as agent.Detected says; a var for
// tests. Detecting them probes a file or a command for every agent magpie
// knows of, which is a few hundred milliseconds, so it is asked once per read
// and not once per pass over the list (see ReadRTK).
var detected = agent.Detected

// rtkAgents filters the detected agents to those RTK can be given to.
func rtkAgents(agents []*agent.Agent) []*agent.Agent {
	var out []*agent.Agent
	for _, a := range agents {
		// An installed extension can still be removed after Pi is uninstalled.
		if a.Plugin == "" && a.ID == "pi" && (!a.CLIMissing() || exists(rtkPiExtension())) {
			out = append(out, a)
		}
	}
	return out
}

// ReadRTK says whether rtk is installed, what it saved, and which agents
// have it.
func ReadRTK() *RTKView {
	v := &RTKView{Agents: []RTKAgent{}, URL: RTKURL, Path: rtkPath()}
	if v.Path == "" {
		if c := rtkInstaller(); c != nil {
			v.Install = shown(c)
		}
	}
	for _, a := range rtkAgents(detected()) {
		v.Agents = append(v.Agents, RTKAgent{ID: a.ID, Name: a.Name, Icon: a.Icon, On: exists(rtkPiExtension())})
	}
	if v.Path == "" {
		return v
	}
	if !rtkReached() {
		v.OffPath = true
		v.PathDir, v.PathLink = rtkPathDir(v.Path)
	}
	if out, err := rtkRun(v.Path, "--version"); err == nil {
		v.Version = strings.TrimSpace(strings.TrimPrefix(out, "rtk"))
	}
	if c := upgraderOf(v.Path); c != nil {
		v.Upgrade = shown(c)
	} else {
		if v.NoUpgrade = rtkNoUpgrade(v.Path); v.NoUpgrade == "cargo" {
			v.Manual = rtkCargoCmd
		}
	}
	v.Gain, v.Days, v.GainErr = rtkGain(v.Path)
	return v
}

// rtkGain is what rtk says it saved (rtk gain, from its history database:
// every command run through rtk on this machine by this user, from any
// agent or terminal, since its history began), and the days it saved it on,
// oldest first; nil and why when rtk didn't say, which the page shows rather
// than "nothing saved yet" (#741).
//
// Only its stdout is JSON: what rtk writes to stderr — a warning about a
// hook, a console code page, a corrupted table — went into the same buffer
// and made all of it unreadable, so it is read apart, and a line printed
// around the JSON object is passed over too.
func rtkGain(bin string) (*RTKGain, []RTKDay, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// --daily adds the days to the summary (rtk 0.28 on)
	cmd := proc.CommandContext(ctx, bin, "gain", "--daily", "--format", "json")
	cmd.Stdin = nil
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		said := installerSaid(stderr.String()+"\n"+stdout.String(), 3)
		if said == "" {
			said = err.Error()
		}
		return nil, nil, "rtk gain: " + said
	}
	return parseGain(stdout.String())
}

func parseGain(out string) (*RTKGain, []RTKDay, string) {
	var g struct {
		Summary *struct {
			Commands int     `json:"total_commands"`
			Input    int64   `json:"total_input"`
			Saved    int64   `json:"total_saved"`
			Pct      float64 `json:"avg_savings_pct"`
		} `json:"summary"`
		Daily []struct {
			Date     string  `json:"date"`
			Commands int     `json:"commands"`
			Input    int64   `json:"input_tokens"`
			Saved    int64   `json:"saved_tokens"`
			Pct      float64 `json:"savings_pct"`
		} `json:"daily"`
	}
	i, j := strings.Index(out, "{"), strings.LastIndex(out, "}")
	if i < 0 || j < i || json.Unmarshal([]byte(out[i:j+1]), &g) != nil || g.Summary == nil {
		return nil, nil, strings.TrimSuffix("rtk gain printed no summary magpie can read: "+installerSaid(out, 2), ": ")
	}
	s := g.Summary
	if s.Commands == 0 {
		return nil, nil, ""
	}
	var days []RTKDay
	for _, d := range g.Daily {
		days = append(days, RTKDay{Date: d.Date, Commands: d.Commands, Input: d.Input, Saved: d.Saved, Pct: d.Pct})
	}
	slices.SortFunc(days, func(a, b RTKDay) int { return strings.Compare(a.Date, b.Date) })
	return &RTKGain{Commands: s.Commands, Input: s.Input, Saved: s.Saved, Pct: s.Pct}, days, ""
}

// shown is a command as the page shows it: a script's own line.
func shown(c []string) string {
	if c[0] == "sh" {
		return c[2]
	}
	if c[0] == rtkWindowsRelease {
		// magpie's own action, not a command line: name what it does
		// rather than the action and the path the user's rtk is at (#2006)
		return "rtk's own Windows release"
	}
	return strings.Join(c, " ")
}

// SetRTK gives rtk to an agent with rtk's own installer, or takes it away
// by taking out what that put in — which needs no rtk, so an agent left
// with the hook of an rtk since removed can be put right.
func SetRTK(id string, on bool) (*RTKView, error) {
	rtkMu.Lock()
	defer rtkMu.Unlock()
	if id != "pi" {
		return nil, fmt.Errorf("rtk has no hook for %s", id)
	}
	agents := rtkAgents(detected())
	if len(agents) == 0 {
		return nil, fmt.Errorf("%s isn't installed", id)
	}
	a := agents[0]
	ext := rtkPiExtension()
	if exists(ext) == on {
		return ReadRTK(), nil
	}
	bin := rtkPath()
	if on && bin == "" {
		return nil, fmt.Errorf("rtk isn't installed — install it first (%s)", RTKURL)
	}
	b := newBackups()
	if err := b.keep(a.ID, ext); err != nil {
		return nil, err
	}
	if on {
		if err := rtkInstall(bin, a); err != nil {
			return nil, err
		}
	} else if err := os.Remove(ext); err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("taking rtk out of %s: %w", a.Name, err)
	}
	if b.dir != "" {
		pruneBackups()
	}
	v := ReadRTK()
	v.Restart, v.Backup = []string{a.ID}, b.dir
	return v, nil
}

func rtkInstall(bin string, a *agent.Agent) error {
	ext := rtkPiExtension()
	if err := os.MkdirAll(filepath.Dir(filepath.Dir(ext)), 0o755); err != nil {
		return err
	}
	out, err := rtkRun(bin, "init", "-g", "--agent", "pi", "--auto-patch")
	if err != nil {
		return err
	}
	if !exists(ext) {
		return fmt.Errorf("rtk's installer didn't add its hook to %s: %s", a.Name, lastLines(out, 3))
	}
	return nil
}

// rtkScript is rtk's own installer, which puts it in ~/.local/bin.
const rtkScript = "https://raw.githubusercontent.com/rtk-ai/rtk/refs/heads/master/install.sh"

// rtkInstaller is how rtk is installed here: with Homebrew when it has
// rtk's bottle for this computer, winget on Windows, else rtk's own
// script; nil when there's no way.
func rtkInstaller() []string {
	if runtime.GOOS == "windows" {
		if _, err := proc.Look("winget"); err == nil {
			return []string{"winget", "install", "--id", "rtk-ai.rtk", "--exact", "--silent", "--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity"}
		}
		return nil
	}
	if brew, err := proc.Look("brew"); err == nil && brewBottled(brew) {
		return []string{"brew", "install", "rtk"}
	}
	if _, err := proc.Look("curl"); err == nil {
		return []string{"sh", "-c", "curl -fsSL " + rtkScript + " | sh"}
	}
	return nil
}

// brewBottled says whether Homebrew installs rtk on this computer from its
// bottle, a download of seconds. Without one, `brew install rtk` builds rtk
// from source, and first the Rust, LLVM and Python it builds with: hours,
// while Install RTK waits five minutes, so it never finished and was ended
// each time it was tried again (Scott__D on X). Homebrew bottles rtk for
// Apple silicon on the newest macOS versions only: not for an Intel Mac,
// nor for macOS 14 and older (brew there would install 19 formulae, rust
// and llvm among them, from source). brew info says which: "rtk: stable
// 1.1.0 (bottled)" only when brew would pour the bottle here. A brew that
// doesn't say, or doesn't answer, is not used: rtk's own script, which
// downloads rtk's release for this system, is.
//
// ReadRTK asks it on every read while rtk isn't installed, so the answer is
// kept for brewBottledFor, per brew.
var brewBottled = func(brew string) bool {
	bottled.Lock()
	defer bottled.Unlock()
	if bottled.brew == brew && time.Since(bottled.at) < brewBottledFor {
		return bottled.ok
	}
	ctx, cancel := context.WithTimeout(context.Background(), brewInfoWait)
	defer cancel()
	cmd := proc.CommandContext(ctx, brew, "info", "rtk")
	cmd.Stdin = nil
	cmd.Env = append(os.Environ(), "HOMEBREW_NO_AUTO_UPDATE=1", "HOMEBREW_NO_ENV_HINTS=1", "NONINTERACTIVE=1")
	out, err := cmd.Output()
	ok := err == nil && brewSaysBottled(string(out))
	bottled.brew, bottled.ok, bottled.at = brew, ok, time.Now()
	return ok
}

var bottled struct {
	sync.Mutex
	brew string
	ok   bool
	at   time.Time
}

const brewBottledFor = time.Hour

// brewInfoWait is how long brew info is given: it may first download
// Homebrew's formula list when its copy is old.
var brewInfoWait = 30 * time.Second

// brewSaysBottled reads brew info rtk's first line, "==> rtk: stable 1.1.0
// (bottled), HEAD".
func brewSaysBottled(out string) bool {
	for _, l := range strings.Split(ansiSeq.ReplaceAllString(out, ""), "\n") {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, "==> rtk: ") {
			return strings.Contains(l, "(bottled)")
		}
	}
	return false
}

// InstallRTK installs rtk, when the user asks for it.
func InstallRTK() (*RTKView, error) {
	rtkMu.Lock()
	defer rtkMu.Unlock()
	if rtkPath() != "" {
		return ReadRTK(), nil
	}
	c := rtkInstaller()
	if c == nil {
		return nil, fmt.Errorf("no way to install rtk here — get it from %s", RTKURL)
	}
	out, err := runInstaller(c, 5*time.Minute, "HOMEBREW_NO_AUTO_UPDATE=1")
	if err != nil {
		return nil, err
	}
	v := ReadRTK()
	if v.Path == "" {
		return nil, fmt.Errorf("%s ran, but rtk still isn't found: %s", strings.Join(c, " "), lastLines(string(out), 3))
	}
	return v, nil
}

// RTKTakes is the id of the agent q names when rtk can be given to it.
func RTKTakes(q string) (string, error) {
	a, err := agent.Find(q)
	if err != nil {
		return "", err
	}
	if a.Plugin != "" || a.ID != "pi" {
		return "", fmt.Errorf("rtk has no hook for %s", a.Name)
	}
	return a.ID, nil
}
