package gateway

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lovephilo/mini-magpie/internal/access"
	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/lazyre"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/settings"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

// The gateway makes videos: POST /v1/videos, GET /v1/videos/{id} and
// GET /v1/videos/{id}/content take OpenAI's Videos API and answer in its
// shape, so its SDKs work unchanged. A video takes seconds to minutes, so a
// request starts one and answers at once with its id; the id is what asks
// for it again. It says who is making the video, video_<provider>.<the
// vendor's id>.<when it started>, so the gateway keeps nothing.
//
// Another magpie's videos (a Remote magpie's, #545) are asked of it, at its
// own videos API: its id for one goes, encoded, in the id given here, and
// what it answers comes back with this magpie's id and name for the model.
// A provider set up with a base URL whose own model list marks a model
// "kind": "video" (#1446) is asked the same way, at the OpenAI-shaped
// videos API under its base, on the key that started the video.

// maxVideoBytes is the most of a video the gateway passes on.
const maxVideoBytes = 512 << 20

// videoTimeout is how long a video's vendor is given to answer each of its
// calls: to take the video on, say how it goes, and send it. A video is
// made between them, so Settings' Image generation timeout isn't it.
const videoTimeout = 5 * time.Minute

// Videomakers lists video models from supported accounts, plans, remote
// magpies and provider catalogs.
func Videomakers(p provider.Provider) []catalog.Model { return VideomakersOf(p, p.Available) }

// VideomakersOf is Videomakers with p's model list from avail, called only
// when it is wanted, as DrawersOf is: the Providers page has each
// provider's list at hand. What avail gives is only read.
func VideomakersOf(p provider.Provider, avail func() []catalog.Model) []catalog.Model {
	if p.IsRemoteMagpie() {
		out := catalog.LiveVideomakers(p.ID)
		for i := range out {
			out[i].Provider = p.ID
		}
		return out
	}
	return customVideomakersOf(p, avail)
}

// OfferedVideomakers are Videomakers less those the user unticked in p's
// editor (provider.HiddenVideomakers, axelburks on Discord), as
// OfferedDrawers are of its image models: the video models a list offers to
// pick from and Automatic picks among. A request that names a hidden one
// still makes its video (bareVideomaker and videosCreate read Videomakers).
func OfferedVideomakers(p provider.Provider) []catalog.Model {
	ms := Videomakers(p)
	if len(p.HiddenVideomakers) == 0 {
		return ms
	}
	return slices.DeleteFunc(slices.Clone(ms), func(m catalog.Model) bool { return p.VideomakerHidden(m.ID) })
}

// customVideomakers are the video models of a provider set up with a base
// URL — not a subscription's account, not another magpie, not a preset plan
// whose own video API magpie speaks — that its fetched model list marks
// "kind": "video" (catalog.LiveVideomakers, #1446), or the user said make
// videos (provider.SetModelKind, #1399). They are asked at the
// OpenAI-shaped videos API under its base, as another magpie's are. A
// model's name alone makes none of them one: a list that doesn't say so,
// and a user who doesn't, leave the provider making no videos. A plugin's
// are the models it says give video (capabilities.output.video), asked
// through its fetch on the account (XYenon's Google AI Studio plugin, Veo).
func customVideomakers(p provider.Provider) []catalog.Model {
	return customVideomakersOf(p, p.Available)
}

func customVideomakersOf(p provider.Provider, avail func() []catalog.Model) []catalog.Model {
	if p.IsPlugin() {
		var out []catalog.Model
		for _, m := range avail() {
			if slices.Contains(m.OutputModalities, "video") {
				m.Provider = p.ID
				out = append(out, m)
			}
		}
		return out
	}
	if p.Account != nil || p.IsRemoteMagpie() || videoBase(p) == "" {
		return nil
	}
	out := catalog.LiveVideomakers(p.ID)
	for i := range out {
		out[i].Provider = p.ID
	}
	// those the user said make videos, whatever the list says, and none
	// they said draws (shen-joe, #1399: a relay whose /models marks none)
	for _, id := range p.KindModels(provider.KindVideo) {
		if !slices.ContainsFunc(out, func(m catalog.Model) bool { return m.ID == id }) {
			out = append(out, kindModel(p, id))
		}
	}
	return slices.DeleteFunc(out, func(m catalog.Model) bool { return p.ModelKind(m.ID) == provider.KindImage })
}

// videoBase is the root of the OpenAI-shaped videos API of another magpie
// or a provider set up with a base URL: its Chat base, or a Responses-only
// relay's Responses base, under which it serves the images API too; a
// plugin's fetch whatever API its chat is on (Provider.OpenAIBase).
func videoBase(p provider.Provider) string {
	return strings.TrimRight(cmp.Or(p.OpenAIBase(), p.Base(provider.Responses)), "/")
}

// filmsCustom is whether p makes model as its model list says
// (customVideomakers) at its OpenAI-shaped videos API.
func filmsCustom(p provider.Provider, model string) bool {
	return slices.ContainsFunc(customVideomakers(p), func(m catalog.Model) bool { return m.ID == model })
}

// keyMark is the mark of the key p sends with, in the id of a video it
// started at its OpenAI-shaped videos API: the vendor keeps a video for the
// key that started it, so it is asked after on that key, whichever comes
// first now. "0" for a provider with no key (a local server); a plugin's
// account's signer, the vendor keeping it for that account.
func keyMark(p provider.Provider) string {
	if p.IsPlugin() {
		return "a" + signer(p)
	}
	if p.Key == "" {
		return "0"
	}
	return "k" + provider.KeyID(p.Key)
}

// customVideoID is the id of a video p started at its OpenAI-shaped videos
// API, by the vendor's id for it, which goes in base64 (it may hold dots).
func customVideoID(p provider.Provider, theirs string, t time.Time) string {
	return "video_" + p.ID + "." + base64.RawURLEncoding.EncodeToString([]byte(theirs)) + "." + strconv.FormatInt(t.Unix(), 10) + "." + keyMark(p)
}

// markedKey is p on its key whose mark is by (keyMark), while that key is
// still on.
func markedKey(p provider.Provider, by string) (provider.Provider, bool) {
	if p.IsPlugin() {
		// the plugin's account that started it, while it is still on
		for _, q := range append([]provider.Provider{p}, p.AlsoOn()...) {
			if keyMark(q) == by {
				return q, true
			}
		}
		return p, false
	}
	if p.Key == "" {
		return p, by == "0"
	}
	for _, k := range p.KeysOn() {
		if q := p.WithKey(k); keyMark(q) == by && videoBase(q) != "" {
			return q, true
		}
	}
	return p, false
}

// videomaker is the model a request that names none makes its video with:
// the Settings' VideoGen while it resolves, else AutoVideomaker's, unless
// the Settings turned image generation off, which turns video off with
// it. None when it is off or no provider makes videos.
func videomaker() (string, bool) {
	st := settings.Load()
	if st.ImageGen == "off" {
		return "", false
	}
	if v := st.VideoGen; v != "" && VideomakerMissingOf(v) == "" {
		return v, true
	}
	m := AutoVideomaker()
	return m, m != ""
}

// Videomaker is the model a request that names none makes its video with
// (videomaker), as provider/model: "" when it is off or none can.
func Videomaker() string {
	m, _ := videomaker()
	return m
}

// VideomakerMissing is the model Settings › Models › Images › Video generation
// names when magpie can't make videos with it any more, so that
// AutoVideomaker's makes them in its place, as DrawerMissing is Image
// generation's. "" when none is named or it resolves.
func VideomakerMissing() string { return VideomakerMissingOf(settings.Shared().VideoGen) }

// VideomakerMissingOf is v, a Video generation pick, when magpie can't
// make videos with it: its provider is gone, off or decide-only, or no
// longer has it among its Videomakers (a custom provider's model the user
// no longer marks a video model, #1399). A routing group resolves while
// one of its members makes videos.
func VideomakerMissingOf(v string) string {
	if v == "" {
		return ""
	}
	if provider.IsGroupRef(v) {
		if _, _, ok := mediaGroupFirst(v, provider.KindVideo); ok {
			return ""
		}
		return v
	}
	id, model, _ := strings.Cut(v, "/")
	p, err := provider.Find(id)
	if err != nil || !p.On() || p.DecideOnly() {
		return v
	}
	if slices.ContainsFunc(Videomakers(*p), func(m catalog.Model) bool { return m.ID == model }) {
		return ""
	}
	return v
}

// AutoVideomaker is the model a request that names none makes its video
// with: the first model of the first provider that makes any.
func AutoVideomaker() string {
	// the provider the pick is held to makes them while it can (heldPick,
	// auto_picks.go): one added later doesn't take it over
	held := heldPick(slotVideo)
	m := autoVideomaker(held)
	settlePick(slotVideo, held, held != "" && providerOfRef(m) == held, providerOfRef(m))
	return m
}

func autoVideomaker(held string) string {
	if held != "" {
		if p, err := provider.Find(held); err == nil && p.On() && !p.DecideOnly() {
			if ms := OfferedVideomakers(*p); len(ms) > 0 {
				return p.ID + "/" + ms[0].ID
			}
		}
	}
	for _, p := range provider.All() {
		if !p.On() || p.DecideOnly() {
			continue
		}
		if ms := OfferedVideomakers(p); len(ms) > 0 {
			return p.ID + "/" + ms[0].ID
		}
	}
	return ""
}

// bareVideomaker is the provider that makes videos with model named without
// its provider prefix.
func bareVideomaker(name string) (provider.Provider, string, bool) {
	if strings.Contains(name, "/") {
		return provider.Provider{}, "", false
	}
	for _, p := range provider.All() {
		if !p.On() || p.DecideOnly() {
			continue
		}
		for _, m := range Videomakers(p) {
			if m.ID == name {
				return p, name, true
			}
		}
	}
	return provider.Provider{}, "", false
}

// filming is one videos request, whichever shape it came in.
type filming struct {
	Model, Prompt, Seconds, Size string
	Start                        *picture // the first frame to animate
	End                          *picture
	References                   []picture // images the video draws its subjects from
	// the request's other fields, which magpie doesn't read: a provider's
	// own videos API takes them as they came (Agnes's mode, aspect_ratio;
	// #1399, shen-joe: "mode 不能为空")
	Extra map[string]any
	// Form: the request was a multipart form, whose Extra are all text
	Form bool
}

// filmingRead are the fields of a videos request magpie reads itself.
var filmingRead = []string{"model", "prompt", "seconds", "size", "input_reference", "last_frame", "reference_images", "reference_images[]"}

// readFilming reads a videos request: JSON, or the multipart form OpenAI's
// takes, the image to start from its input_reference.
func readFilming(r *http.Request) (filming, error) {
	var f filming
	ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if ct == "multipart/form-data" {
		if err := r.ParseMultipartForm(64 << 20); err != nil {
			return f, err
		}
		m := r.MultipartForm
		get := func(k string) string {
			if v := m.Value[k]; len(v) > 0 {
				return strings.TrimSpace(v[0])
			}
			return ""
		}
		f.Model, f.Prompt, f.Seconds, f.Size, f.Form = get("model"), get("prompt"), get("seconds"), get("size"), true
		for k := range m.Value {
			if !slices.Contains(filmingRead, k) {
				if f.Extra == nil {
					f.Extra = map[string]any{}
				}
				f.Extra[k] = get(k)
			}
		}
		if fhs := m.File["input_reference"]; len(fhs) > 0 {
			pic, err := readPart(fhs[0])
			if err != nil {
				return f, err
			}
			f.Start = &pic
		}
		if fhs := m.File["last_frame"]; len(fhs) > 0 {
			pic, err := readPart(fhs[0])
			if err != nil {
				return f, err
			}
			f.End = &pic
		}
		for _, k := range []string{"reference_images", "reference_images[]"} {
			for _, fh := range m.File[k] {
				pic, err := readPart(fh)
				if err != nil {
					return f, err
				}
				f.References = append(f.References, pic)
			}
		}
	} else {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return f, err
		}
		var in struct {
			Model           string          `json:"model"`
			Prompt          string          `json:"prompt"`
			Seconds         json.RawMessage `json:"seconds"`
			Size            string          `json:"size"`
			InputReference  json.RawMessage `json:"input_reference"`
			LastFrame       json.RawMessage `json:"last_frame"`
			ReferenceImages json.RawMessage `json:"reference_images"`
		}
		if err := json.Unmarshal(body, &in); err != nil {
			return f, fmt.Errorf("the request isn't JSON: %v", err)
		}
		f = filming{Model: in.Model, Prompt: in.Prompt, Size: in.Size, Seconds: strings.Trim(strings.TrimSpace(string(in.Seconds)), `"`)}
		var all map[string]any
		json.Unmarshal(body, &all)
		for k, v := range all {
			if !slices.Contains(filmingRead, k) {
				if f.Extra == nil {
					f.Extra = map[string]any{}
				}
				f.Extra[k] = v
			}
		}
		if f.Seconds == "null" {
			f.Seconds = ""
		}
		if srcs := imageSources(in.InputReference); len(srcs) > 0 {
			pic, err := filmPictureOf(srcs[0])
			if err != nil {
				return f, err
			}
			f.Start = &pic
		}
		if srcs := imageSources(in.LastFrame); len(srcs) > 0 {
			pic, err := filmPictureOf(srcs[0])
			if err != nil {
				return f, err
			}
			f.End = &pic
		}
		for _, src := range imageSources(in.ReferenceImages) {
			pic, err := filmPictureOf(src)
			if err != nil {
				return f, err
			}
			f.References = append(f.References, pic)
		}
	}
	f.Model = strings.TrimSpace(f.Model)
	// a video made from an image, or from content of Ark's own, may be
	// asked with no prompt (Ark's image-to-video takes none): whether
	// the vendor making it may is startVideo's to say
	if strings.TrimSpace(f.Prompt) == "" && f.Start == nil && f.End == nil && len(f.References) == 0 && !f.hasContent() {
		return f, errors.New("say what to film in prompt")
	}
	// -1 is Ark's "the model picks the length" (Seedance 2.0 and 2.5);
	// startVideo turns it away for any other vendor
	if f.Seconds == "-1" {
		return f, nil
	}
	if f.Seconds != "" {
		n, err := parseSeconds(f.Seconds)
		if err != nil {
			return f, err
		}
		f.Seconds = strconv.Itoa(n)
	}
	return f, nil
}

// filmPictureOf is pictureOf, and an asset:// of Ark's asset library too
// (a video's images may be one), kept as it is.
func filmPictureOf(src string) (picture, error) {
	if src = strings.TrimSpace(src); strings.HasPrefix(src, "asset://") {
		return picture{URL: src}, nil
	}
	return pictureOf(src)
}

// hasContent says the request sent a content of Ark's own.
func (f filming) hasContent() bool {
	c, _ := f.Extra["content"].([]any)
	if f.Form {
		if str, ok := f.Extra["content"].(string); ok {
			json.Unmarshal([]byte(str), &c)
		}
	}
	return len(c) > 0
}

// remoteVideoInput names inputs delegated to a Remote magpie.
func (f filming) remoteVideoInput() string {
	switch {
	case f.Seconds == "-1":
		return "seconds -1 requires a Remote magpie"
	case strings.TrimSpace(f.Prompt) == "":
		return "say what to film in prompt"
	}
	for _, pic := range append([]*picture{f.Start, f.End}, ptrs(f.References)...) {
		if pic != nil && strings.HasPrefix(pic.URL, "asset://") {
			return "an asset:// image requires a Remote magpie"
		}
	}
	return ""
}

func ptrs(pics []picture) []*picture {
	out := make([]*picture, len(pics))
	for i := range pics {
		out[i] = &pics[i]
	}
	return out
}

// decimalNumber is a number as JSON writes it, not as Go's ParseFloat also
// takes it (hex, inf, nan, underscores).
var decimalNumber = lazyre.New(`^[0-9]+(\.[0-9]*)?([eE][+-]?[0-9]+)?$`)

// parseSeconds is a duration in whole seconds, however it was written: 6,
// "6", 6.0, 6e0. What the vendor's limit makes of a length it says itself.
func parseSeconds(v string) (int, error) {
	whole := func() (int, bool) {
		if !decimalNumber.MatchString(v) {
			return 0, false
		}
		n, err := strconv.ParseFloat(v, 64)
		if err != nil || n != math.Trunc(n) || n < 1 || n > math.MaxInt32 {
			return 0, false
		}
		return int(n), true
	}
	if n, ok := whole(); ok {
		return n, nil
	}
	return 0, fmt.Errorf("seconds is a whole number of at least 1, not %q", v)
}

// videoID is the id of a video p is making for vendorID, started at t. It
// names the provider, the vendor's id, the start and whose sign-in started it.
func videoID(p provider.Provider, vendorID string, t time.Time) string {
	return "video_" + p.ID + "." + vendorID + "." + strconv.FormatInt(t.Unix(), 10) + "." + signer(p)
}

// signer is a short mark of the account p signs in as, so a video can be
// told from those of the account signed in before a switch.
func signer(p provider.Provider) string {
	if p.Account == nil {
		return "0"
	}
	sum := sha256.Sum256([]byte(p.Account.User))
	return hex.EncodeToString(sum[:3])
}

// idPart is what a provider id or a vendor's request id is made of; an id
// is put in a URL, so nothing that would change its path gets through.
var idPart = lazyre.New(`^[A-Za-z0-9_-]+$`)

// parseVideoID is the provider, vendor id, start and signer of a video's id.
func parseVideoID(id string) (providerID, vendorID string, started time.Time, by string, ok bool) {
	rest, found := strings.CutPrefix(id, "video_")
	if !found {
		return
	}
	parts := strings.Split(rest, ".")
	if len(parts) != 4 || !idPart.MatchString(parts[0]) || !idPart.MatchString(parts[1]) || !idPart.MatchString(parts[3]) {
		return
	}
	sec, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil {
		return
	}
	return parts[0], parts[1], time.Unix(sec, 0), parts[3], true
}

// videoMaker finds the provider and signer named by a video's id.
func videoMaker(id string) (provider.Provider, string, error) {
	pid, vendorID, _, by, ok := parseVideoID(id)
	if !ok {
		return provider.Provider{}, "", fmt.Errorf("%q isn't the id of a video magpie is making", id)
	}
	found, err := provider.Find(pid)
	if err != nil || !found.IsRemoteMagpie() && len(customVideomakers(*found)) == 0 {
		return provider.Provider{}, "", fmt.Errorf("no provider %q makes videos here", pid)
	}
	if !found.IsRemoteMagpie() {
		// Ask on the key or plugin account that started the video.
		q, ok := markedKey(*found, by)
		if !ok {
			return provider.Provider{}, "", fmt.Errorf("this video was started with a key of %s that is no longer on: turn it back on to get the video", found.Name)
		}
		return q, vendorID, nil
	}
	if signer(*found) != by {
		return provider.Provider{}, "", fmt.Errorf("this video was started with another %s account than the one signed in now: sign back in to it to get the video", found.Name)
	}
	return *found, vendorID, nil
}

// remoteVideoID is the id of a video another magpie (p) is making, by its
// id there: that has dots in it, so it goes in base64.
func remoteVideoID(p provider.Provider, theirs string, t time.Time) string {
	return videoID(p, base64.RawURLEncoding.EncodeToString([]byte(theirs)), t)
}

// theirVideoID is the other magpie's id of a video, from remoteVideoID's.
func theirVideoID(vendorID string) string {
	b, _ := base64.RawURLEncoding.DecodeString(vendorID)
	return string(b)
}

// remoteVideoBody is f as another magpie's videos API takes it: OpenAI's,
// the images as data URLs.
func remoteVideoBody(model string, f filming) []byte {
	req := map[string]any{}
	for k, v := range f.Extra {
		req[k] = v
	}
	req["model"], req["prompt"] = model, f.Prompt
	if f.Seconds != "" {
		req["seconds"] = f.Seconds
	}
	if f.Size != "" {
		req["size"] = f.Size
	}
	if f.Start != nil {
		req["input_reference"] = f.Start.dataURL()
	}
	if f.End != nil {
		req["last_frame"] = f.End.dataURL()
	}
	var refs []string
	for _, pic := range f.References {
		refs = append(refs, pic.dataURL())
	}
	if len(refs) > 0 {
		req["reference_images"] = refs
	}
	b, _ := json.Marshal(req)
	return b
}

// asOurs is another magpie's video object with this magpie's id for it and
// name for its model.
func asOurs(b []byte, p provider.Provider, id string) (map[string]any, error) {
	var obj map[string]any
	if err := json.Unmarshal(b, &obj); err != nil || obj == nil {
		return nil, fmt.Errorf("%s's answer isn't a video's: %v", p.Name, err)
	}
	obj["id"] = id
	if m, _ := obj["model"].(string); m != "" {
		obj["model"] = p.ID + "/" + m
	}
	return obj, nil
}

// remoteVideoURL is where another magpie, or a provider's OpenAI-shaped
// videos API, answers for a video, with suffix ("" or "/content").
func remoteVideoURL(p provider.Provider, vendorID, suffix string) string {
	return videoBase(p) + "/videos/" + url.PathEscape(theirVideoID(vendorID)) + suffix
}

// videosCreate starts a video and answers with its id.
func (s *Server) videosCreate(w http.ResponseWriter, r *http.Request) {
	inputBody, admitted := s.requestBody(w, r, provider.Chat)
	if !admitted {
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(inputBody))
	defer func() {
		if r.MultipartForm != nil {
			r.MultipartForm.RemoveAll()
		}
	}()
	start := time.Now()
	f, err := readFilming(r)
	if err != nil {
		writeError(w, provider.Chat, 400, err.Error())
		return
	}
	who := callerOf(r)
	call := Call{Time: start, From: provider.Chat, Agent: who.agent, Via: who.via, Model: f.Model, headers: headerLogOf(r.Context())}
	usage.Saw(agentOf(r))
	fail := func(code int, msg string) {
		call.Status, call.Error, call.Millis = code, msg, time.Since(start).Milliseconds()
		writeError(w, provider.Chat, code, msg)
		s.record(call)
	}
	named := f.Model != "" // a gateway key's models hold one the caller names (#882)
	if f.Model == "" {
		m, ok := videomaker()
		if !ok {
			fail(400, "no model to make videos with: configure an enabled provider with a video model and select it in Settings → Models → Images → Video generation")
			return
		}
		f.Model, call.Model = m, m
	}
	p, model, ok := mediaGroupFirst(f.Model, provider.KindVideo)
	if !ok {
		p, model, ok = provider.Resolve(f.Model)
	}
	if !ok {
		p, model, ok = bareVideomaker(f.Model)
	}
	if !ok {
		if off, isOff := provider.SwitchedOff(f.Model); isOff {
			fail(404, switchedOff(off, f.Model))
			return
		}
		fail(404, fmt.Sprintf("magpie knows no model %q to make videos with", f.Model))
		return
	}
	g, ms, isGroup := mediaMembers(f.Model, provider.KindVideo)
	if !isGroup {
		g, ms, isGroup = groupToMake(f.Model, p, model, func(ref string) (provider.Group, []provider.Member, bool) {
			return mediaMembers(ref, provider.KindVideo)
		})
	}
	if isGroup {
		r = heldByGroup(r, g) // held to the group's accounts, if it is
	}
	keyWho, keyHeld := keyHolds(r)
	if named && (isGroup && !groupGiven(r, keyWho, keyHeld, g, ms) || keyHeld && !isGroup && !modelAllowed(keyWho, p, model)) {
		fail(keyModelRefusal(w, keyWho, f.Model))
		return
	}
	if msg, off := modelOff(p, model, f.Model); off { // disabled by the user (#1867)
		fail(403, msg)
		return
	}
	// the models to start the video on, the next asked while one fails: a
	// routing group's members in its routing's order, as a drawing's
	// (#2005), else the one
	tries := []provider.Member{{Provider: p, Model: model}}
	if isGroup {
		var paused []provider.Paused
		if ms, paused = provider.PausedOut(g.Live(), ms, agentOf(r), "", ruleClock()); len(ms) == 0 && len(paused) > 0 {
			fail(503, pausedError(f.Model, paused))
			return
		}
		var keeps map[string]bool
		if keyHeld {
			keeps = groupKeeps(keyWho, g, ms)
		}
		t := s.drawingTries(keyRouted(access.Caller(r.Context()), g), ms, keeps, servesKind(provider.KindVideo))
		if len(t) == 0 && keeps != nil {
			fail(keyGroupRefusal(w, keyWho, f.Model, ms))
			return
		}
		if len(t) > 0 {
			tries = t
		}
	}
	call.To = provider.Chat
	prompt := f.Prompt
	var hits, extra maskHits
	// masked unless every model it may start on is a provider the user
	// set to go unmasked (unmaskedMembers), as a chat's is
	if !unmaskedMembers(tries) {
		var unmask func()
		w, f.Prompt, unmask, hits, err = redactedPromptHits(r.Context(), w, f.Prompt)
		defer unmask()
		// the fields passed on as they came are masked as the prompt is: a
		// negative_prompt is the user's text all the same
		if err == nil {
			err = maskStrings(r.Context(), f.Extra, &extra)
		}
		if err != nil { // fails closed
			fail(maskStatus(err), err.Error())
			return
		}
	}
	n := extra.N
	hits.Add(extra)
	sent := f.Prompt
	if b, e := json.Marshal(f.Extra); e == nil && extra.N > 0 {
		sent += " " + string(b)
	}
	// the record names the member that had it last (noteMaskedUntil)
	// the Routing page lists it as it does a chat, each member asked a
	// try of its one route (sideRoute); its polls and download are the
	// same video, and add none
	var grp *GroupRef
	if isGroup {
		grp = groupRef(g, ms)
	}
	side := s.beginSide(r, start, call.Model, p.ID, grp)
	masked, noted := noteMaskedUntil(r, "video", hits, sent, side.id(), cmp.Or(call.Provider, p.ID), call.Model)
	side.masked(masked)
	defer func() { noted(call.Provider, model) }()
	if n > 0 && f.Prompt == prompt { // the prompt's mask wraps w already
		var done func()
		w, done = restoring(w)
		defer done()
	}
	ctx, cancel := drawWithin(r.Context(), videoTimeout)
	defer cancel()
	var (
		v       videoStart
		code    int
		skipped []string
	)
	for i, m := range tries {
		model = m.Model
		at := time.Now()
		v, code, err = s.startVideo(ctx, memberOn(r, g, m), m.Provider, m.Model, f)
		p, call.Provider = v.p, v.p.ID
		side.tryAt(candidateOf(v.p, m.Model), at)(code, err)
		// a group's next member is asked as a chat's would be: while this
		// one can't make videos, its vendor fails, is out of quota or
		// doesn't serve the model; a refusal of the request is the request's
		if err == nil || ctx.Err() != nil || i+1 == len(tries) || !v.unfit && !retryable(code, []byte(err.Error())) {
			break
		}
		skipped = append(skipped, m.Provider.ID+"/"+m.Model+": "+err.Error())
	}
	call.Fallback = strings.Join(skipped, "; ")
	if err != nil && !v.asked {
		// turned away before any vendor was asked: nothing was spent
		msg := err.Error()
		if len(skipped) > 0 {
			msg += " (tried first: " + call.Fallback + ")"
		}
		side.end(p, model, code, errors.New(msg), Usage{})
		fail(code, msg)
		return
	}
	b := v.answer
	call.Millis, call.Status = time.Since(start).Milliseconds(), code
	var started map[string]any
	theirs := ""
	if err == nil {
		json.Unmarshal(b, &started)
		if theirs, _ = started["id"].(string); theirs == "" {
			code, err = 502, fmt.Errorf("%s started no video: its answer had no id", p.Name)
			call.Status = code
		}
	}
	side.end(p, model, call.Status, err, Usage{})
	appendUsage(r, usage.Record{RouteID: side.id(), Operation: "generate_content", Time: start, Agent: call.Agent, Via: call.Via, Provider: p.ID, Host: p.Where(), Model: model, Requested: call.Model, ProviderAccount: accountOf(p),
		Millis: call.Millis, Status: call.Status, Session: sessionOf(r.Header)})
	if err != nil {
		call.Error = err.Error()
		s.record(call)
		msg := err.Error()
		if len(skipped) > 0 {
			msg += " (tried first: " + call.Fallback + ")"
		}
		writeError(w, provider.Chat, code, msg)
		return
	}
	s.record(call)
	if p.IsRemoteMagpie() {
		obj, _ := asOurs(b, p, remoteVideoID(p, theirs, start))
		writeJSON(w, 200, obj)
		return
	}
	obj, _ := asOurs(b, p, customVideoID(p, theirs, start))
	if _, ok := obj["model"]; !ok {
		obj["model"] = p.ID + "/" + model
	}
	writeJSON(w, 200, obj)
}

// videoStart records the key or account and the result of a video start.
type videoStart struct {
	p      provider.Provider
	answer []byte
	asked  bool // a vendor was asked: what it answered is recorded
	unfit  bool // the model makes no videos: none was asked
}

// startVideo sends the request to an OpenAI-shaped video API.
func (s *Server) startVideo(ctx context.Context, r *http.Request, p provider.Provider, model string, f filming) (videoStart, int, error) {
	// the headers the user gave the video model
	ctx = provider.WithModel(ctx, p.ID, model)
	// the provider's other keys to start the video on, when the first
	// says it doesn't serve the model
	var keys []candidate
	if !p.IsRemoteMagpie() && filmsCustom(p, model) {
		// at a provider's own videos API: sent on the first key a chat
		// for the model would go to (#1657), never one whose own list of
		// models leaves it out, nor one the calling key may not use
		// (#905); the video's id names the key, which it is asked after on
		cs, code, msg := s.onKeys(r, p, model, f.Model)
		if code != 0 {
			return videoStart{p: p}, code, errors.New(msg)
		}
		p, keys = cs[0].p, cs[1:]
	} else if keyWho, held := accountHolds(r); held {
		// held to some accounts (#905): sent on a key the calling key may
		// use, of those in use — not the provider's first alone, which a
		// key held to a later one was refused by — or none, refused
		var ok bool
		if p, ok = allowedKey(keyWho, p, model); !ok {
			return videoStart{p: p}, 403, errors.New(keyAccountsError(keyWho, f.Model))
		}
	}
	v := videoStart{p: p}
	if !p.IsRemoteMagpie() {
		if msg := f.remoteVideoInput(); msg != "" {
			return v, 400, errors.New(msg)
		}
		if !filmsCustom(p, model) {
			v.unfit = true
			return v, 400, fmt.Errorf("%s/%s can't make videos: choose a video model from an enabled plugin, a Remote magpie, or a custom provider with a video model", p.ID, model)
		}
	}
	at, body := videoBase(p)+"/videos", remoteVideoBody(model, f)
	v.asked = true
	b, code, err := s.send(ctx, p, at, "application/json", body, true)
	// A model unavailable on this key can still be served by the next.
	for ; err != nil && len(keys) > 0 && ctx.Err() == nil && keyLacksModel(code, err); keys = keys[1:] {
		p = keys[0].p
		b, code, err = s.send(ctx, p, at, "application/json", body, true)
	}
	v.p, v.answer = p, b
	return v, code, err
}

// videoAsker enforces the caller's account scope before polling a video.
// A custom provider or plugin uses the signer that started it. A Remote
// magpie is asked on an allowed key, as when starting a video.
func videoAsker(r *http.Request, p provider.Provider) (provider.Provider, string) {
	who, held := accountHolds(r)
	if !held {
		return p, ""
	}
	if !p.IsRemoteMagpie() && len(customVideomakers(p)) > 0 {
		if p.Key == "" && p.Account == nil || accountAllowed(who, candidate{p: p}) {
			return p, ""
		}
		return p, keyAccountsError(who, p.ID)
	}
	q, ok := allowedKey(who, p, "")
	if !ok {
		return p, keyAccountsError(who, p.ID)
	}
	return q, ""
}

// videoModelHeld is what the calling key is told when its models hold it
// from a video of p's model (#882), as they hold it from starting one: ""
// when they don't. A video whose model the vendor doesn't say is held.
func videoModelHeld(r *http.Request, p provider.Provider, model string) string {
	who, held := keyHolds(r)
	if !held || model != "" && modelAllowed(who, p, model) {
		return ""
	}
	if model == "" {
		return fmt.Sprintf("The gateway key %q may not ask after this video: %s didn't say which model makes it.", who.KeyName, p.Name)
	}
	return keyModelError(who, p.ID+"/"+model)
}

// openAIVideo is how a video at an OpenAI-shaped videos API (another
// magpie's, a provider's) is going, with this magpie's id for it, and the
// model making it as that API names it.
func (s *Server) openAIVideo(ctx context.Context, p provider.Provider, vendorID, id string) (map[string]any, string, int, error) {
	b, code, err := s.sendAs(ctx, p, http.MethodGet, remoteVideoURL(p, vendorID, ""), "", nil, true)
	if err != nil {
		return nil, "", code, err
	}
	obj, err := asOurs(b, p, id)
	if err != nil {
		return nil, "", 502, err
	}
	model, _ := obj["model"].(string)
	return obj, strings.TrimPrefix(model, p.ID+"/"), 200, nil
}

// videosGet answers how a video is going.
func (s *Server) videosGet(w http.ResponseWriter, r *http.Request) {
	// A later poll can echo the prompt masked when the video was created.
	w, done := restoring(w)
	defer done()
	id := r.PathValue("id")
	p, vendorID, err := videoMaker(id)
	if err != nil {
		writeError(w, provider.Chat, 404, err.Error())
		return
	}
	p, held := videoAsker(r, p)
	if held != "" {
		writeError(w, provider.Chat, 403, held)
		return
	}
	ctx, cancel := drawWithin(r.Context(), videoTimeout)
	defer cancel()
	obj, model, code, err := s.openAIVideo(ctx, p, vendorID, id)
	if err != nil {
		writeError(w, provider.Chat, code, err.Error())
		return
	}
	if held := videoModelHeld(r, p, model); held != "" {
		writeError(w, provider.Chat, 403, held)
		return
	}
	writeJSON(w, 200, obj)
}

// videosContent sends the video's bytes once it is made.
func (s *Server) videosContent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, vendorID, err := videoMaker(id)
	if err != nil {
		writeError(w, provider.Chat, 404, err.Error())
		return
	}
	p, held := videoAsker(r, p)
	if held != "" {
		writeError(w, provider.Chat, 403, held)
		return
	}
	ctx, cancel := drawWithin(r.Context(), videoTimeout)
	defer cancel()
	if _, models := keyHolds(r); models {
		// The bytes carry no model, so ask for the video's metadata first.
		_, model, code, err := s.openAIVideo(ctx, p, vendorID, id)
		if err != nil {
			writeError(w, provider.Chat, code, err.Error())
			return
		}
		if held := videoModelHeld(r, p, model); held != "" {
			writeError(w, provider.Chat, 403, held)
			return
		}
	}
	s.remoteVideoContent(ctx, w, p, vendorID)
}

// remoteVideoContent passes on the bytes of a video another magpie, or a
// provider's OpenAI-shaped videos API, made, or what it says of one it
// hasn't.
func (s *Server) remoteVideoContent(ctx context.Context, w http.ResponseWriter, p provider.Provider, vendorID string) {
	ctx = p.Via(ctx)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, remoteVideoURL(p, vendorID, "/content"), nil)
	if err != nil {
		writeError(w, provider.Chat, 502, err.Error())
		return
	}
	// magpie's, or the agent's own where the provider passes it on (#1851)
	stampUA(ctx, p, req.Header)
	if p.IsRemoteMagpie() {
		// vendors are told no caller
		req.Header.Set("User-Agent", "magpie/"+Version)
		passOnCaller(ctx, req)
		passOnUA(req, callerUA(ctx))
	}
	if err := p.Sign(ctx, req, provider.Chat, nil); err != nil {
		writeError(w, provider.Chat, 502, err.Error())
		return
	}
	res, err := p.Do(s.client, req)
	if err != nil {
		writeError(w, provider.Chat, 502, fmt.Sprintf("the video couldn't be fetched: %v", err))
		return
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		said, ok := provider.Unsaid(b)
		if !ok {
			said = vendorMessage(b)
		}
		writeError(w, provider.Chat, res.StatusCode, p.Name+": "+said)
		return
	}
	w.Header().Set("Content-Type", cmp.Or(res.Header.Get("Content-Type"), "video/mp4"))
	if res.ContentLength > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(res.ContentLength, 10))
	}
	w.WriteHeader(200)
	io.Copy(w, io.LimitReader(res.Body, maxVideoBytes))
}

// maskStrings masks every string in v (a decoded JSON value) in place as a
// prompt is masked, adding what it swapped to h; an error when it can't
// (fail closed).
func maskStrings(ctx context.Context, v any, h *maskHits) error {
	one := func(str string) (string, error) {
		_, m, got, err := maskTextHits(ctx, str)
		h.Add(got)
		return m, err
	}
	var err error
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			if str, ok := e.(string); ok {
				x[k], err = one(str)
			} else {
				err = maskStrings(ctx, e, h)
			}
			if err != nil {
				return err
			}
		}
	case []any:
		for i, e := range x {
			if str, ok := e.(string); ok {
				x[i], err = one(str)
			} else {
				err = maskStrings(ctx, e, h)
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}
