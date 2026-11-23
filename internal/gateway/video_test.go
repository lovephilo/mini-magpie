package gateway

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

const (
	mediaPluginID = "test-media"
	mediaImageID  = "sensenova-u1.5-lite"
	mediaVideoID  = "veo-3.1-generate-preview"
	mediaImageRef = mediaPluginID + "/" + mediaImageID
	mediaVideoRef = mediaPluginID + "/" + mediaVideoID
)

// mediaUpstream serves the OpenAI-shaped images and videos APIs that a
// media plugin declares. It records calls and completes a video after two polls.
type mediaUpstream struct {
	mu    sync.Mutex
	paths []string
	sent  map[string][]string
	polls int
}

func newMediaUpstream(t *testing.T) *mediaUpstream {
	t.Helper()
	t.Setenv("FAKE_SENSENOVA", "1")
	t.Setenv("FAKE_VIDEO", "1")
	up := &mediaUpstream{sent: map[string][]string{}}
	if id := besideFake(t, mediaPluginID, up); id != mediaPluginID {
		t.Fatalf("media plugin saved as %s", id)
	}
	return up
}

func (up *mediaUpstream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	body := string(b)
	up.mu.Lock()
	defer up.mu.Unlock()
	up.paths = append(up.paths, r.Method+" "+r.URL.Path)
	up.sent[r.URL.Path] = append(up.sent[r.URL.Path], body)
	w.Header().Set("Content-Type", "application/json")
	switch r.Method + " " + r.URL.Path {
	case "POST /v1/images/generations", "POST /v1/images/edits":
		if strings.Contains(body, "REFUSED") {
			w.WriteHeader(400)
			io.WriteString(w, `{"error":{"message":"Generated image rejected by content moderation."}}`)
			return
		}
		png := base64.StdEncoding.EncodeToString(pngBytes)
		io.WriteString(w, `{"data":[{"b64_json":"`+png+`"}]}`)
	case "POST /v1/videos":
		switch {
		case strings.Contains(body, "TOOLONG") || strings.Contains(body, `"seconds":"40"`):
			w.WriteHeader(400)
			io.WriteString(w, `{"error":{"message":"Duration must be between 1 and 15 seconds"}}`)
		case strings.Contains(body, "NOID"):
			io.WriteString(w, `{}`)
		case strings.Contains(body, "FAILING"):
			io.WriteString(w, `{"id":"req-fail","status":"queued","model":"`+mediaVideoID+`"}`)
		default:
			io.WriteString(w, `{"id":"req-1","status":"queued","model":"`+mediaVideoID+`"}`)
		}
	case "GET /v1/videos/req-1":
		up.polls++
		switch up.polls {
		case 1:
			io.WriteString(w, `{"status":"queued","model":"`+mediaVideoID+`"}`)
		case 2:
			io.WriteString(w, `{"status":"in_progress","progress":40,"model":"`+mediaVideoID+`"}`)
		default:
			io.WriteString(w, `{"status":"completed","progress":100,"model":"`+mediaVideoID+`","seconds":"6"}`)
		}
	case "GET /v1/videos/req-fail":
		io.WriteString(w, `{"status":"failed","model":"`+mediaVideoID+`","error":{"message":"image_url must either be a base64-encoded image or a URL."}}`)
	case "GET /v1/videos/req-1/content":
		if up.polls < 2 {
			w.WriteHeader(409)
			io.WriteString(w, `{"error":{"message":"the video is still in progress"}}`)
			return
		}
		w.Header().Set("Content-Type", "video/mp4")
		io.WriteString(w, "fake-mp4-bytes")
	default:
		http.NotFound(w, r)
	}
}

func (up *mediaUpstream) body(path string, i int) string {
	up.mu.Lock()
	defer up.mu.Unlock()
	if i >= len(up.sent[path]) {
		return ""
	}
	return up.sent[path][i]
}

func request(t *testing.T, s *Server, method, path, ct, body string) (int, map[string]any, []byte, http.Header) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	s.Handler().ServeHTTP(rec, req)
	var obj map[string]any
	json.Unmarshal(rec.Body.Bytes(), &obj)
	return rec.Code, obj, rec.Body.Bytes(), rec.Result().Header
}

func errorOf(obj map[string]any) string {
	if e, ok := obj["error"].(map[string]any); ok {
		m, _ := e["message"].(string)
		return m
	}
	return ""
}

func TestVideoIDsRoundTrip(t *testing.T) {
	id := videoID(provider.Provider{ID: "studio"}, "0ab-12", time.Unix(1790000000, 0))
	if id != "video_studio.0ab-12.1790000000.0" {
		t.Fatalf("id %q", id)
	}
	if pid, vid, at, by, ok := parseVideoID(id); !ok || pid != "studio" || vid != "0ab-12" || at.Unix() != 1790000000 || by != "0" {
		t.Fatalf("parsed %q %q %v %q %v", pid, vid, at, by, ok)
	}
	for _, bad := range []string{"", "video_", "video_studio", "video_studio.x", "video_studio.x.y", "video_studio.x.1", "video_.x.1.0", "video_studio..1.0", "studio.x.1.0", "video_studio.x.1.2.3",
		"video_studio.x?a=1.1.0", "video_studio.x/y.1.0", "video_studio.x y.1.0", "video_studio.%2e%2e.1.0", "video_studio.x#.1.0", "video_stu/dio.x.1.0"} {
		if _, _, _, _, ok := parseVideoID(bad); ok {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestVideoRequestsAreTurnedAway(t *testing.T) {
	newMediaUpstream(t)
	s := New()
	for _, c := range []struct {
		name, method, path, body string
		code                     int
		want                     string
	}{
		{"no prompt", "POST", "/v1/videos", `{"model":"` + mediaVideoRef + `"}`, 400, "say what to film"},
		{"not JSON", "POST", "/v1/videos", `nope`, 400, "isn't JSON"},
		{"seconds not a number", "POST", "/v1/videos", `{"prompt":"x","seconds":"a few"}`, 400, "whole number"},
		{"seconds below one", "POST", "/v1/videos", `{"prompt":"x","seconds":0}`, 400, "at least 1"},
		{"a chat model", "POST", "/v1/videos", `{"prompt":"x","model":"` + mediaPluginID + `/fake-1"}`, 400, "can't make videos"},
		{"no such model", "POST", "/v1/videos", `{"prompt":"x","model":"nobody/nothing"}`, 404, "knows no model"},
		{"the vendor's limit is said", "POST", "/v1/videos", `{"prompt":"TOOLONG","seconds":"99"}`, 400, "Duration must be between 1 and 15 seconds"},
		{"the vendor sent no id", "POST", "/v1/videos", `{"prompt":"NOID"}`, 502, "no id"},
		{"an id that isn't one", "GET", "/v1/videos/nonsense", ``, 404, "isn't the id of a video"},
		{"a provider that makes none", "GET", "/v1/videos/video_nobody.x.1.0", ``, 404, "no provider"},
		{"content of an id that isn't one", "GET", "/v1/videos/nonsense/content", ``, 404, "isn't the id of a video"},
	} {
		code, obj, raw, _ := request(t, s, c.method, c.path, "application/json", c.body)
		if code != c.code || !strings.Contains(errorOf(obj), c.want) {
			t.Errorf("%s: %d %s", c.name, code, raw)
		}
	}
}

func TestVideoNeedsAMaker(t *testing.T) {
	codexSignedIn(t)
	s := New()
	code, obj, raw, _ := request(t, s, "POST", "/v1/videos", "application/json", `{"prompt":"a kite"}`)
	if code != 400 || !strings.Contains(errorOf(obj), "no model to make videos with") {
		t.Fatalf("%d %s", code, raw)
	}
}

func mustFind(t *testing.T, id string) provider.Provider {
	t.Helper()
	p, err := provider.Find(id)
	if err != nil {
		t.Fatal(err)
	}
	return *p
}

// An id is put in the vendor's URL with the account's token: what would
// change the path is turned away before anything is sent.
func TestVideoIDCannotChangeTheUpstreamPath(t *testing.T) {
	up := newMediaUpstream(t)
	s := New()
	by := keyMark(mustFind(t, mediaPluginID))
	for _, vendor := range []string{"x%3Fa=1", "x%2Fy", "..%2F..%2Fother", "x%23y", "x%20y", "%2e%2e"} {
		for _, suffix := range []string{"", "/content"} {
			code, obj, raw, _ := request(t, s, "GET", "/v1/videos/video_"+mediaPluginID+"."+vendor+".1."+by+suffix, "", "")
			if code != 404 || !strings.Contains(errorOf(obj), "isn't the id of a video") {
				t.Errorf("%s%s: %d %s", vendor, suffix, code, raw)
			}
		}
	}
	if len(up.paths) != 0 {
		t.Fatalf("the vendor was asked: %v", up.paths)
	}
}

// Turning image generation off in the Settings turns the video a request
// that names no model gets off with it; one that names its model is its own.
func TestVideoFollowsImageGenOff(t *testing.T) {
	up := newMediaUpstream(t)
	s := New()
	st := settings.Load()
	st.ImageGen = "off"
	if err := settings.Save(st); err != nil {
		t.Fatal(err)
	}
	if m, ok := videomaker(); ok || m != "" {
		t.Fatalf("videomaker = %q %v", m, ok)
	}
	code, obj, raw, _ := request(t, s, "POST", "/v1/videos", "application/json", `{"prompt":"a kite"}`)
	if code != 400 || !strings.Contains(errorOf(obj), "no model to make videos with") {
		t.Fatalf("%d %s", code, raw)
	}
	if len(up.paths) != 0 {
		t.Fatalf("the vendor was asked: %v", up.paths)
	}
	code, _, raw, _ = request(t, s, "POST", "/v1/videos", "application/json", `{"prompt":"a kite","model":"`+mediaVideoRef+`"}`)
	if code != 200 {
		t.Fatalf("a named model: %d %s", code, raw)
	}
	// on again, or set to an image model of another vendor, video keeps its own default
	for _, v := range []string{"", "art/painter-image-preview"} {
		st.ImageGen = v
		settings.Save(st)
		if m, ok := videomaker(); !ok || m != mediaVideoRef {
			t.Fatalf("ImageGen %q: videomaker = %q %v, want %q", v, m, ok, mediaVideoRef)
		}
	}
}

// A listed video model can be requested without the provider prefix.
func TestVideoModelByItsBareName(t *testing.T) {
	up := newMediaUpstream(t)
	s := New()
	code, obj, raw, _ := request(t, s, "POST", "/v1/videos", "application/json", `{"prompt":"a kite","model":"`+mediaVideoID+`"}`)
	if code != 200 || obj["model"] != mediaVideoRef {
		t.Fatalf("%d %s", code, raw)
	}
	if sent := up.body("/v1/videos", 0); !strings.Contains(sent, `"model":"`+mediaVideoID+`"`) {
		t.Fatalf("sent %s", sent)
	}
	for name, c := range map[string]struct {
		code int
		want string
	}{"nothing": {404, "knows no model"}, "fake-1": {400, "can't make videos"}} {
		code, obj, raw, _ := request(t, s, "POST", "/v1/videos", "application/json", `{"prompt":"a kite","model":"`+name+`"}`)
		if code != c.code || !strings.Contains(errorOf(obj), c.want) {
			t.Errorf("%s: %d %s", name, code, raw)
		}
	}
}
