package profile

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/agent"
)

// Empty values mean Pi's default. Snapshots keep them through a save and load.
func TestSnapshotRestoresDefaults(t *testing.T) {
	for _, c := range []struct{ field, value string }{
		{"model", "custom/demo"},
		{"effort", "high"},
	} {
		t.Run("pi."+c.field, func(t *testing.T) {
			sandbox(t)
			a := must[*agent.Agent](t)(agent.Find("pi"))
			f := a.Field(c.field)
			if f == nil || f.Get() != "" {
				t.Fatalf("%s is not at its default", c.field)
			}
			p := must[Profile](t)(Snapshot())
			key := "pi." + c.field
			if v, ok := p.Fields[key]; !ok || v != "" {
				t.Errorf("snapshot omitted default %s: %+v", key, p.Fields)
			}
			if _, ok := p.Fields["gemini.model"]; ok {
				t.Error("snapshot included an undetected agent")
			}
			if err := Save("defaults", p); err != nil {
				t.Fatal(err)
			}
			ps := must[map[string]Profile](t)(Load())
			if v, ok := ps["defaults"].Fields[key]; !ok || v != "" {
				t.Errorf("saved snapshot omitted default %s", key)
			}
			if err := a.Apply(c.field, c.value); err != nil {
				t.Fatal(err)
			}
			if f.Get() == "" {
				t.Fatalf("%s did not change", c.field)
			}
			got := must[Applied](t)(Apply(ps["defaults"]))
			if f.Get() != "" || got.Changed == 0 {
				t.Errorf("%s stayed %q instead of its default; applied %+v", key, f.Get(), got)
			}
			if again := must[Applied](t)(Apply(ps["defaults"])); again.Changed != 0 {
				t.Errorf("applying defaults twice: %+v", again)
			}
		})
	}
}

// Existing partial snapshots leave missing fields alone. An explicit
// empty value, already supported by Apply, resets only that field.
func TestPartialProfileKeepsMissingFields(t *testing.T) {
	h := sandbox(t)
	path := filepath.Join(h, ".pi/agent/settings.json")
	write(t, path, `{"defaultProvider":"custom","defaultModel":"demo","defaultThinkingLevel":"high","theme":"dark"}`)
	write(t, Path(), `{"legacy":{"pi.model":""}}`)
	ps := must[map[string]Profile](t)(Load())
	if len(ps["legacy"].Fields) != 1 {
		t.Fatalf("legacy fields: %+v", ps["legacy"].Fields)
	}
	if got := must[Applied](t)(Apply(ps["legacy"])); got.Changed != 1 {
		t.Fatalf("applied legacy profile: %+v", got)
	}
	a := must[*agent.Agent](t)(agent.Find("pi"))
	if a.Field("model").Get() != "" || a.Field("effort").Get() != "high" {
		t.Fatalf("an explicit reset changed missing fields: %+v", a.Values())
	}
	var settings map[string]any
	if err := json.Unmarshal([]byte(read(t, path)), &settings); err != nil {
		t.Fatal(err)
	}
	if len(settings) != 2 || settings["theme"] != "dark" {
		t.Fatalf("unrelated Pi settings changed: %+v", settings)
	}
}

// Defaults stored in snapshots must not add blank model entries to the
// short summary; non-default models still appear in display order.
func TestSummaryDefaults(t *testing.T) {
	for _, c := range []struct {
		fields map[string]string
		want   string
	}{
		{map[string]string{"claude.model": "", "codex.model": "", "codex.effort": ""}, ""},
		{map[string]string{"claude.model": "", "codex.model": "gpt-5.5"}, "codex gpt-5.5"},
		{map[string]string{"claude.model": "opus", "codex.model": "gpt-5.5"}, "claude opus · codex gpt-5.5"},
	} {
		if got := Summary(Profile{Fields: c.fields}); got != c.want {
			t.Errorf("summary %q, want %q", got, c.want)
		}
	}
}
