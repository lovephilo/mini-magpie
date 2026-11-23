package stream

import (
	"io"
	"strings"
	"testing"
	"time"
)

// The clock runs while the transport holds a chunk, not while the body
// makes one, and stops at the body's end.
func TestStallBodyClock(t *testing.T) {
	const after = 30 * time.Millisecond
	t.Run("a slow source is not a stall", func(t *testing.T) {
		fired := make(chan struct{}, 1)
		pr, pw := io.Pipe()
		b := &stallBody{ReadCloser: pr, after: after, onStall: func() { fired <- struct{}{} }}
		defer b.Close()
		go func() {
			for range 3 {
				time.Sleep(3 * after)
				pw.Write([]byte("x"))
			}
			pw.Close()
		}()
		// reads taking 3x the bound each: the clock only runs between them
		buf := make([]byte, 1)
		for {
			if _, err := b.Read(buf); err != nil {
				break
			}
			// consumed at once
		}
		select {
		case <-fired:
			t.Fatal("a source that was slow to make its chunks counted as a stall")
		case <-time.After(4 * after):
		}
	})
	t.Run("a held chunk is a stall", func(t *testing.T) {
		fired := make(chan struct{}, 1)
		b := &stallBody{ReadCloser: io.NopCloser(strings.NewReader("abcdef")), after: after, onStall: func() { fired <- struct{}{} }}
		defer b.Close()
		if _, err := b.Read(make([]byte, 2)); err != nil {
			t.Fatal(err)
		}
		select {
		case <-fired:
		case <-time.After(30 * time.Second):
			t.Fatal("a chunk the sender held never ended the try")
		}
	})
	t.Run("the end of the body stops it", func(t *testing.T) {
		fired := make(chan struct{}, 1)
		b := &stallBody{ReadCloser: io.NopCloser(strings.NewReader("ab")), after: after, onStall: func() { fired <- struct{}{} }}
		defer b.Close()
		buf := make([]byte, 8)
		for {
			if _, err := b.Read(buf); err != nil {
				break
			}
		}
		select {
		case <-fired:
			t.Fatal("a body read to its end was cut afterwards")
		case <-time.After(4 * after):
		}
	})
}

func TestSetBodyStallRestore(t *testing.T) {
	if got := BodyStall(); got != DefaultBodyStall {
		t.Fatalf("default BodyStall() = %v, want %v", got, DefaultBodyStall)
	}
	restore := SetBodyStall(250 * time.Millisecond)
	if got := BodyStall(); got != 250*time.Millisecond {
		restore()
		t.Fatalf("overridden BodyStall() = %v, want 250ms", got)
	}
	restore()
	if got := BodyStall(); got != DefaultBodyStall {
		t.Fatalf("restored BodyStall() = %v, want %v", got, DefaultBodyStall)
	}
}
