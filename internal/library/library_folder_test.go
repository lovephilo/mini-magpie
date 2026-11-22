package library

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// #595: "Add from folder" pointed at a skill in the library's own folder
// emptied every file of it (it was copied onto itself), and one from
// elsewhere was copied into a folder by that name already there.
func TestAddFromLibraryFolderKeepsIt(t *testing.T) {
	sandbox(t)
	mine := skillDir("mine")
	skill(t, mine, "mine", "Mine")
	before := read(t, filepath.Join(mine, "SKILL.md"))
	same := func() {
		t.Helper()
		if got := read(t, filepath.Join(mine, "SKILL.md")); got != before {
			t.Errorf("SKILL.md is now %q", got)
		}
		if got := read(t, filepath.Join(mine, "scripts/run.sh")); got != "echo hi\n" {
			t.Errorf("run.sh is now %q", got)
		}
	}
	// the skill's folder itself, and the library's skills folder
	for _, in := range []struct{ src, path string }{{mine, ""}, {skillsDir(), "mine"}} {
		if _, err := InstallSkills(in.src, []string{in.path}, nil); err == nil || !strings.Contains(err.Error(), "already") {
			t.Errorf("%s: %v", in.src, err)
		}
		same()
	}
	// another folder by that name is never copied into it
	other := filepath.Join(t.TempDir(), "mine")
	skill(t, other, "mine", "Another")
	write(t, filepath.Join(other, "extra.md"), "x")
	if _, err := InstallSkills(other, []string{""}, nil); err == nil {
		t.Error("another mine was added over the library folder's")
	}
	same()
	if _, err := os.Stat(filepath.Join(mine, "extra.md")); !os.IsNotExist(err) {
		t.Error("the other folder's files were copied into it")
	}
	if l, _ := load(); l.skill("mine") != nil {
		t.Error("listed")
	}
	// copyDir never copies a folder onto or into itself
	if err := copyDir(mine, mine); err == nil {
		t.Error("copied onto itself")
	}
	if err := copyDir(mine, filepath.Join(mine, "sub")); err == nil {
		t.Error("copied into itself")
	}
	same()
}

// #595: a skill put in the library's folder by hand, not in library.json,
// was shown nowhere. It is found, said to be in the library's folder, and
// brought in where it is.
func TestFoundInLibraryFolder(t *testing.T) {
	h := sandbox(t, "codex")
	hand := skillDir("hand")
	skill(t, hand, "hand", "By hand")
	ext := filepath.Join(h, "elsewhere/linky")
	skill(t, ext, "linky", "Linked")
	symlink(t, ext, skillDir("linky"))
	// magpie's link to it, left in Codex
	symlink(t, hand, filepath.Join(h, ".codex/skills/hand"))
	// not a skill
	write(t, filepath.Join(skillsDir(), "notes/README.md"), "")

	v, err := Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]FoundSkill{}
	for _, f := range v.FoundSkills {
		byName[f.Name] = f
	}
	if len(byName) != 2 {
		t.Fatalf("found: %+v", v.FoundSkills)
	}
	if f := byName["hand"]; f.Library != hand || f.Link != "" || !slices.Equal(f.Agents, []string{"codex"}) {
		t.Errorf("hand: %+v", f)
	}
	if f := byName["linky"]; f.Library != skillDir("linky") || f.Link != realDir(ext) || len(f.Agents) != 0 {
		t.Errorf("linky: %+v", f)
	}

	ok(t)(ImportSkills([]string{"hand", "linky"}))
	if fi, err := os.Lstat(hand); err != nil || !fi.IsDir() || read(t, filepath.Join(hand, "scripts/run.sh")) != "echo hi\n" {
		t.Errorf("hand isn't where it was: %v", err)
	}
	if !linked(skillDir("linky")) || realDir(skillDir("linky")) != realDir(ext) {
		t.Error("linky's link changed")
	}
	if !ours(filepath.Join(h, ".codex/skills/hand"), "hand") {
		t.Error("codex lost hand")
	}
	l, _ := load()
	if s := l.skill("hand"); s == nil || s.Source != nil || !slices.Equal(s.Agents, []string{"codex"}) {
		t.Errorf("hand: %+v", s)
	}
	if s := l.skill("linky"); s == nil || s.Source == nil || s.Source.Kind != "folder" || s.Source.Dir != realDir(ext) {
		t.Errorf("linky: %+v", s)
	}
	v, _ = Read(nil)
	if len(v.FoundSkills) != 0 {
		t.Errorf("still found: %+v", v.FoundSkills)
	}
	for _, s := range v.Skills {
		if want := map[string]string{"hand": "", "linky": "folder"}[s.Name]; s.Kind != want {
			t.Errorf("%s: kind %q", s.Name, s.Kind)
		}
	}
}

// #595: a library skill kept in ~/.agents/skills is had by every agent
// that reads that folder: none of them gets a link of its own besides
// (the skill twice), one made before goes, and the page says they have it.
func TestSharedSkillNotLinkedTwice(t *testing.T) {
	h := toySandbox(t)
	setPiVersion(t, "1.4.0")
	ext := filepath.Join(h, "src/lint")
	skill(t, ext, "lint", "Lint")
	pi := filepath.Join(h, ".pi/agent/skills/lint")
	toy := filepath.Join(h, ".toy/skills/lint")
	shared := filepath.Join(h, ".agents/skills/lint")
	ok(t)(InstallSkills(ext, []string{""}, []string{"pi", "toy"}))
	for _, p := range []string{pi, toy} {
		if !ours(p, "lint") {
			t.Fatalf("%s isn't the library's", p)
		}
	}
	if always := alwaysOf(t, "lint"); len(always) != 0 {
		t.Fatalf("always before it's shared: %v", always)
	}
	// The user also puts the skill in the shared folder.
	symlink(t, ext, shared)
	checkShared := func(when string) {
		t.Helper()
		if _, err := os.Lstat(pi); !os.IsNotExist(err) {
			t.Errorf("%s left a second link for Pi: %v", when, err)
		}
		if !ours(toy, "lint") {
			t.Errorf("%s removed the skill from the plugin's private folder", when)
		}
		if always := alwaysOf(t, "lint"); !slices.Equal(always, []string{"pi"}) {
			t.Errorf("%s left always = %v", when, always)
		}
	}
	ok(t)(Sync())
	checkShared("sync")
	ok(t)(SkillAgents("lint", []string{"toy"}))
	checkShared("unticking Pi")
	ok(t)(SkillAgents("lint", []string{"pi", "toy"}))
	checkShared("reticking Pi")
	if !linked(shared) || realDir(shared) != realDir(ext) || read(t, filepath.Join(ext, "SKILL.md")) == "" {
		t.Error("the shared folder's entry changed")
	}
}

// #595: a skill linked from a folder whose link was replaced by the folder
// itself is the library's own: the page doesn't say it's linked, as
// Remove moves it to the backups.
func TestSkillKindIsWhatTheFolderIs(t *testing.T) {
	h := sandbox(t)
	ext := filepath.Join(h, "src/lint")
	skill(t, ext, "lint", "Lint")
	ok(t)(InstallSkills(ext, []string{""}, nil))
	kind := func() (string, string) {
		v, _ := Read(nil)
		return v.Skills[0].Kind, v.Skills[0].Source
	}
	if k, src := kind(); k != "folder" || src != ext {
		t.Errorf("linked: %q %q", k, src)
	}
	// the folder moved in by hand in place of the link
	os.Remove(skillDir("lint"))
	if err := os.Rename(ext, skillDir("lint")); err != nil {
		t.Fatal(err)
	}
	if k, src := kind(); k != "" || src != "" {
		t.Errorf("moved in: %q %q", k, src)
	}
	ok(t)(RemoveSkill("lint"))
	if m, _ := filepath.Glob(filepath.Join(BackupDir(), "*", "skills", "lint", "SKILL.md")); len(m) != 1 {
		t.Errorf("not kept with the backups: %v", m)
	}
}
