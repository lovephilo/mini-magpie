package masking

import (
	"testing"

	"github.com/lovephilo/mini-magpie/internal/gwmw"
)

func TestPortRegistrationsStackAndDisposeOutOfOrder(t *testing.T) {
	rmA := SetModelBusy(func() string { return "A" })
	rmB := SetModelBusy(func() string { return "B" })
	if got := ModelBusy(); got != "B" {
		t.Fatalf("after A,B registered: ModelBusy() = %q, want B", got)
	}
	// Disposing A first must not clobber B, and disposing A twice is a no-op.
	rmA()
	rmA()
	if got := ModelBusy(); got != "B" {
		t.Fatalf("after A disposed out of order: ModelBusy() = %q, want B", got)
	}
	rmB()
	rmB()
	if got := ModelBusy(); got != "" {
		t.Fatalf("after B disposed: ModelBusy() = %q, want empty", got)
	}

	rmP1 := SetPreview(func(s string) (string, []gwmw.Hit, bool) { return "p1:" + s, nil, false })
	rmP2 := SetPreview(func(s string) (string, []gwmw.Hit, bool) { return "p2:" + s, nil, false })
	if out, _, _ := Preview("x"); out != "p2:x" {
		t.Fatalf("after P1,P2 registered: Preview() = %q, want p2:x", out)
	}
	rmP1()
	rmP1()
	if out, _, _ := Preview("x"); out != "p2:x" {
		t.Fatalf("after P1 disposed out of order: Preview() = %q, want p2:x", out)
	}
	rmP2()
	rmP2()
}
