package sessions

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/testenv"
)

const (
	piFirst = "0199aaaa-1111-7222-8333-444455556666"
	piFork  = "0199bbbb-1111-7222-8333-444455556666"
)

var statsNow = time.Date(2026, 9, 28, 12, 0, 0, 0, time.UTC)

func setupMore(t *testing.T) (data, pi string) {
	t.Helper()
	claude, _ := setup(t)
	dir := filepath.Dir(claude)
	data, pi = filepath.Join(dir, "data"), filepath.Join(dir, "pi")
	copyTree(t, "testdata/pi", pi)
	return
}

func writeFile(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func appendText(t *testing.T, path, s string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(s); err != nil {
		t.Fatal(err)
	}
}

func inZone(t *testing.T, hours int) {
	savesDone()
	testenv.Zone(t, time.FixedZone("test", hours*3600))
	t.Cleanup(savesDone)
}

func savesDone() {
	saving.Lock()
	for saving.running {
		saving.Wait()
	}
	saving.Unlock()
}
