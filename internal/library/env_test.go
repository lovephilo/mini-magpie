package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnvChecked(t *testing.T) {
	sandbox(t)
	for _, e := range []EnvVar{{Name: "1A"}, {Name: "A-B"}, {Name: ""}, {Name: "A", Value: "x\x00"}, {Name: "A", Agents: []string{"gemini"}}} {
		if _, err := SaveEnv("", e); err == nil {
			t.Errorf("%+v was saved", e)
		}
	}
}

// A variable is carried with the library (anysearch's key, onducoder on
// X). A copy without keys carries its name and no value, and putting it
// neither blanks the key kept here nor writes an empty value into an agent.
func TestEnvIsCarried(t *testing.T) {
	h := sandbox(t)
	settings := piEnvPath(filepath.Join(h, ".pi", "agent"))
	ok(t)(SaveEnv("", EnvVar{Name: "ANYSEARCH_API_KEY", Value: "sk-secret", Agents: []string{"pi"}}))
	keyed, err := Collect()
	if err != nil || keyed.Env == nil || len(*keyed.Env) != 1 || (*keyed.Env)[0].Value != "sk-secret" {
		t.Fatalf("carried: %+v %v", keyed.Env, err)
	}
	bare, _ := Collect()
	bare.WithoutSecrets(func(string) bool { return false }) // whatever the name
	if v := (*bare.Env)[0]; v.Name != "ANYSEARCH_API_KEY" || v.Value != "" {
		t.Fatalf("the key went with a copy without keys: %+v", v)
	}
	if strings.Contains(mustJSON(t, bare), "sk-secret") {
		t.Fatal("the key is in a bundle without keys")
	}
	// this computer's key survives a copy without keys
	ok(t)(Put(bare.WithSecrets(keyed, func(string) bool { return false })))
	if got, _ := readPiEnv(settings); got["ANYSEARCH_API_KEY"] != "sk-secret" {
		t.Fatalf("the key here was blanked: %v", got)
	}
	// a computer with none gets the name, and nothing is written for it
	h2 := sandbox(t)
	path := piEnvPath(filepath.Join(h2, ".pi", "agent"))
	ok(t)(Put(bare))
	l, _ := Collect()
	if len(*l.Env) != 1 || (*l.Env)[0].Value != "" {
		t.Fatalf("name not carried: %+v", l.Env)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("an empty value was written into the agent")
	}
	// a copy with keys brings the key
	ok(t)(Put(keyed))
	if got, _ := readPiEnv(path); got["ANYSEARCH_API_KEY"] != "sk-secret" {
		t.Fatalf("the key didn't arrive: %v", got)
	}
	// one from a magpie that didn't carry them leaves this computer's alone
	old := *keyed
	old.Env = nil
	ok(t)(Put(&old))
	if l, _ := Collect(); len(*l.Env) != 1 {
		t.Fatal("variables lost to an old bundle")
	}
}

// Pi (norcleeh on X) has no setting for variables, so they go into an
// extension magpie writes in its agent folder, which sets them as Pi
// starts. Values of every shape come back as written, the user's own file
// at that path is never written over, a value the user edited there is
// theirs, and the file goes with the last variable, leaving the rest of
// the folder as it is.
func TestEnvPi(t *testing.T) {
	h := sandbox(t)
	dir := filepath.Join(h, ".pi/agent")
	write(t, filepath.Join(dir, "settings.json"), "{}\n")
	write(t, filepath.Join(dir, "extensions/mine.ts"), "export default function () {}\n")
	ext := filepath.Join(dir, "extensions/magpie-env.ts")
	odd := "a \"quoted\" `tick` ${x} \\ \n line sep </script>"

	ok(t)(SaveEnv("", EnvVar{Name: "HTTPS_PROXY", Value: "http://127.0.0.1:7890", Agents: []string{"pi"}}))
	ok(t)(SaveEnv("", EnvVar{Name: "ODD", Value: odd, Agents: []string{"pi"}}))
	s := read(t, ext)
	if !strings.HasPrefix(s, piEnvMark) || !strings.Contains(s, "process.env[name] = value") {
		t.Fatalf("magpie-env.ts:\n%s", s)
	}
	got, err := readPiEnv(ext)
	if err != nil || got["HTTPS_PROXY"] != "http://127.0.0.1:7890" || got["ODD"] != odd || len(got) != 2 {
		t.Fatalf("pi env: %q %v", got, err)
	}
	if strings.Contains(s, " ") {
		t.Errorf("a raw U+2028 ends a JavaScript line:\n%s", s)
	}
	view, err := Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	var piFile string
	for _, a := range view.EnvAgents {
		if a.ID == "pi" {
			piFile = a.File + a.No
		}
	}
	if piFile != ext {
		t.Errorf("the tab offers Pi as %q, want %s", piFile, ext)
	}

	// a value the user changed in the file is theirs from then on
	write(t, ext, strings.Replace(s, `"HTTPS_PROXY":"http://127.0.0.1:7890"`, `"HTTPS_PROXY":"http://proxy:1"`, 1))
	ok(t)(RemoveEnv("HTTPS_PROXY"))
	if got, _ := readPiEnv(ext); got["HTTPS_PROXY"] != "http://proxy:1" || got["ODD"] != odd {
		t.Errorf("the user's edited value was taken out: %q", got)
	}
	// unticking Pi takes out what magpie wrote, and only that
	ok(t)(EnvAgents("ODD", nil))
	if got, _ := readPiEnv(ext); got["ODD"] != "" || got["HTTPS_PROXY"] != "http://proxy:1" {
		t.Errorf("after unticking Pi: %q", got)
	}
	if err := os.Remove(ext); err != nil {
		t.Fatal(err)
	}
	ok(t)(SaveEnv("", EnvVar{Name: "LAST", Value: "1", Agents: []string{"pi"}}))
	ok(t)(RemoveEnv("LAST"))
	if _, err := os.Stat(ext); !os.IsNotExist(err) {
		t.Errorf("magpie-env.ts stayed with nothing in it: %v", err)
	}
	if read(t, filepath.Join(dir, "extensions/mine.ts")) != "export default function () {}\n" {
		t.Error("the user's own extension changed")
	}

	// the user's own file at that path is left as it is, and says why
	own := "// my own env\nprocess.env.A = 'x';\n"
	write(t, ext, own)
	res, err := SaveEnv("", EnvVar{Name: "A", Value: "1", Agents: []string{"pi"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Problems) != 1 || read(t, ext) != own {
		t.Errorf("the user's own magpie-env.ts: %+v\n%s", res.Problems, read(t, ext))
	}
}
