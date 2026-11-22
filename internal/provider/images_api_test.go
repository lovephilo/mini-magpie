package provider

import (
	"encoding/json"
	"testing"
)

func TestCustomImageModelProbeUsesImagesAPI(t *testing.T) {
	p := Provider{Chat: "https://relay.example/v1"}
	if !p.drawsOnImages("openai/gpt-image-2") {
		t.Fatal("an image API model should use the images API")
	}
	if p.drawsOnImages("openai/gpt-5-image") {
		t.Fatal("a chat image model should use chat completions")
	}
	url, body := tinyDrawing(p, "openai/gpt-image-2")
	if url != "https://relay.example/v1/images/generations" {
		t.Fatalf("image probe URL %q", url)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	if got["model"] != "openai/gpt-image-2" || got["prompt"] != "a dot" || got["n"] != float64(1) || got["quality"] != "low" {
		t.Fatalf("image probe body %s", body)
	}
}
