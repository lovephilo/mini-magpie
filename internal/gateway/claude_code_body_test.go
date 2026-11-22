package gateway

import (
	"testing"
)

func TestRewriteModel(t *testing.T) {
	for _, c := range []struct{ in, model, want string }{
		{`{"model":"a/b","x":"<&>"}`, "b", `{"model":"b","x":"<&>"}`},
		{`{ "stream" : true , "model" : "a/b" }`, `q"x`, `{ "stream" : true , "model" : "q\"x" }`},
		{`{"messages":[{"model":"inner"}],"model":"a"}`, "b", `{"messages":[{"model":"inner"}],"model":"b"}`},
		{`{"model":"same"}`, "same", `{"model":"same"}`},
		{`{"x":1}`, "b", `{"model":"b","x":1}`},
	} {
		if got := string(rewriteModel([]byte(c.in), c.model)); got != c.want {
			t.Errorf("%s → %s, want %s", c.in, got, c.want)
		}
	}
}
