package gateway

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestHistoricalCopilotAutoPicks(t *testing.T) {
	input := []byte(`{"auto":[{"model":"gpt-4.1","via":"/auto","skipped":"unavailable","refused":"model_not_supported","api":"/responses","session":true},{"model":"gpt-4o","via":"fallback"}]}`)
	var tr Try
	if err := json.Unmarshal(input, &tr); err != nil {
		t.Fatal(err)
	}
	if len(tr.Auto) != 2 {
		t.Fatalf("loaded %d picks, want 2", len(tr.Auto))
	}
	out, err := json.Marshal(tr)
	if err != nil {
		t.Fatal(err)
	}
	readPicks := func(raw []byte) []map[string]any {
		t.Helper()
		var row struct {
			Auto []map[string]any `json:"auto"`
		}
		if err := json.Unmarshal(raw, &row); err != nil {
			t.Fatal(err)
		}
		return row.Auto
	}
	if got, want := readPicks(out), readPicks(input); !reflect.DeepEqual(got, want) {
		t.Fatalf("saved picks = %v, want %v", got, want)
	}
}
