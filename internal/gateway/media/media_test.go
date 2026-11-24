package media

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

func TestStdBase64AndBody(t *testing.T) {
	raw := bytes.Repeat([]byte{0xfb, 0xff, 0xfe, 0x3f}, 30)
	urlSafe := base64.RawURLEncoding.EncodeToString(raw)
	std, ok := StdBase64(urlSafe)
	if !ok || std != base64.StdEncoding.EncodeToString(raw) {
		t.Fatalf("StdBase64 failed: ok=%v", ok)
	}
	if _, ok := StdBase64(std); ok {
		t.Fatal("already standard padded base64 should not be rewritten")
	}
	body := []byte(`{"messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"data:image/png;base64,` + urlSafe + `"}}]}]}`)
	out := StdBase64Body(provider.Chat, body)
	if !bytes.Contains(out, []byte(std)) {
		t.Fatalf("expected standardized base64 in Chat body: %s", out)
	}
}

func TestTextOnlyBodyAndOriginalAsHigh(t *testing.T) {
	pastAndNow := []byte(`{"input":[{"role":"user","content":[{"type":"input_image","image_url":"https://example.com/a.png","detail":"original"}]},{"role":"user","content":[{"type":"input_text","text":"follow up"}]}]}`)
	if !HasImage(provider.Responses, pastAndNow) {
		t.Fatal("expected HasImage true")
	}
	textOnly, blocked := TextOnlyBody(provider.Responses, pastAndNow)
	if blocked || !bytes.Contains(textOnly, []byte(ImageOmitted)) {
		t.Fatalf("unexpected TextOnlyBody: blocked=%v body=%s", blocked, textOnly)
	}
	high := OriginalAsHigh(pastAndNow)
	if !bytes.Contains(high, []byte(`"detail":"high"`)) {
		t.Fatalf("expected detail=high: %s", high)
	}
}

func TestLeanImagesAndKeptImageOf(t *testing.T) {
	raw := make([]byte, 2048)
	copy(raw, "\x89PNG\r\n\x1a\nmedia-test")
	b64 := base64.StdEncoding.EncodeToString(raw)
	in := []byte(`{"img":"data:image/png;base64,` + b64 + `"}`)
	lean := LeanImages(in, true)
	var m map[string]string
	if err := json.Unmarshal(lean, &m); err != nil {
		t.Fatalf("unmarshal lean: %v", err)
	}
	ref, ok := strings.CutPrefix(m["img"], "data:image/png;base64,"+ImageRef)
	if !ok {
		t.Fatalf("expected ImageRef prefix, got %q", m["img"])
	}
	got, ok := KeptImageOf(ref)
	if !ok || got != b64 {
		t.Fatalf("KeptImageOf mismatch: ok=%v", ok)
	}
}

func TestCodexImageSizeAndRefit(t *testing.T) {
	t.Cleanup(ResetFittedForTest(FittedBudgetDefault))
	high := ImageLimits{Side: 2048, Patches: 2500}
	if w, h := high.Size(3456, 2234); w != 1979 || h != 1280 {
		t.Fatalf("Size(3456, 2234) = %dx%d, want 1979x1280", w, h)
	}
	img := image.NewRGBA(image.Rect(0, 0, 2100, 16))
	for x := 0; x < 2100; x++ {
		img.SetRGBA(x, 0, color.RGBA{uint8(x), 128, 64, 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	entry := CodexImageRefit(base64.StdEncoding.EncodeToString(buf.Bytes()), high)
	if entry.Mime != "image/png" || len(entry.Data) == 0 {
		t.Fatalf("expected refitted png, got mime=%q len=%d", entry.Mime, len(entry.Data))
	}
	if batches := FitInHand([]int{60, 60, 40}, 100); len(batches) != 2 {
		t.Fatalf("FitInHand batches = %v", batches)
	}
}
