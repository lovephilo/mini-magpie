package provider

import (
	"fmt"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/catalog"
)

// Each of a provider's models is asked whether it decides, and each ask
// copied the provider's whole decision list (0.4 GB of a real config's
// 4 GB over 20 polls of the Providers and Agents pages). An ask reads the
// list kept, and answers as the list does.
func TestDecidesModelCopiesNoList(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	r := normalize(Provider{ID: "office", Preset: RemoteMagpiePreset, Chat: "http://127.0.0.1:1/typesafe"})
	var ms []catalog.Model
	for i := range 2000 {
		ms = append(ms, catalog.Model{ID: fmt.Sprintf("m-%d", i), Decides: i%2 == 0})
	}
	if err := catalog.SaveLive(r.ID, r.Chat, ms); err != nil {
		t.Fatal(err)
	}
	fetchedEarlier(t, catalog.LivePath(r.ID))
	if !r.DecidesModel("m-1998") || r.DecidesModel("m-1999") || r.DecidesModel("m-x") {
		t.Fatal("a remote magpie's decision models are not the ones its list marks")
	}
	listed := bytesPer(func() { r.decideListed() })
	if n := bytesPer(func() { r.DecidesModel("m-1998") }); n*20 > listed {
		t.Fatalf("a remote magpie's ask took %d bytes, the list %d", n, listed)
	}
}

// bytesPer is what one call of f allocates, in bytes, over 20 calls.
func bytesPer(f func()) uint64 {
	f()
	var a, b runtime.MemStats
	runtime.ReadMemStats(&a)
	for range 20 {
		f()
	}
	runtime.ReadMemStats(&b)
	return (b.TotalAlloc - a.TotalAlloc) / 20
}

// fetchedEarlier dates f an hour back, as a list fetched earlier is: a file
// written just now is read again on each look, its time too recent to
// tell a later write apart.
func fetchedEarlier(t *testing.T, f string) {
	t.Helper()
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(f, old, old); err != nil {
		t.Fatal(err)
	}
}
