package icon

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setTestEnv(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
}

func makePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 0x33, G: 0x66, B: 0x99, A: 0xff})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestValidateURLAndLocalHost(t *testing.T) {
	if _, err := ValidateURL("https://example.com/logo.png"); err != nil {
		t.Fatalf("valid public https URL rejected: %v", err)
	}
	for _, bad := range []string{
		"http://example.com/logo.png",
		"https://localhost/logo.png",
		"https://127.0.0.1/logo.png",
		"https://192.168.1.10/logo.png",
		"https://user:pass@example.com/logo.png",
	} {
		if _, err := ValidateURL(bad); err == nil {
			t.Errorf("expected ValidateURL(%q) error", bad)
		}
	}
	if !LocalHost("localhost") || !LocalHost("box.local") || !LocalHost("10.0.0.1") || LocalHost("example.com") {
		t.Fatal("unexpected LocalHost result")
	}
}

func TestStoreScaleAndPruneIcons(t *testing.T) {
	setTestEnv(t)

	big := makePNG(t, 512, 512)
	ref, err := StoreIcon(big)
	if err != nil || !strings.HasPrefix(ref, Prefix) {
		t.Fatalf("StoreIcon = %q, %v", ref, err)
	}
	name := strings.TrimPrefix(ref, Prefix)
	served, ctype := IconServed(name)
	if ctype != "image/png" || served == IconFile(name) {
		t.Fatalf("expected scaled copy, got path=%q ctype=%q", served, ctype)
	}
	if err := os.Remove(IconFile(name)); err != nil {
		t.Fatal(err)
	}
	PruneSmallIcons()
	if _, err := os.Stat(served); !os.IsNotExist(err) {
		t.Fatalf("expected scaled thumbnail pruned, stat err=%v", err)
	}
}

func TestFetchIconViaProxyHook(t *testing.T) {
	setTestEnv(t)

	data := makePNG(t, 32, 32)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("MAGPIE_ICON_PROXY", srv.URL+"/api/icon")
	t.Cleanup(SetClient(srv.Client))

	ref, err := FetchIcon(context.Background(), "https://author.invalid/logo.png")
	if err != nil || !strings.HasSuffix(ref, ".png") {
		t.Fatalf("FetchIcon = %q, %v", ref, err)
	}
}
