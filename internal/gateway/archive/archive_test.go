package archive

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSpoolBoundedAndUnlimited(t *testing.T) {
	sp := &Spool{Limit: 5, Pattern: "magpie-spool-test-*"}
	sp.Add([]byte("abc"))
	sp.Add([]byte("defgh"))
	if sp.Size() != 8 || !sp.Cut() {
		t.Fatalf("size=%d cut=%v, want 8, true", sp.Size(), sp.Cut())
	}
	got, err := sp.Read()
	if err != nil || string(got) != "abcde" {
		t.Fatalf("Read = %q, %v; want abcde", got, err)
	}

	unbounded := &Spool{Limit: -1}
	unbounded.Add([]byte("hello "))
	unbounded.Add([]byte("world"))
	if unbounded.Size() != 11 || unbounded.Cut() {
		t.Fatalf("unbounded size=%d cut=%v", unbounded.Size(), unbounded.Cut())
	}
	got, err = unbounded.Read()
	if err != nil || string(got) != "hello world" {
		t.Fatalf("unbounded Read = %q, %v", got, err)
	}
}

func TestNameAndIsObject(t *testing.T) {
	name, id := NewID(time.Date(2026, 10, 2, 11, 22, 33, 0, time.UTC))
	date, gotID, ok := strings.Cut(name, "/")
	if !ok || date != "2026-10-02" || gotID != id {
		t.Fatalf("NewID = %q, %q", name, id)
	}
	obj, ok := Name(date, id)
	if !ok || !IsObject(obj) {
		t.Fatalf("Name(%q, %q) = %q, %v", date, id, obj, ok)
	}
	for _, bad := range []string{
		"archive/../../settings.json",
		"archive/2026-13-01/101010-00ff.json",
		"archive/2026-10-01/101010-00FF.json",
		"other/2026-10-01/101010-00ff.json",
	} {
		if IsObject(bad) {
			t.Errorf("IsObject(%q) = true, want false", bad)
		}
	}
}

func TestDiskArchivePutOpenAndEvict(t *testing.T) {
	d := &DiskArchive{Dir: t.TempDir(), Cap: func() int64 { return 250 }}
	ctx := context.Background()
	body := []byte(strings.Repeat("x", 100))
	n1 := "archive/2026-10-01/100001-00000000000000aa.json"
	n2 := "archive/2026-10-01/100002-00000000000000aa.json"
	n3 := "archive/2026-10-02/100003-00000000000000aa.json"
	for _, n := range []string{n1, n2, n3} {
		if err := d.Put(ctx, n, body); err != nil {
			t.Fatal(err)
		}
	}
	// Total 300 > 250: oldest (n1) evicted down to 200 <= 225.
	if _, _, err := d.Open(ctx, n1); err != ErrNotArchived {
		t.Fatalf("oldest n1 still openable: %v", err)
	}
	rc, size, err := d.Open(ctx, n3)
	if err != nil || size != 100 {
		t.Fatalf("Open n3: %d, %v", size, err)
	}
	got, _ := io.ReadAll(rc)
	rc.Close()
	if string(got) != string(body) {
		t.Fatalf("n3 content mismatch")
	}
}

type fakeKeeper struct {
	mu      sync.Mutex
	objs    map[string][]byte
	where   string
	deletes int
}

func (f *fakeKeeper) Put(_ context.Context, name string, data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.objs[name] = data
	return nil
}

func (f *fakeKeeper) Each(_ context.Context, prefix string, fn func(string, int64)) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for k, v := range f.objs {
		if strings.HasPrefix(k, prefix) {
			fn(k, int64(len(v)))
		}
	}
	return nil
}

func (f *fakeKeeper) Delete(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deletes++
	delete(f.objs, name)
	return nil
}

func (f *fakeKeeper) Where() string { return f.where }

func TestKeepBucketBoundedPreservesForeignKeys(t *testing.T) {
	fk := &fakeKeeper{objs: map[string][]byte{}, where: t.Name()}
	t.Cleanup(SetBucket(func() (Putter, bool) { return fk, true }))
	t.Cleanup(SetBucketCap(func() int64 { return 200 }))
	t.Cleanup(SetFirstPruneDelay(0))

	for i := range 4 {
		name := fmt.Sprintf("archive/2026-10-01/10000%d-00000000000000aa.json", i)
		fk.objs[name] = []byte(strings.Repeat("a", 100))
	}
	fk.objs["archive/notes.txt"] = []byte(strings.Repeat("f", 1000))

	KeepBucketBounded(context.Background())

	if _, ok := fk.objs["archive/notes.txt"]; !ok {
		t.Fatal("foreign object removed")
	}
	if fk.deletes != 3 {
		t.Fatalf("deletes = %d, want 3 (400 -> 100 <= 180)", fk.deletes)
	}
}

func TestHeaderLogAndScrubbing(t *testing.T) {
	var captured *HeaderLog
	h := HeaderLogged(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = HeaderLogOf(r.Context())
		upReq, err := http.NewRequestWithContext(r.Context(), "POST", "https://user:pass@api.example.com/v1/chat?key=secret-key&ok=1#frag", nil)
		if err != nil {
			t.Fatal(err)
		}
		upReq.Header.Set("Authorization", "Bearer top-secret-token")
		upReq.Header.Set("X-Trace", "keep-me")
		done := UpstreamBegins(upReq, "")
		done(&http.Response{StatusCode: 200, Proto: "HTTP/2.0", Header: http.Header{"Set-Cookie": {"sid=secret"}}}, nil)
	}))

	req := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	req.Header.Set("Authorization", "Bearer client-secret")
	req.Header.Set("User-Agent", "pi/1.0")
	h.ServeHTTP(httptest.NewRecorder(), req)

	got := captured.Masked()
	if got == nil || len(got.Upstream) != 1 {
		t.Fatalf("Masked = %+v", got)
	}
	if got.Request["Authorization"][0] == "Bearer client-secret" || got.Request["User-Agent"][0] != "pi/1.0" {
		t.Fatalf("Request headers = %+v", got.Request)
	}
	u := got.Upstream[0]
	if strings.Contains(u.URL, "secret-key") || strings.Contains(u.URL, "pass") || strings.Contains(u.URL, "frag") {
		t.Fatalf("URL not scrubbed: %s", u.URL)
	}
	if u.Request["Authorization"][0] == "Bearer top-secret-token" || u.Request["X-Trace"][0] != "keep-me" {
		t.Fatalf("Upstream request headers = %+v", u.Request)
	}
	if u.Response["Set-Cookie"][0] == "sid=secret" {
		t.Fatalf("Upstream response cookie not scrubbed: %+v", u.Response)
	}

	parsed, _ := url.Parse("https://example.com/path?api_key=abc&ok=1")
	if s := ScrubURL(parsed); strings.Contains(s, "abc") || !strings.Contains(s, "ok=1") {
		t.Fatalf("ScrubURL = %s", s)
	}
}
