package stream

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
)

func TestWriterFramingAndHeaders(t *testing.T) {
	rec := httptest.NewRecorder()
	sw := NewWriter(rec)
	if q := sw.Quiet(); q != 1<<63-1 {
		t.Fatalf("unbegun Quiet() = %v, want max duration", q)
	}
	sw.Comment("keepalive")
	sw.Event("message", map[string]int{"n": 1})
	sw.Event("", json.RawMessage(`{"raw":true}`))
	sw.Event("", "[DONE]")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/event-stream; charset=utf-8" {
		t.Fatalf("Content-Type = %q", ct)
	}
	if conn := rec.Header().Get("Connection"); conn != "keep-alive" {
		t.Fatalf("Connection = %q, want keep-alive", conn)
	}
	want := ": keepalive\nevent: message\ndata: {\"n\":1}\n\ndata: {\"raw\":true}\n\ndata: [DONE]\n\n"
	if got := rec.Body.String(); got != want {
		t.Fatalf("body = %q, want %q", got, want)
	}
	if sw.Quiet() >= 1<<62 {
		t.Fatalf("begun Quiet() should be small, got %v", sw.Quiet())
	}
}

func TestWriterPreservesConnectionCloseAndNewBegunWriter(t *testing.T) {
	rec := httptest.NewRecorder()
	rec.Header().Set("Connection", "close")
	NewWriter(rec).Begin()
	if got := rec.Header().Get("Connection"); got != "close" {
		t.Fatalf("Connection = %q, want close preserved", got)
	}

	rec2 := httptest.NewRecorder()
	rec2.Header().Set("Content-Type", "custom/stream")
	sw := NewBegunWriter(rec2)
	sw.Event("ping", map[string]string{"type": "ping"})
	if got := rec2.Header().Get("Content-Type"); got != "custom/stream" {
		t.Fatalf("NewBegunWriter should not rewrite headers, got Content-Type=%q", got)
	}
	if got := rec2.Header().Get("X-Accel-Buffering"); got != "" {
		t.Fatalf("NewBegunWriter should not call Begin(), got X-Accel-Buffering=%q", got)
	}
	if got := rec2.Body.String(); got != "event: ping\ndata: {\"type\":\"ping\"}\n\n" {
		t.Fatalf("body = %q", got)
	}
}

func TestReadSSEAliveAndBareErrors(t *testing.T) {
	const bare = `{"error":{"code":400,"message":"bad request","status":"INVALID_ARGUMENT"}}`
	in := ": ping\n\nevent: delta\ndata: line1\ndata: line2\n\n" + bare + "\n"
	var events []string
	var alives int
	err := ReadSSEAlive(iotest.OneByteReader(strings.NewReader(in)), func(ev, data string) error {
		events = append(events, ev+"="+data)
		return nil
	}, func() {
		alives++
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0] != "delta=line1\nline2" || events[1] != "="+bare {
		t.Fatalf("events = %q", events)
	}
	if alives != 3 {
		t.Fatalf("alives = %d, want 3 (comment + 2 events)", alives)
	}

	pr, pw := io.Pipe()
	r := BareErrors(pr)
	go pw.Write([]byte("data: {\"text\":\"hel"))
	buf := make([]byte, 64)
	n, err := r.Read(buf)
	if err != nil || string(buf[:n]) != "data: {\"text\":\"hel" {
		t.Fatalf("non-bare line held: %q %v", buf[:n], err)
	}
	pw.Close()
}

func TestCommentOnly(t *testing.T) {
	for _, c := range []struct {
		in   string
		want bool
	}{
		{": keepalive\n", true},
		{": keepalive\n\n", true},
		{"\n: ping\r\n\n", true},
		{"", false},
		{"\n\n", false},
		{"data: {\"a\":1}\n\n", false},
		{": keepalive\ndata: {\"a\":1}\n\n", false},
	} {
		if got := CommentOnly([]byte(c.in)); got != c.want {
			t.Errorf("CommentOnly(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}
