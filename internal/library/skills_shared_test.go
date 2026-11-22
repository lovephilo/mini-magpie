package library

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func alwaysOf(t *testing.T, name string) []string {
	t.Helper()
	v, err := Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range v.Skills {
		if s.Name == name {
			return s.Always
		}
	}
	t.Fatalf("no skill %s in the view", name)
	return nil
}

// usrname1833: Pi reads ~/.agents/skills itself, from 0.54.0 (its
// CHANGELOG, package-manager.js userAgentsSkillsDir). Pi uses that folder
// without a second link and older versions use their own folder.
func TestPiReadsSharedSkillsFromItsVersion(t *testing.T) {
	h := sandbox(t)
	shared := filepath.Join(h, ".agents/skills")
	skill(t, filepath.Join(shared, "orch"), "orch", "Orchestrate")
	own := filepath.Join(h, ".pi/agent/skills/orch")

	setPiVersion(t, "0.53.0")
	ok(t)(ImportSkill("orch"))
	ok(t)(SkillAgents("orch", []string{"pi"}))
	if !ours(own, "orch") || slices.Contains(alwaysOf(t, "orch"), "pi") {
		t.Error("older Pi should get its own link")
	}
	setPiVersion(t, "0.54.0")
	ok(t)(Sync())
	if _, err := os.Lstat(own); !os.IsNotExist(err) || !slices.Contains(alwaysOf(t, "orch"), "pi") {
		t.Errorf("newer Pi should read only ~/.agents/skills: %v", err)
	}
	setPiVersion(t, "")
	ok(t)(Sync())
	if !ours(own, "orch") || slices.Contains(alwaysOf(t, "orch"), "pi") {
		t.Error("Pi of unknown version should get its own link")
	}
}

// usrname1833: the library's skills can go into ~/.agents/skills too, as
// magpie's links to the library's folders, so every agent and tool that
// reads that folder has every skill. Off (the default) is as before;
// turning it off takes out magpie's links there and nothing else.
func TestSkillsWhereShared(t *testing.T) {
	h := sandbox(t, "claude", "goose")
	setPiVersion(t, "0.70.0")
	src := filepath.Join(h, "src/skills")
	skill(t, filepath.Join(src, "pdf"), "pdf", "Read PDFs")
	skill(t, filepath.Join(src, "mine"), "mine", "Mine")
	shared := filepath.Join(h, ".agents/skills")
	// the user's own skills there: one magpie has no skill by, and one by
	// a name the library has, with other files
	skill(t, filepath.Join(shared, "theirs"), "theirs", "Theirs")
	write(t, filepath.Join(shared, "mine", "SKILL.md"), "---\nname: mine\ndescription: Not the library's\n---\n")
	pdf := filepath.Join(shared, "pdf")
	pi, cl := filepath.Join(h, ".pi/agent/skills/pdf"), filepath.Join(h, ".claude/skills/pdf")

	ok(t)(InstallSkills(src, []string{"pdf"}, []string{"claude", "pi"}))
	if _, err := os.Lstat(pdf); !os.IsNotExist(err) {
		t.Fatalf("the default put pdf in ~/.agents/skills: %v", err)
	}
	if !ours(pi, "pdf") {
		t.Fatal("pi hasn't pdf")
	}
	if v, _ := Read(nil); v.SharedSkills || v.SharedDir != shared {
		t.Errorf("view: shared %v at %q", v.SharedSkills, v.SharedDir)
	}

	if _, err := SetSkillsWhere("everywhere"); err == nil {
		t.Error("a place it doesn't know was taken")
	}
	ok(t)(SetSkillsWhere(SkillsInShared))
	if !ours(pdf, "pdf") || !linked(pdf) {
		t.Fatal("pdf isn't magpie's link in ~/.agents/skills")
	}
	// a sync leaves the link as it is, not taken out and made again,
	// which a reader of the folder would find missing in between
	was, _ := os.Lstat(pdf)
	ok(t)(Sync())
	if now, err := os.Lstat(pdf); err != nil || !os.SameFile(was, now) {
		t.Errorf("a sync made the link again: %v", err)
	}
	// pi reads that folder: no second link; claude doesn't: its stays
	if _, err := os.Lstat(pi); !os.IsNotExist(err) {
		t.Errorf("pi keeps a second link: %v", err)
	}
	if !ours(cl, "pdf") {
		t.Error("claude lost its link")
	}
	a := slices.Sorted(slices.Values(alwaysOf(t, "pdf")))
	if !slices.Equal(a, []string{"goose", "pi"}) {
		t.Errorf("agents that always have pdf: %v", a)
	}
	if v, _ := Read(nil); !v.SharedSkills {
		t.Error("the view doesn't say skills go to ~/.agents/skills")
	}
	// the user's own are as they were
	if _, err := os.Stat(filepath.Join(shared, "theirs", "SKILL.md")); err != nil {
		t.Error("the user's own skill went")
	}

	// a library skill by a name the user has there with other files:
	// theirs stays; an agent that doesn't read the folder gets the
	// library's, and one that does (Pi) has a skill of its own by that
	// name, the user's to settle, with no second one beside it
	r, err := InstallSkills(src, []string{"mine"}, []string{"claude", "pi"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Problems) != 1 || r.Problems[0].Agent != "pi" || !r.Problems[0].Own {
		t.Errorf("problems: %+v", r.Problems)
	}
	if _, err := os.Lstat(filepath.Join(h, ".pi/agent/skills/mine")); !os.IsNotExist(err) {
		t.Errorf("pi has the library's mine beside the user's: %v", err)
	}
	if !ours(filepath.Join(h, ".claude/skills/mine"), "mine") {
		t.Error("claude hasn't the library's mine")
	}
	if ours(filepath.Join(shared, "mine"), "mine") || !strings.Contains(read(t, filepath.Join(shared, "mine", "SKILL.md")), "Not the library's") {
		t.Error("the user's own mine was written over")
	}
	ok(t)(KeepAgentSkill("mine", "pi"))

	// off on this computer: out of ~/.agents/skills, and pi's own is back
	ok(t)(SkillHere("pdf", false))
	if _, err := os.Lstat(pdf); !os.IsNotExist(err) {
		t.Errorf("a skill off here stays in ~/.agents/skills: %v", err)
	}
	ok(t)(SkillHere("pdf", true))
	if !ours(pdf, "pdf") {
		t.Error("on again, pdf isn't back")
	}

	// a skill unticked everywhere is still in the shared folder
	ok(t)(SkillAgents("pdf", nil))
	if !ours(pdf, "pdf") {
		t.Error("unticked, pdf left ~/.agents/skills")
	}

	// back to each agent's folder: magpie's links there go, nothing else
	ok(t)(SkillAgents("pdf", []string{"claude", "pi"}))
	r, err = SetSkillsWhere(SkillsInAgents)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Problems) != 0 {
		t.Errorf("problems: %+v", r.Problems)
	}
	if _, err := os.Lstat(pdf); !os.IsNotExist(err) {
		t.Errorf("pdf stays in ~/.agents/skills: %v", err)
	}
	if !ours(pi, "pdf") {
		t.Error("pi hasn't its own link back")
	}
	if slices.Contains(alwaysOf(t, "pdf"), "pi") {
		t.Error("pi still said to have it always")
	}
	for _, n := range []string{"theirs", "mine"} {
		if _, err := os.Stat(filepath.Join(shared, n, "SKILL.md")); err != nil {
			t.Errorf("the user's own %s went", n)
		}
	}
	if _, err := os.Stat(filepath.Join(skillDir("pdf"), "SKILL.md")); err != nil {
		t.Error("the library's pdf went")
	}
}

// A plugin that declares ~/.agents/skills can be unticked while the
// setting keeps its skill in the shared folder.
func TestSkillsWhereSharedWithPlugin(t *testing.T) {
	h := sandbox(t, "goose")
	src := filepath.Join(h, "src/skills")
	skill(t, filepath.Join(src, "pdf"), "pdf", "Read PDFs")
	pdf := filepath.Join(h, ".agents/skills/pdf")
	ok(t)(InstallSkills(src, []string{"pdf"}, []string{"goose"}))
	if !ours(pdf, "pdf") {
		t.Fatal("the plugin wasn't given pdf in its declared folder")
	}
	ok(t)(SetSkillsWhere(SkillsInShared))
	ok(t)(SkillAgents("pdf", nil))
	if !ours(pdf, "pdf") {
		t.Fatal("unticking the plugin took pdf out of the shared folder")
	}
	ok(t)(Sync())
	if !ours(pdf, "pdf") {
		t.Fatal("a second sync took pdf out")
	}
	ok(t)(SetSkillsWhere(SkillsInAgents))
	if _, err := os.Lstat(pdf); !os.IsNotExist(err) {
		t.Errorf("pdf stays: %v", err)
	}
}
