package backup

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/appdir"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// Restoring supported accounts must not discard the fields of retired
// accounts already present in the destination's logins.json.
func TestRestoreSignInsKeepsRetiredLoginFields(t *testing.T) {
	home(t)
	appdir.UseExecutable("")
	signIns(t)
	b, err := Collect(true, "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := WithSignIns(&b); err != nil {
		t.Fatal(err)
	}
	// A backup from before retirement may still contain a native account.
	// It must not be restored, even beside supported accounts in that file.
	rawSignIns, err := json.Marshal(b.SignIns)
	if err != nil {
		t.Fatal(err)
	}
	var oldSignIns map[string]json.RawMessage
	if err := json.Unmarshal(rawSignIns, &oldSignIns); err != nil {
		t.Fatal(err)
	}
	var logins []json.RawMessage
	if err := json.Unmarshal(oldSignIns["logins"], &logins); err != nil {
		t.Fatal(err)
	}
	logins = append(logins, json.RawMessage(`{"agent":"claude","user":"incoming@example.com","auth":{"claudeAiOauth":{"refreshToken":"incoming-refresh"}},"profile":{"emailAddress":"incoming@example.com","organizationUuid":"incoming-org"}}`))
	oldSignIns["logins"], err = json.Marshal(logins)
	if err != nil {
		t.Fatal(err)
	}
	rawSignIns, err = json.Marshal(oldSignIns)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(rawSignIns, &b.SignIns); err != nil {
		t.Fatal(err)
	}
	sealed, err := Seal(b, "pass phrase")
	if err != nil {
		t.Fatal(err)
	}
	b, err = Open(sealed, "pass phrase")
	if err != nil {
		t.Fatal(err)
	}

	home(t)
	appdir.UseExecutable("")
	path := filepath.Join(settings.Dir(), "logins.json")
	if err := os.MkdirAll(settings.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	const old = `[{"agent":"claude","user":"old@example.com","plan":"max","accessSku":"old-sku","seen":"2026-09-01T12:00:00Z","auth":{"claudeAiOauth":{"refreshToken":"old-refresh-a"}},"profile":{"emailAddress":"old@example.com","organizationUuid":"old-org-a"},"held":true,"heldAs":"old-owner-a"},{"agent":"claude","user":"old@example.com","plan":"max","seen":"2026-09-01T12:00:00Z","auth":{"claudeAiOauth":{"refreshToken":"old-refresh-b"}},"profile":{"emailAddress":"old@example.com","organizationUuid":"old-org-b"},"held":true,"heldAs":"old-owner-b"},{"agent":"gemini","user":"google@example.com","seen":"2026-09-01T12:00:00Z","auth":{"refresh_token":"old-google-refresh"},"project":"old-cloud-project"}]`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	var before []map[string]any
	if err := json.Unmarshal([]byte(old), &before); err != nil {
		t.Fatal(err)
	}

	result, err := Restore(b, All)
	if err != nil {
		t.Fatal(err)
	}
	if result.SignIns == nil || result.SignIns.Added != 5 {
		t.Fatalf("supported sign-ins not restored: %+v", result.SignIns)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var after []map[string]any
	if err := json.Unmarshal(raw, &after); err != nil {
		t.Fatal(err)
	}
	for _, row := range after {
		if row["agent"] == "claude" && row["user"] == "incoming@example.com" {
			t.Error("the old backup's retired account was restored")
		}
	}
	for _, original := range before {
		var retired map[string]any
		for _, row := range after {
			if row["agent"] == original["agent"] && row["user"] == original["user"] && reflect.DeepEqual(row["auth"], original["auth"]) {
				retired = row
				break
			}
		}
		if retired == nil {
			t.Errorf("an existing retired account was removed: %#v", original)
			continue
		}
		for field, want := range original {
			if got := retired[field]; !reflect.DeepEqual(got, want) {
				t.Errorf("the existing retired account's %s changed: got %#v, want %#v", field, got, want)
			}
		}
	}
}
