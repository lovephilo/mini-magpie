package library

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/testenv"
)

const fakeRTK = `#!/bin/sh
case "$1" in
--version) echo "rtk 9.9.9"; exit 0 ;;
gain) echo '{"summary":{"total_commands":3,"total_input":100,"total_saved":60,"avg_savings_pct":60}}'; exit 0 ;;
esac
shift 2
case "$*" in
"--agent pi --auto-patch") /bin/mkdir -p "$HOME/.pi/agent/extensions"; echo x > "$HOME/.pi/agent/extensions/rtk.ts" ;;
*) echo "unknown: $*" >&2; exit 2 ;;
esac
`

func TestRTK(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake rtk is a shell script")
	}
	h := sandbox(t)
	bin := filepath.Join(h, "bin")
	rtk := filepath.Join(bin, "rtk")
	testenv.Program(t, rtk, fakeRTK)
	t.Setenv("PATH", bin)
	v := ReadRTK()
	if v.Version != "9.9.9" || v.Gain == nil || v.Gain.Saved != 60 {
		t.Fatalf("version %q, gain %+v", v.Version, v.Gain)
	}
	if len(v.Agents) != 1 || v.Agents[0].ID != "pi" || v.Agents[0].On {
		t.Fatalf("agents: %+v", v.Agents)
	}
	v, err := SetRTK("pi", true)
	if err != nil || len(v.Agents) != 1 || !v.Agents[0].On {
		t.Fatalf("enabling RTK for Pi: %+v, %v", v, err)
	}
	if err := os.Remove(rtk); err != nil {
		t.Fatal(err)
	}
	v, err = SetRTK("pi", false)
	if err != nil || v.Path != "" || len(v.Agents) != 1 || v.Agents[0].On || !slices.Equal(v.Restart, []string{"pi"}) {
		t.Fatalf("removing Pi's extension without RTK: %+v, %v", v, err)
	}
	if _, err := os.Stat(filepath.Join(h, ".pi/agent/extensions/rtk.ts")); !os.IsNotExist(err) {
		t.Errorf("Pi's extension after disabling: %v", err)
	}
	if v.Backup == "" || read(t, filepath.Join(v.Backup, "pi", "rtk.ts")) != "x\n" {
		t.Errorf("Pi's extension wasn't backed up in %q", v.Backup)
	}
}

// #741: the RTK page said "nothing saved yet" while rtk gain had records.
// rtk's stdout and stderr were read as one, so anything rtk warned about on
// stderr (an outdated hook, a console code page, a table it can't find) went
// in front of the JSON and none of it was read; stdout is now read alone,
// a line around the JSON object is passed over, and an rtk gain that fails
// or prints nothing readable is said instead of "nothing saved".
func TestRTKGainRead(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake rtk is a shell script")
	}
	h := sandbox(t)
	bin := filepath.Join(h, "bin")
	gain := func(body string) {
		t.Helper()
		testenv.Program(t, filepath.Join(bin, "rtk"), "#!/bin/sh\ncase \"$1\" in\n--version) echo 'rtk 0.51.0'; exit 0 ;;\ngain) "+body+" ;;\nesac\nexit 2\n")
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+"/bin"+string(os.PathListSeparator)+"/usr/bin")
	summary := `{"summary":{"total_commands":42,"total_input":9000,"total_output":1000,"total_saved":8000,"avg_savings_pct":88.9,"total_time_ms":10,"avg_time_ms":0},"daily":[{"date":"2026-10-03","commands":42,"input_tokens":9000,"output_tokens":1000,"saved_tokens":8000,"savings_pct":88.9,"total_time_ms":10,"avg_time_ms":0}]}`

	gain(`echo '[rtk] warning: no decoder for console code page 936; non-UTF-8 output will be shown with replacement characters' >&2; echo '` + summary + `'; exit 0`)
	if v := ReadRTK(); v.Gain == nil || v.Gain.Commands != 42 || v.Gain.Saved != 8000 || len(v.Days) != 1 || v.GainErr != "" {
		t.Fatalf("stderr warning: gain %+v, days %+v, err %q", v.Gain, v.Days, v.GainErr)
	}
	gain(`echo '[rtk] notice: tee files moved'; echo '` + summary + `'; exit 0`)
	if v := ReadRTK(); v.Gain == nil || v.Gain.Commands != 42 {
		t.Fatalf("stdout notice: gain %+v, err %q", v.Gain, v.GainErr)
	}
	// no commands yet: nothing saved, and nothing wrong
	gain(`echo '{"summary":{"total_commands":0,"total_input":0,"total_saved":0,"avg_savings_pct":0}}'; exit 0`)
	if v := ReadRTK(); v.Gain != nil || v.GainErr != "" {
		t.Fatalf("empty: gain %+v, err %q", v.Gain, v.GainErr)
	}
	gain(`echo 'Error: Failed to initialize tracking database' >&2; echo 'Caused by: database is locked' >&2; exit 1`)
	if v := ReadRTK(); v.Gain != nil || v.GainErr != "rtk gain: Error: Failed to initialize tracking database Caused by: database is locked" {
		t.Fatalf("failed: gain %+v, err %q", v.Gain, v.GainErr)
	}
	gain(`echo 'No tracking data yet.'; exit 0`)
	if v := ReadRTK(); v.Gain != nil || v.GainErr != "rtk gain printed no summary magpie can read: No tracking data yet." {
		t.Fatalf("not JSON: gain %+v, err %q", v.Gain, v.GainErr)
	}
}

// TestRTKGainRealDaily reads what rtk 1.0.1 itself printed for rtk gain
// --daily --format json (testdata/rtk-gain-daily.json, made by real rtk from
// its own history.db): every day comes through, oldest first, and the days
// add up to the summary, so the Library chart's bars and its range total are
// rtk's own numbers (jasonchia58 on X read the chart's scale as the total).
func TestRTKGainRealDaily(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "rtk-gain-daily.json"))
	if err != nil {
		t.Fatal(err)
	}
	g, days, why := parseGain(string(raw))
	if g == nil || why != "" {
		t.Fatalf("gain %+v, %q", g, why)
	}
	if g.Commands != 632 || g.Input != 3160000 || g.Saved != 865000 {
		t.Fatalf("summary %+v", g)
	}
	if len(days) != 6 || days[0].Date != "2026-10-23" || days[5].Date != "2026-11-12" {
		t.Fatalf("days %+v", days)
	}
	var c int
	var in, saved int64
	for _, d := range days {
		c, in, saved = c+d.Commands, in+d.Input, saved+d.Saved
	}
	if c != g.Commands || in != g.Input || saved != g.Saved {
		t.Fatalf("days add up to %d commands, %d in, %d saved; summary %+v", c, in, saved, g)
	}
	if days[1].Input != 1205000 || days[1].Saved != 361500 {
		t.Fatalf("the day with most input: %+v", days[1])
	}
}
