// Package settingsapi is what the Settings page's save writes: the fields
// POST /api/settings takes from the page, how a value is checked, and the
// save itself. The window's handler and `magpie settings` both save through
// Apply, so a value the CLI sets is checked and kept exactly as one the
// page sets (#4745).
package settingsapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/gateway"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// Keys are the settings POST /api/settings saves from what it is sent, by
// their JSON names, in the order `magpie settings list` shows them. Keys is
// the single source of truth for Merge: any field not listed here, and any
// listed field omitted from the request body, is preserved from cur.
// TestKeysAreWhatTheSaveWrites guards that Keys matches Settings and what
// Merge accepts.
var Keys = []string{
	// Appearance
	"theme", "accent", "colorblind", "reduceMotion", "noBird", "lang", "uiFont", "codeFont",
	// the tray, the Dock and this computer
	"tray", "dock", "dockWindow", "dockNever", "lightweight", "keepAwake", "keepAwakeDisplay",
	"sessionTerminal", "signInLinkOnly", "quitNoAsk", "restoreOnQuit", "name",
	// the menu bar's allowance cards
	"trayUsages", "trayUsage", "trayUsageEvery", "trayNoLogos", "trayNoBird", "trayNoNumber", "trayPace", "trayNoCost", "trayWindows",
	// usage and alerts
	"currency", "trayCurrency", "chineseUnits", "dayStart", "usageAlert", "balanceAlert", "resetReminder", "turnDoneAlert", "maskAlert",
	// network
	"proxy", "pluginProxy", "updateProxy", "updateSource",
	// privacy
	"redact", "redactPersonal", "redactKinds", "redactWords", "redactWordsAnyCase", "redactWordsWhole", "redactShape",
	"otel",
	// warm-ups and check-ins
	"codexWarmup", "codexWarmAt", "codexWarmAts",
	"checkinAt",
	// models: replies, vision, images, search
	"replyModel", "noLoopGuard", "refusalRetries", "retryAfterCap",
	"vision", "visionEffort", "imageGen", "videoGen", "imageTimeout", "imageResolution", "classifyTimeout",
	// what every routing group does that says nothing of its own
	"groupSink", "groupFirstToken", "groupPatience",
	"searcher", "searcherThen", "searcherEffort", "searchFirst",
	// updates
	"noUpdatePill", "noAutoUpdate", "updateEvery", "noAutoDownload", "autoRestart", "updateChannel",
}

// Choices are the values a setting with a closed set takes, for
// `magpie settings list` to name: settings' own lists, which settings.Save
// checks a saved value against (a value outside them is refused there,
// from the window as from the CLI). A setting's "" is its default.
var Choices = map[string][]string{
	"theme":           settings.Themes,
	"lang":            settings.Langs,
	"tray":            settings.Trays,
	"currency":        settings.Currencies,
	"trayCurrency":    settings.Currencies,
	"codexWarmup":     {"off", "week", "all"},
	"trayUsageEvery":  ints(settings.TrayEvery),
	"dayStart":        {"0", "1", "2", "3", "4", "5", "6"},
	"updateChannel":   {settings.UpdateStable, settings.UpdateDaily},
	"updateSource":    {settings.UpdateSourceSite, settings.UpdateSourceGitHub},
	"updateEvery":     ints(settings.UpdateEveries),
	"searchFirst":     {settings.SearchFirstModel, settings.SearchFirstAPI},
	"replyModel":      settings.ReplyModels,
	"imageResolution": {"1K", "2K", "4K"},
}

var (
	allFields   map[string]reflect.StructField
	allowedKeys map[string]reflect.StructField
)

func init() {
	t := reflect.TypeFor[settings.Settings]()
	allFields = make(map[string]reflect.StructField, t.NumField())
	for i := range t.NumField() {
		f := t.Field(i)
		if name, _, _ := strings.Cut(f.Tag.Get("json"), ","); name != "" && name != "-" {
			allFields[name] = f
		}
	}
	allowedKeys = make(map[string]reflect.StructField, len(Keys))
	for _, k := range Keys {
		if f, ok := allFields[k]; ok {
			allowedKeys[k] = f
		}
	}
}

func ints(v []int) []string {
	out := make([]string, len(v))
	for i, n := range v {
		out[i] = strconv.Itoa(n)
	}
	return out
}

// Field is the struct field of settings.Settings saved under the JSON name
// key, and whether there is one.
func Field(key string) (reflect.StructField, bool) {
	f, ok := allFields[key]
	return f, ok
}

// Value is key's value in s, as it is saved.
func Value(s settings.Settings, key string) (any, bool) {
	f, ok := Field(key)
	if !ok {
		return nil, false
	}
	return reflect.ValueOf(s).FieldByIndex(f.Index).Interface(), true
}

// Known says whether key is one Apply saves.
func Known(key string) bool {
	_, ok := allowedKeys[key]
	return ok
}

// Body is what the Settings page sends to set key to value (its JSON) and
// leave everything else as cur has it: cur whole, with key sent even when
// it is a zero value, which a field omitted would not be (an omitted
// noBird is "keep", false is "show the bird").
func Body(cur settings.Settings, key string, value json.RawMessage) ([]byte, error) {
	if !Known(key) {
		return nil, fmt.Errorf("unknown setting %q", key)
	}
	b, err := json.Marshal(cur)
	if err != nil {
		return nil, err
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	m[key] = value
	return json.Marshal(m)
}

// Apply is POST /api/settings: body read over the settings saved now
// (Merge), checked and saved. It returns what was saved and what was there
// before, for the caller's reactions to a change (the window's Dock, fonts,
// tray menu and alerts). web is a page served to a browser, whose fonts are
// another computer's and never saved.
func Apply(body []byte, web bool) (in, cur settings.Settings, err error) {
	// Unreadable settings are never carried as the defaults (an empty
	// allow list, every address let in): Save would refuse them too.
	cur, err = settings.LoadChecked()
	if err != nil {
		return in, cur, err
	}
	in, err = Merge(body, cur, web)
	if err != nil {
		return in, cur, err
	}
	if err := settings.Save(in); err != nil {
		return in, cur, err
	}
	// whether agents are told every model takes images follows Vision
	// (provider.Described)
	if strings.TrimSpace(in.Vision) != strings.TrimSpace(cur.Vision) {
		catalog.Touched()
	}
	return in, cur, nil
}

// Merge applies the allowlisted Keys present in body as a patch over a deep
// clone of cur. Every field outside Keys, and every key omitted from body,
// is preserved from cur; each present allowlisted key replaces its field
// cleanly (including nested structs and maps). It writes nothing.
func Merge(body []byte, cur settings.Settings, web bool) (settings.Settings, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	var raw json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		return settings.Settings{}, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return settings.Settings{}, err
	}

	in := cur.Clone()
	in.TotalCurrency = "" // only used when reading legacy settings and backups
	dst := reflect.ValueOf(&in).Elem()
	for k, rawVal := range fields {
		f, ok := allowedKeys[k]
		if !ok {
			continue
		}
		// Browser tabs use their own fonts and never overwrite the desktop's.
		if web && (k == "uiFont" || k == "codeFont") {
			continue
		}
		v := reflect.New(f.Type)
		if err := json.Unmarshal(rawVal, v.Interface()); err != nil {
			return settings.Settings{}, err
		}
		dst.FieldByIndex(f.Index).Set(v.Elem())
	}

	// Older pages sent memberModel instead of replyModel: apply a toggle
	// relative to cur.ReplyModel == ReplyMember so an older page never
	// overwrites a vendor choice it cannot display. memberModel itself is
	// only written beside replyModel by settings.Save.
	if _, sent := fields["replyModel"]; !sent {
		if rawMember, sent := fields["memberModel"]; sent {
			var member bool
			if err := json.Unmarshal(rawMember, &member); err != nil {
				return settings.Settings{}, err
			}
			if member != (cur.ReplyModel == settings.ReplyMember) {
				in.ReplyModel = settings.ReplyAsked
				if member {
					in.ReplyModel = settings.ReplyMember
				}
			}
		}
	}
	in.MemberModel = false

	// Legacy singular fields: when an older caller sends only the singular
	// key without its list successor, clear the list so settings.Save's
	// normalization migrates the singular value.
	if _, sent := fields["codexWarmAt"]; sent {
		if _, listSent := fields["codexWarmAts"]; !listSent {
			in.CodexWarmAts = nil
		}
	}
	if _, sent := fields["trayUsage"]; sent {
		if _, listSent := fields["trayUsages"]; !listSent {
			in.TrayUsages = nil
		}
	}

	if in.Currency != "" && !slices.Contains(settings.Currencies, in.Currency) {
		return in, fmt.Errorf("currency must be one of %v, not %q", settings.Currencies, in.Currency)
	}
	if v := strings.TrimSpace(in.Vision); v != "" && v != "off" && v != cur.Vision {
		if _, _, ok := provider.Resolve(v); !ok {
			return in, fmt.Errorf("no model %s to describe images", v)
		}
	}
	if v := strings.TrimSpace(in.ImageGen); v != "" && v != "off" && v != cur.ImageGen {
		if gateway.DrawerMissingOf(v) != "" {
			return in, fmt.Errorf("no model %s to generate images", v)
		}
	}
	if v := strings.TrimSpace(in.VideoGen); v != "" && v != cur.VideoGen && gateway.VideomakerMissingOf(v) != "" {
		return in, fmt.Errorf("no model %s to make videos", v)
	}
	for _, v := range append([]string{in.Searcher}, in.SearcherThen...) {
		if v = strings.TrimSpace(v); v != "" && v != "off" && v != cur.Searcher && !slices.Contains(cur.SearcherThen, v) {
			id, _, _ := strings.Cut(v, "/")
			if !slices.ContainsFunc(gateway.Searchers(), func(c gateway.SearcherChoice) bool { return c.Provider.ID == id }) {
				return in, fmt.Errorf("%s can't search the web for other models", id)
			}
		}
	}
	return in, nil
}
