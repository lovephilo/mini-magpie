package gateway

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

// dsBigPNG is a picture's base64 of about n bytes, unlike any other of
// the same n by its tag.
func dsBigPNG(n int, tag string) string {
	raw := make([]byte, n/4*3)
	copy(raw, "\x89PNG\r\n\x1a\n"+tag)
	for i := 8 + len(tag); i < len(raw); i++ {
		raw[i] = byte(i * 7)
	}
	return base64.StdEncoding.EncodeToString(raw)
}

// between is what one's single turn holds after its text: the picture's
// block, put in again with im, comma first.
func between(one, im string) string {
	_, rest, _ := strings.Cut(one, `"what is it"}`)
	block, _, _ := strings.Cut(rest, `]}]`)
	return strings.Replace(block, "IMG", im, 1)
}

func picturesDrawn(t *testing.T, from string, pt PromptText, imgs []string) {
	t.Helper()
	var srcs []string
	for _, it := range pt.Items {
		for _, pc := range it.Pieces {
			if pc.Src != "" {
				srcs = append(srcs, pc.Src)
			}
		}
	}
	if len(srcs) != len(imgs) {
		t.Fatalf("%s: %d pictures drawn, want %d", from, len(srcs), len(imgs))
	}
	for _, im := range imgs {
		found := false
		for _, s := range srcs {
			found = found || s == "data:image/png;base64,"+im
		}
		if !found {
			t.Errorf("%s: picture %.20s… not drawn", from, im[8:])
		}
	}
}

// leanImages swaps only a picture's base64, and keeps a body without one
// as it is.
func TestLeanImages(t *testing.T) {
	big := dsBigPNG(4<<10, "x")
	plain := `{"messages":[{"role":"user","content":"` + strings.Repeat("hello ", 400) + `"}]}`
	if got := leanImages([]byte(plain), true); string(got) != plain {
		t.Errorf("plain changed")
	}
	sig := strings.Repeat("QUJD", 600) // base64, not a picture
	esc := `data:image/png;base64,` + big[:20] + `\/` + big[22:]
	in := `{"a":"data:image/png;base64,` + big + `","b":{"type":"base64","data":"` + big + `"},"s":"` + sig + `","e":"` + esc + `","small":"data:image/png;base64,iVBORw0KGgo="}`
	got := string(leanImages([]byte(in), true))
	var v map[string]any
	if err := json.Unmarshal([]byte(got), &v); err != nil {
		t.Fatalf("not JSON: %v", err)
	}
	a, _ := v["a"].(string)
	ref, ok := strings.CutPrefix(a, "data:image/png;base64,"+imageRef)
	if !ok {
		t.Fatalf("a: %.80s", a)
	}
	if b64, ok := keptImageOf(ref); !ok || b64 != big {
		t.Errorf("a not kept")
	}
	if d := v["b"].(map[string]any)["data"]; d != imageRef+ref {
		t.Errorf("b: %.80v, want the same ref", d)
	}
	if v["s"] != sig || v["e"] != strings.ReplaceAll(esc, `\/`, "/") || v["small"] != "data:image/png;base64,iVBORw0KGgo=" {
		t.Errorf("swapped what isn't a picture's base64: %.300s", got)
	}
	if dataImage("data:image/png;base64,"+imageRef+"999999") != "" {
		t.Error("a gone ref drawn")
	}
}
