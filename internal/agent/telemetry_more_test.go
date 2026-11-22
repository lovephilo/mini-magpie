package agent

import (
	"strings"
	"testing"
)

// daoche_wuzui on X: turn telemetry off for every agent where it can be.
// Each of these has its own switch in its own config, from its source.
var moreTelemetry = []struct {
	name, file, before, off string
	of                      func(home string) *Agent
	keys                    []string
	// theirs keeps telemetry on in the user's own words
	theirs string
	// own already turns it off
	own string
}{
	{"pi", ".pi/agent/settings.json", `{"theme": "dark"}`, `"enableInstallTelemetry": false`,
		pi, []string{"enableInstallTelemetry"}, `{"enableInstallTelemetry": true}`, `{"enableInstallTelemetry": false}`},
}

// has: the file says off, however it spaces it
func has(body, off string) bool {
	squash := strings.NewReplacer(" ", "", "\n", "")
	return strings.Contains(squash.Replace(body), squash.Replace(off))
}

func TestMoreAgentsTelemetrySwitch(t *testing.T) {
	for _, c := range moreTelemetry {
		t.Run(c.name, func(t *testing.T) {
			home, path := telemetryHome(t, c.file, c.before)
			a := c.of(home)
			if st := telemetryOf(t, a); st.Off || len(st.Own) != 0 || strings.Join(st.Keys, ",") != strings.Join(c.keys, ",") {
				t.Fatalf("before: %+v", st)
			}
			if err := a.SetTelemetry(true); err != nil {
				t.Fatal(err)
			}
			got := readFile(path)
			if !has(got, c.off) {
				t.Fatalf("off:\n%s", got)
			}
			if st := telemetryOf(t, c.of(home)); !st.Off || len(st.Own) != 0 {
				t.Fatalf("after off: %+v", st)
			}
			if err := a.SetTelemetry(true); err != nil || readFile(path) != got {
				t.Fatalf("off again: %v\n%s", err, readFile(path))
			}
			if err := c.of(home).SetTelemetry(false); err != nil {
				t.Fatal(err)
			}
			if after := readFile(path); has(after, c.off) || !strings.Contains(after, strings.Fields(c.before)[0]) {
				t.Fatalf("on:\n%s", after)
			}
		})
	}
}

// A value of the user's that keeps telemetry on is never written over; one
// that already turns it off stays theirs when magpie's goes.
func TestMoreAgentsTelemetryLeavesTheUsers(t *testing.T) {
	for _, c := range moreTelemetry {
		t.Run(c.name, func(t *testing.T) {
			home, path := telemetryHome(t, c.file, c.theirs)
			if err := c.of(home).SetTelemetry(true); err == nil {
				t.Fatal("the user's on was written over")
			}
			if readFile(path) != c.theirs {
				t.Fatalf("written:\n%s", readFile(path))
			}
			home, path = telemetryHome(t, c.file, c.own)
			a := c.of(home)
			if st := telemetryOf(t, a); !st.Off || len(st.Own) != 1 {
				t.Fatalf("their own off: %+v", st)
			}
			if err := a.SetTelemetry(true); err != nil {
				t.Fatal(err)
			}
			if err := c.of(home).SetTelemetry(false); err == nil {
				t.Fatal("their own off was taken as magpie's")
			}
			if readFile(path) != c.own {
				t.Fatalf("changed:\n%s", readFile(path))
			}
		})
	}
}

// A config that doesn't parse is unknown: nothing is written.
func TestMoreAgentsTelemetryUnreadable(t *testing.T) {
	bad := map[string]string{"pi": `{"x": [`}
	for _, c := range moreTelemetry {
		t.Run(c.name, func(t *testing.T) {
			home, path := telemetryHome(t, c.file, bad[c.name])
			a := c.of(home)
			if _, err := a.Telemetry.Get(); err == nil {
				t.Fatal("an unreadable config read as a state")
			}
			if err := a.SetTelemetry(true); err == nil {
				t.Fatal("off written into an unreadable config")
			}
			if readFile(path) != bad[c.name] {
				t.Fatalf("written:\n%s", readFile(path))
			}
		})
	}
}

// Pi detected after the global control is enabled receives the same setting.
func TestTelemetryAllReachesPiFoundLater(t *testing.T) {
	_, path := telemetryHome(t, ".pi/agent/settings.json", "")
	t.Setenv("PATH", t.TempDir())
	a := mustFind(t, "pi")
	if a.Detected() {
		t.Fatal("Pi was detected before its config was created")
	}
	if err := SetTelemetryAll(true); err != nil {
		t.Fatal(err)
	}
	writeAt(t, path, `{"theme":"dark"}`)
	if !a.Detected() {
		t.Fatal("Pi was not detected after its config was created")
	}
	if err := KeepTelemetryOff(a); err != nil {
		t.Fatal(err)
	}
	if v, ok := jsonAt(t, path, "enableInstallTelemetry"); !ok || v != false {
		t.Fatalf("Pi detected later was not turned off:\n%s", readFile(path))
	}
	if err := SetTelemetryAll(false); err != nil {
		t.Fatal(err)
	}
	if _, ok := jsonAt(t, path, "enableInstallTelemetry"); ok {
		t.Errorf("the global setting left its value:\n%s", readFile(path))
	}
}
