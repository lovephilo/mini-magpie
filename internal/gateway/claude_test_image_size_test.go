package gateway

import (
	"encoding/base64"
	"image"
	"strings"
	"testing"
)

func imageSize(t *testing.T, b64 string) (image.Config, string) {
	t.Helper()
	cfg, format, err := image.DecodeConfig(base64.NewDecoder(base64.StdEncoding, strings.NewReader(b64)))
	if err != nil {
		t.Fatalf("the image sent can't be read: %v", err)
	}
	return cfg, format
}
