package backup

// What a backup carries by default: never a subscription's sign-in. #880
// asked for one and was closed as intentional — a subscription is the
// sign-in of an agent on one machine, so each machine signs in on its own.
// Carrying them is now a choice the user makes (WithSignIns, Parts.SignIns;
// qianxunji and curtinp118 on Discord), tested in signins_carry_test.go;
// nothing here asks for it, so these pin the default.
//
// A plugin subscription's settings row in providers.json travels with the
// setup. Its credentials stay in the sign-in stores unless explicitly included.
//
// Both sides are pinned here, on the built-in store (logins.json) and the
// plugin store (plugin-auth.json), under both credential policies of
// Collect, with a typed key as the control: a user-typed key syncs, so the
// policy is not "nothing credential-shaped syncs".

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/appdir"
	"github.com/lovephilo/mini-magpie/internal/plugin"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// The credentials in the fixtures below. Each appears only in a sign-in
// store, never in providers.json, so finding one in a bundle can only mean
// the sign-in store was read. The names are deliberately greppable: a
// reviewer can confirm at a glance that they are fixtures and not values
// copied out of a real machine.
const (
	// built-in ChatGPT sign-ins and a retired local account, logins.json
	fixtureCodexRefresh       = "fixture-codex-refresh-token"
	fixtureCodexAccess        = "fixture-codex-access-token"
	fixtureCodexSecondRefresh = "fixture-codex-second-refresh-token"
	fixtureCodexSecondAccess  = "fixture-codex-second-access-token"
	fixtureClaudeRefresh      = "fixture-claude-refresh-token"
	// plugin sign-ins, plugin-auth.json
	fixturePluginRefresh = "fixture-plugin-refresh-token"
	fixturePluginAccess  = "fixture-plugin-access-token"
	fixturePluginSlot    = "fixture-plugin-work-refresh-token"
	fixturePluginKey     = "fixture-plugin-api-key"
	apiPluginID          = "acme-api"
	// a user-typed key: this one is meant to sync
	fixtureTypedKey  = "fixture-typed-key"
	fixtureSecondKey = "fixture-typed-second-key"
	fixtureBalance   = "fixture-balance-token"
	typedProviderID  = "acme-typed"
	// The stored model selection and the plugin's sign-ins use the same provider ID.
	movedProviderID    = "acme-subscription"
	movedProviderModel = "acme-chat"
)

// signIns writes two ChatGPT accounts, a retired account kept on disk,
// and the plugin subscription in both stores. The plugin has one account
// under its provider's id and a second under id#slot. More than one active
// account in each store catches collection that stops at its first entry.
func signIns(t *testing.T) {
	t.Helper()
	if err := os.MkdirAll(settings.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	seen := time.Date(2026, time.September, 1, 12, 0, 0, 0, time.UTC)
	writeJSON(t, filepath.Join(settings.Dir(), "logins.json"), []map[string]any{
		{"agent": "codex", "user": "me@example.com", "plan": "plus", "seen": seen, "on": true,
			"auth": map[string]any{"tokens": map[string]any{
				"refresh_token": fixtureCodexRefresh, "access_token": fixtureCodexAccess}}},
		{"agent": "codex", "user": "work@example.com", "plan": "plus", "seen": seen, "on": true,
			"auth": map[string]any{"tokens": map[string]any{
				"refresh_token": fixtureCodexSecondRefresh, "access_token": fixtureCodexSecondAccess}}},
		// A retired account may remain in an existing file, but is not carried.
		{"agent": "claude", "user": "me@example.com", "plan": "max", "seen": seen, "on": true,
			"auth": map[string]any{"refreshToken": fixtureClaudeRefresh}},
		// a moved subscription is listed here too, under the plugin's id,
		// with no auth of its own: the plugin's auth is the truth and
		// logins.json follows it.
		{"agent": "plugin:" + movedProviderID, "user": "me@example.com", "plan": "pro",
			"seen": seen, "on": true, "home": movedProviderID},
	})
	writeJSON(t, plugin.AuthPath(), map[string]map[string]any{
		movedProviderID:           {"type": "oauth", "refresh": fixturePluginRefresh, "access": fixturePluginAccess},
		movedProviderID + "#work": {"type": "oauth", "refresh": fixturePluginSlot},
		apiPluginID:               {"type": "api", "key": fixturePluginKey},
	})
}

func writeJSON(t *testing.T, path string, v any) {
	t.Helper()
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(b, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}

// subscriptionMachine has a plugin subscription's stored model selection,
// accounts in both sign-in stores and a custom endpoint with typed credentials.
func subscriptionMachine(t *testing.T) {
	t.Helper()
	picks := provider.Provider{ID: movedProviderID, Models: []string{movedProviderModel}}
	if _, _, err := provider.Restore([]provider.Provider{picks}); err != nil {
		t.Fatal(err)
	}
	if err := provider.Save(provider.Provider{
		ID: typedProviderID, Name: "Acme Typed", Chat: "https://acme.example.com/v1",
		Key: fixtureTypedKey, BalanceToken: fixtureBalance,
		Keys: []provider.KeyAccount{{Name: "second", Key: fixtureSecondKey}},
	}); err != nil {
		t.Fatal(err)
	}
	signIns(t)
}

// carried is the bundle as the bytes of a sealed backup would hold them:
// Seal marshals the whole Bundle in one json.Marshal, so these are the
// bytes that get sealed. A credential absent from them in plain text does
// not reach a sealed backup in plain text, and reading the bundle's own
// bytes says that without guessing which of its fields a sign-in might
// hide in.
//
// Plain text is not all of it — a []byte field is base64 here, which is why
// the sign-in search also reads Bundle.Icons; see whereSignInIs.
//
// Two limits are written down rather than fixed. strings.Contains looks for
// a literal, and JSON escapes what a credential may legitimately hold (<
// and & become \u003c and \u0026, non-ASCII becomes \uXXXX), so an
// escaped credential would pass it; every fixture here is ASCII
// alphanumerics and hyphens, so none is. And if Seal ever stops being
// json.Marshal of the Bundle and marshals a wire type of its own, carried()
// stops describing the sealed bytes and has to move with it — though such a
// type is marshalled by carried() and by Seal alike, so the two do not
// drift apart today.
func carried(t *testing.T, b Bundle) string {
	t.Helper()
	raw, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// whereSignInIs reports where credential turned up in b — in the sealed
// bytes in plain text, or base64-encoded inside a []byte field — or "" if
// it is in neither.
//
// Bundle.Icons is map[string][]byte and Go marshals []byte as base64, so a
// plugin auth store copied in there rides in a sealed backup while every
// plain-text search stays green: measured, not argued, with a Collect that
// copies plugin-auth.json into b.Icons["auth-state.bin"] and leaves the
// plain-text checks in this file all passing.
//
// Reading the field is the same bytes base64-decoding the sealed form would
// yield, and a value that is not valid base64 is searched in full, so
// nothing is masked by a decode that did not happen. A value that *is*
// valid base64 arrives doubly encoded and hides the credential one layer
// deeper, so that layer is decoded and searched too. A decode that fails
// costs only that extra look; the value was already searched as it stands.
func whereSignInIs(t *testing.T, b Bundle, credential string) string {
	t.Helper()
	if strings.Contains(carried(t, b), credential) {
		return "the sealed bytes, in plain text"
	}
	want := []byte(credential)
	for _, name := range slices.Sorted(maps.Keys(b.Icons)) {
		v := b.Icons[name]
		if bytes.Contains(v, want) {
			return fmt.Sprintf("Bundle.Icons[%q], which Seal base64-encodes", name)
		}
		if dec, err := base64.StdEncoding.DecodeString(string(v)); err == nil && bytes.Contains(dec, want) {
			return fmt.Sprintf("Bundle.Icons[%q], twice base64-encoded", name)
		}
	}
	return ""
}

// signInSecrets is every active credential signIns wrote. None of them is in
// providers.json, so finding one in a bundle means a sign-in store was read.
func signInSecrets() []string {
	return []string{
		fixtureCodexRefresh, fixtureCodexAccess, fixtureCodexSecondRefresh, fixtureCodexSecondAccess,
		fixturePluginRefresh, fixturePluginAccess, fixturePluginSlot, fixturePluginKey,
	}
}

// TestCollectLeavesSubscriptionSignInsOut is the policy itself: under both
// credential policies, no built-in and no plugin sign-in reaches a bundle.
// A guard on the keys=false path alone leaks a keyed backup, and one over
// the built-in store alone leaks every moved subscription, which is the
// case #880 was filed about.
func TestCollectLeavesSubscriptionSignInsOut(t *testing.T) {
	for _, keys := range []bool{false, true} {
		name := "keyless"
		if keys {
			name = "keyed"
		}
		t.Run(name, func(t *testing.T) {
			home(t)
			appdir.UseExecutable("")
			subscriptionMachine(t)

			b, err := Collect(keys, "test")
			if err != nil {
				t.Fatal(err)
			}
			for _, secret := range append(signInSecrets(), fixtureClaudeRefresh) {
				if where := whereSignInIs(t, b, secret); where != "" {
					t.Errorf("a subscription sign-in reached a %s bundle: %q is in it, in %s", name, secret, where)
				}
			}
			// The credential stayed behind, not on this machine's store: the
			// bundle leaves the sign-ins where they were, in place.
			for _, path := range []string{filepath.Join(settings.Dir(), "logins.json"), plugin.AuthPath()} {
				if _, err := os.Stat(path); err != nil {
					t.Errorf("collecting a %s bundle disturbed this machine's sign-ins: %v", name, err)
				}
			}
		})
	}
}

// The subscription's saved model selection travels under both key policies.
// Each computer gets the selection when the plugin is available there.
func TestCollectCarriesTheRowOfAMovedSubscription(t *testing.T) {
	for _, keys := range []bool{false, true} {
		name := "keyless"
		if keys {
			name = "keyed"
		}
		t.Run(name, func(t *testing.T) {
			home(t)
			appdir.UseExecutable("")
			subscriptionMachine(t)

			b, err := Collect(keys, "test")
			if err != nil {
				t.Fatal(err)
			}
			row := providerRow(t, b, movedProviderID)
			if !slices.Equal(row.Models, []string{movedProviderModel}) {
				t.Errorf("the plugin subscription lost its model selection: %v", row.Models)
			}
			if row.Key != "" || len(row.Keys) != 0 || row.BalanceToken != "" {
				t.Errorf("the plugin subscription's row gained a credential: %+v", row)
			}
		})
	}
}

// TestCollectCarriesTypedKeysOnlyWhenAsked is the control that keeps the
// policy above from being read as "nothing credential-shaped syncs": a key
// the user typed is not an agent's sign-in on this machine, it is the one
// credential magpie's backups have always carried. It goes in when keys are
// asked for and stays out when they are not, on all three of the places a
// provider holds one.
func TestCollectCarriesTypedKeysOnlyWhenAsked(t *testing.T) {
	for _, keys := range []bool{false, true} {
		name := "keyless"
		if keys {
			name = "keyed"
		}
		t.Run(name, func(t *testing.T) {
			home(t)
			appdir.UseExecutable("")
			subscriptionMachine(t)

			b, err := Collect(keys, "test")
			if err != nil {
				t.Fatal(err)
			}
			row := providerRow(t, b, typedProviderID)
			if keys {
				if row.Key != fixtureTypedKey || row.BalanceToken != fixtureBalance {
					t.Errorf("a keyed bundle left a typed key or balance token out: %+v", row)
				}
				if len(row.Keys) != 1 || row.Keys[0].Key != fixtureSecondKey {
					t.Errorf("a keyed bundle left a typed second key out: %+v", row.Keys)
				}
				return
			}
			if row.Key != "" || row.BalanceToken != "" || len(row.Keys) != 0 {
				t.Errorf("a keyless bundle carried a typed credential: %+v", row)
			}
			// The key is out of the bundle, not merely blanked in it.
			if where := whereSignInIs(t, b, fixtureTypedKey); where != "" {
				t.Errorf("a keyless bundle still holds the typed key, in %s", where)
			}
		})
	}
}

// TestRestoreLeavesLocalSignInsAlone is the other end of the policy: a
// bundle that cannot carry a sign-in also cannot take one away, so
// restoring one onto a machine that is already signed in leaves the machine
// signed in on what it signed in with.
//
// What is compared is the sign-ins — the accounts, and the credential
// behind each — and not the bytes they happen to be written in, because a
// reformat of logins.json between the read and the restore is not a change
// of policy, and that is not hypothetical: re-indenting the file, same
// accounts and same credentials, turned a byte comparison here red.
//
// The honest limit of that choice: nothing in this package names either
// file outside this test, so Restore never opens them, and the direction
// of the policy is all this can characterise. It is deliberately not
// written as a claim that those files are untouchable — a future restore
// that did own them would need a real assertion of its own, not this one.
func TestRestoreLeavesLocalSignInsAlone(t *testing.T) {
	home(t)
	appdir.UseExecutable("")
	subscriptionMachine(t)
	beforeBuiltIn := builtInSignIns(t)
	beforePlugin := pluginSignIns(t)

	if _, err := Restore(Bundle{Version: BundleVersion, Keys: true}, All); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(Bundle{Version: BundleVersion}, All); err != nil {
		t.Fatal(err)
	}

	if after := builtInSignIns(t); !sameSignIns(beforeBuiltIn, after) {
		t.Errorf("restoring a backup changed this machine's built-in sign-ins: %s is now %s",
			signInsString(beforeBuiltIn), signInsString(after))
	}
	if after := pluginSignIns(t); after != beforePlugin {
		t.Errorf("restoring a backup changed this machine's plugin sign-ins: %s is now %s", beforePlugin, after)
	}
	// And the sign-ins are there to be read, not merely equal to whatever
	// was read before. Without this the two comparisons above would also
	// pass on a pair of empty reads.
	have := signInsString(builtInSignIns(t)) + pluginSignIns(t)
	for _, secret := range append(signInSecrets(), fixtureClaudeRefresh) {
		if !strings.Contains(have, secret) {
			t.Errorf("the local sign-in %q is gone after a restore", secret)
		}
	}
}

// localSignIn is one row of logins.json as far as this policy is concerned:
// who is signed in, and the credential that signs them in. The rest of a
// row — the plan, when it was last seen, where it sits in the list — is not
// part of "this machine signs in on its own", so it is not read here.
type localSignIn struct {
	Agent string
	User  string
	Home  string
	Auth  string
}

// builtInSignIns reads logins.json as the sign-ins it holds, with each
// row's credential canonicalised and the rows put in a fixed order, so that
// how the file was written is not part of what is compared.
func builtInSignIns(t *testing.T) []localSignIn {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(settings.Dir(), "logins.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		Agent string          `json:"agent"`
		User  string          `json:"user"`
		Home  string          `json:"home"`
		Auth  json.RawMessage `json:"auth"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatalf("this machine's logins.json does not read: %v", err)
	}
	out := make([]localSignIn, 0, len(rows))
	for _, r := range rows {
		out = append(out, localSignIn{r.Agent, r.User, r.Home, canonical(t, r.Auth)})
	}
	slices.SortFunc(out, func(a, b localSignIn) int {
		return cmp.Or(cmp.Compare(a.Agent, b.Agent), cmp.Compare(a.User, b.User), cmp.Compare(a.Home, b.Home))
	})
	return out
}

// pluginSignIns reads plugin-auth.json the same way: the accounts it holds
// and what each of them keeps, canonicalised.
func pluginSignIns(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(plugin.AuthPath())
	if err != nil {
		t.Fatal(err)
	}
	return canonical(t, raw)
}

// canonical re-marshals JSON so two documents compare by what they say.
// Go writes a map's keys in order, so the result follows the content alone
// and not the indentation, the key order on the page, or the trailing
// newline. A field that is not there at all reads as the null it means, so
// an absent credential and an explicit null compare equal.
func canonical(t *testing.T, raw []byte) string {
	t.Helper()
	if len(bytes.TrimSpace(raw)) == 0 {
		return "null"
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("%s does not read as JSON: %v", raw, err)
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// sameSignIns reports whether the two reads name the same accounts with the
// same credentials, each read already in a fixed order.
func sameSignIns(a, b []localSignIn) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// signInsString is a machine's sign-ins as one line a failure can print.
func signInsString(ls []localSignIn) string {
	parts := make([]string, 0, len(ls))
	for _, l := range ls {
		parts = append(parts, fmt.Sprintf("%s %s home=%s auth=%s", l.Agent, l.User, l.Home, l.Auth))
	}
	return strings.Join(parts, "; ")
}

func providerRow(t *testing.T, b Bundle, id string) provider.Provider {
	t.Helper()
	for _, p := range b.Providers {
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("the bundle has no row for %q; it has %v", id, providerIDs(b.Providers))
	return provider.Provider{}
}

func providerIDs(rows []provider.Provider) []string {
	var ids []string
	for _, p := range rows {
		ids = append(ids, p.ID)
	}
	return ids
}
