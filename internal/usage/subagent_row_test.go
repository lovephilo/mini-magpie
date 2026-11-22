package usage

import (
	"testing"
	"time"
)

// Subagent and ParentAgent are kept when the rows are packed away and read back.
func TestRowKeepsSubagent(t *testing.T) {
	c := &rowChunk{}
	c.add(Row{Record: Record{Time: time.Now(), Agent: "pi", Session: "conv-1", Subagent: "a1", ParentAgent: "a0"}}, "msg", 1, false)
	for _, chunk := range []*rowChunk{c, c.pack().unpack()} {
		if r := chunk.row(0); r.Subagent != "a1" || r.ParentAgent != "a0" || r.Session != "conv-1" || chunk.Strings[chunk.text(&chunk.Rows[0], rowMsg)] != "msg" {
			t.Fatalf("read back: %+v", r)
		}
	}
}
