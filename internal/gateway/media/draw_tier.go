package media

// A resolution tier (1K, 2K, 4K) is how large an image is asked to be
// drawn, apart from its shape (skingstyle48487 on X: a 4K asked through the
// image MCP came back at 2K). Settings › Images › Resolution sets the one
// the image MCP asks when the agent names none (settings.ImageResolution),
// and an agent can name one in generate_image's resolution, or in size
// ("4K"). The gateway converts the tier into the upstream API's fields.
//
//   - Gemini's generateContent: imageConfig.imageSize "1K", "2K" or "4K"
//     (the Gemini 3 image models; a 2.x or Lite one draws at 1K alone);
//   - chat completions: image_config's image_size beside aspect_ratio
//     for a Gemini image model;
//   - an OpenAI-shaped images API (GPT Image 2 and later, a relay's
//     models): size as the WIDTHxHEIGHT the tier is at the ratio asked,
//     within GPT Image 2's 3840px edge and 8,294,400 pixels.
//
// A model whose sizes stop short of a tier (GPT Image 1, DALL·E, a 2.x
// Gemini) is asked at its own size; and a vendor that turns the tier away
// with a 400 is asked once more without it (drawTiered), so a tier set in
// Settings never stops an image being drawn. An explicit WIDTHxHEIGHT from
// the agent is the size, over any tier.

import (
	"bytes"
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// TierOf is s as a resolution tier, "1K", "2K" or "4K", in any case; "" for
// anything else.
func TierOf(s string) string {
	switch t := strings.ToUpper(strings.TrimSpace(s)); t {
	case "1K", "2K", "4K":
		return t
	}
	return ""
}

// IsPixels is whether size is WIDTHxHEIGHT.
func IsPixels(size string) bool {
	w, h, ok := strings.Cut(strings.ToLower(strings.TrimSpace(size)), "x")
	if !ok {
		return false
	}
	x, err1 := strconv.Atoi(strings.TrimSpace(w))
	y, err2 := strconv.Atoi(strings.TrimSpace(h))
	return err1 == nil && err2 == nil && x > 0 && y > 0
}

// Shape is size without a tier given as size: a ratio, WIDTHxHEIGHT, or "".
func Shape(size string) string {
	if TierOf(size) != "" {
		return ""
	}
	return size
}

// SettleTier reads a drawing's tier: resolution as given, or a tier given
// as size ("4K"; Shape leaves it out where the tier is sent). A
// WIDTHxHEIGHT size is the size asked, and no tier goes beside it. A
// resolution that isn't a tier (or auto) is an error.
func SettleTier(size, resolution string) (string, error) {
	resolution = strings.TrimSpace(resolution)
	t := TierOf(resolution)
	if t == "" && resolution != "" && !strings.EqualFold(resolution, "auto") {
		return "", fmt.Errorf("resolution is 1K, 2K or 4K (or auto for the model's own), not %q", resolution)
	}
	if st := TierOf(size); st != "" && t == "" && !strings.EqualFold(resolution, "auto") {
		t = st
	}
	if IsPixels(size) {
		t = ""
	}
	return t, nil
}

// ImageTier is the resolution the image MCP asks the images API for: the
// one the agent named (arg: 1K, 2K, 4K, or auto for none), else, unless
// the agent gave a size of its own (WIDTHxHEIGHT, or a tier as size),
// Settings › Images › Resolution's. "" asks for none.
func ImageTier(arg, size string) (string, error) {
	arg = strings.TrimSpace(arg)
	switch {
	case strings.EqualFold(arg, "auto"):
		return "", nil
	case TierOf(arg) != "":
		return TierOf(arg), nil
	case arg != "":
		return "", fmt.Errorf("resolution is 1K, 2K or 4K (or auto for the model's own), not %q", arg)
	}
	if size = strings.TrimSpace(size); size != "" && !strings.EqualFold(size, "auto") && !strings.Contains(size, ":") {
		return "", nil
	}
	return TierOf(settings.Load().ImageResolution), nil
}

// TierEdge is the long side, in pixels, a tier names.
func TierEdge(t string) int {
	switch t {
	case "1K":
		return 1024
	case "2K":
		return 2048
	case "4K":
		return 4096
	}
	return 0
}

// BareModel is a model id as its maker names it: without models/ or a
// relay's vendor/ before it, in lower case.
func BareModel(model string) string {
	m := strings.ToLower(strings.TrimSpace(model))
	if i := strings.LastIndex(m, "/"); i >= 0 {
		m = m[i+1:]
	}
	return m
}

// DrawsCodex is whether p is a ChatGPT account, which draws at its Codex
// backend's images API.
func DrawsCodex(p provider.Provider) bool {
	return p.Account != nil && p.Account.Agent == "codex" && p.Base(provider.Responses) != ""
}

// SenseNovaDrawer is whether model is one of SenseNova's U1 image models
// (sensenova-u1.5-lite, sensenova-u1.5-fast), whose /images/edits takes
// JSON alone, the images as [{"image_url": "data:…"}], and whose answer
// is a link for 24 hours unless response_format asks for b64_json.
func SenseNovaDrawer(model string) bool {
	return strings.Contains(strings.ToLower(model), "sensenova-u1")
}

// AspectOf is the ratio an images API size ("1536x1024") is, as the models
// that take a ratio name it: the nearest of those they take. "" for none
// or "auto".
func AspectOf(size string) string {
	return AspectAmong(size, []string{"1:1", "2:3", "3:2", "3:4", "4:3", "4:5", "5:4", "9:16", "16:9", "21:9"})
}

// AspectAmong is size as the nearest of the aspect ratios in ratios: a
// ratio given as one passes through, WIDTHxHEIGHT is matched to the closest.
func AspectAmong(size string, ratios []string) string {
	w, h, ok := strings.Cut(strings.ToLower(strings.TrimSpace(size)), "x")
	if !ok {
		if strings.Contains(size, ":") {
			return strings.TrimSpace(size)
		}
		return ""
	}
	x, err1 := strconv.ParseFloat(w, 64)
	y, err2 := strconv.ParseFloat(h, 64)
	if err1 != nil || err2 != nil || x <= 0 || y <= 0 {
		return ""
	}
	best, bestD := "", math.Inf(1)
	for _, r := range ratios {
		a, b, _ := strings.Cut(r, ":")
		ra, _ := strconv.ParseFloat(a, 64)
		rb, _ := strconv.ParseFloat(b, 64)
		if d := math.Abs(math.Log(x/y) - math.Log(ra/rb)); d < bestD {
			best, bestD = r, d
		}
	}
	return best
}

// ImageSizeOf is the Gemini imageSize bucket an images API size asks for:
// the smallest whose long side covers the size asked, and "" when there is
// nothing to ask. Only 2K and 4K go out: a size at or under the model's 1K
// default is drawn at anyway, and imageSize isn't every image model's
// (Vertex lists 1K, 2K, 4K), so the buckets under 1K aren't asked for what
// the default already gives. A ratio given as one ("16:9") says nothing in
// pixels, and is "" too.
func ImageSizeOf(size string) string {
	w, h, ok := strings.Cut(strings.ToLower(strings.TrimSpace(size)), "x")
	if !ok {
		return ""
	}
	x, err1 := strconv.ParseFloat(w, 64)
	y, err2 := strconv.ParseFloat(h, 64)
	if err1 != nil || err2 != nil || x <= 0 || y <= 0 {
		return ""
	}
	switch m := math.Max(x, y); {
	case m > 2048:
		return "4K"
	case m > 1024:
		return "2K"
	}
	return ""
}

// ImageConfigOf is the imageConfig an images API size asks a Gemini image
// model to draw at: the ratio the size is nearest, with the imageSize
// beside it when a tier is asked, or the size asks past the model's 1K
// default, and the model takes one (TakesImageSize). nil for none.
func ImageConfigOf(model, size, tier string) map[string]string {
	c := map[string]string{}
	if r := AspectOf(size); r != "" {
		c["aspectRatio"] = r
	}
	if tier == "" {
		tier = ImageSizeOf(size)
	}
	if tier != "" && TakesImageSize(model) {
		c["imageSize"] = tier
	}
	if len(c) == 0 {
		return nil
	}
	return c
}

// TakesImageSize is whether a model can be asked for an imageSize past 1K.
// A Gemini image model that draws at 1K alone refuses one: Gemini 2.x's
// (Google documents imageSize for the Gemini 3 image models only), and a
// Lite's, which answers 2K with 400 "Image size 2K is not supported for
// this model" (gemini-3.1-flash-lite-image, Nano Banana 2 Lite). Such a
// model is sent the ratio alone and draws at its own 1K, as it does with no
// size asked. The id is read as Google names it, without models/ or a
// relay's google/; any other model is asked as before.
func TakesImageSize(model string) bool {
	m := BareModel(model)
	switch {
	case strings.HasPrefix(m, "gemini-2"):
		return false
	case strings.HasPrefix(m, "gemini-") || strings.HasPrefix(m, "nano-banana"):
		return !strings.Contains(m, "lite")
	}
	return true
}

// GeminiImage is whether model is a Gemini image model (Nano Banana) that
// takes an imageSize past 1K.
func GeminiImage(model string) bool {
	m := BareModel(model)
	return (strings.HasPrefix(m, "gemini-") || strings.HasPrefix(m, "nano-banana")) && TakesImageSize(model)
}

// FixedSizes is whether model draws only at sizes of its own, none of
// them past 1536px: DALL·E's and GPT Image 1's (1, 1.5, mini).
func FixedSizes(model string) bool {
	m := BareModel(model)
	return strings.HasPrefix(m, "dall-e") || strings.HasPrefix(m, "gpt-image-1") || strings.HasPrefix(m, "chatgpt-image")
}

// GPTImageAny is whether model is GPT Image 2 or later, which draws at any
// WIDTHxHEIGHT within its limits.
func GPTImageAny(model string) bool {
	m := BareModel(model)
	rest, ok := strings.CutPrefix(m, "gpt-image-")
	if !ok {
		return false
	}
	n := strings.IndexFunc(rest, func(r rune) bool { return r < '0' || r > '9' })
	if n < 0 {
		n = len(rest)
	}
	v, err := strconv.Atoi(rest[:n])
	return err == nil && v >= 2
}

// RatioParts is a ratio "16:9" as its two sides; 1:1 for none.
func RatioParts(r string) (float64, float64) {
	a, b, ok := strings.Cut(strings.ReplaceAll(r, " ", ""), ":")
	x, err1 := strconv.ParseFloat(a, 64)
	y, err2 := strconv.ParseFloat(b, 64)
	if !ok || err1 != nil || err2 != nil || x <= 0 || y <= 0 {
		return 1, 1
	}
	return x, y
}

// TierPixels is WIDTHxHEIGHT for tier t at ratio r (1:1 for none): its long
// side the tier's, each side a multiple of 16. gpt holds it to GPT Image
// 2's limits: an edge of 3840 at most, 655,360 to 8,294,400 pixels.
func TierPixels(t, r string, gpt bool) string {
	a, b := RatioParts(r)
	edge := float64(TierEdge(t))
	if gpt {
		edge = min(edge, 3840)
	}
	w, h := edge, edge*b/a
	if b > a {
		w, h = edge*a/b, edge
	}
	round := math.Round
	if gpt {
		const most, least = 8294400, 655360
		if area := w * h; area > most {
			f := math.Sqrt(most / area)
			w, h, round = w*f, h*f, math.Floor
		} else if area < least {
			f := math.Sqrt(least / area)
			w, h, round = w*f, h*f, math.Ceil
		}
	}
	px := func(v float64) int { return max(16, int(round(v/16))*16) }
	return fmt.Sprintf("%dx%d", px(w), px(h))
}

// ImagesAPISize is the size an OpenAI-shaped images API is sent for size/tier:
// size's own, or with a tier, the WIDTHxHEIGHT the tier is at Shape(size)'s
// ratio for a model that takes it.
func ImagesAPISize(p provider.Provider, model, size, tier string) string {
	if tier == "" || p.IsRemoteMagpie() {
		return size
	}
	m := strings.ToLower(model)
	shape := Shape(size)
	switch {
	case FixedSizes(model) || SenseNovaDrawer(m):
		return shape
	}
	r := AspectOf(shape)
	return TierPixels(tier, r, GPTImageAny(model) || DrawsCodex(p))
}

// ChatImageConfig is the image_config a chat model is asked to draw with:
// the ratio, and for a Gemini image model the image_size (a tier, or what
// a pixel size asks past 1K). A request that supplies neither gets no
// image_config.
func ChatImageConfig(model, size, tier string) map[string]string {
	c := map[string]string{}
	if r := AspectOf(Shape(size)); r != "" {
		c["aspect_ratio"] = r
	}
	t := tier
	if t == "" {
		t = ImageSizeOf(size)
	}
	if t != "" && GeminiImage(model) {
		c["image_size"] = t
	}
	if len(c) == 0 {
		return nil
	}
	return c
}

// TierRefused is whether a vendor's refusal of a drawing asked at a tier
// may be of the tier: a 400 or 422, which is asked once more at the
// model's own size.
func TierRefused(tier string, code int, err error) bool {
	return tier != "" && err != nil && (code == 400 || code == 422)
}

// PixelsOf is an image's WIDTHxHEIGHT, read from its header; "" when it
// can't be read.
func PixelsOf(img []byte) string {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(img))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return ""
	}
	return fmt.Sprintf("%dx%d", cfg.Width, cfg.Height)
}

// PixelsSaid is the line a tool result says the images' sizes in, so what
// came back can be checked against the resolution asked (tier): which
// sizes, and when one is well under the tier, that the model drew it at
// its own. "" for no sizes.
func PixelsSaid(sizes []string, tier string) string {
	var known []string
	small := false
	for _, px := range sizes {
		if px == "" {
			continue
		}
		known = append(known, px)
		w, h, _ := strings.Cut(px, "x")
		x, _ := strconv.Atoi(w)
		y, _ := strconv.Atoi(h)
		if e := TierEdge(tier); e > 0 && max(x, y) < e*3/4 {
			small = true
		}
	}
	if len(known) == 0 {
		return ""
	}
	what := "The image is"
	if len(sizes) > 1 {
		what = "The images are"
	}
	line := fmt.Sprintf("%s %s pixels", what, strings.Join(known, ", "))
	if small {
		line += fmt.Sprintf(", under the %s asked: the model drew at the largest size it gives", tier)
	} else if tier != "" {
		line += fmt.Sprintf(" (%s asked)", tier)
	}
	return line + ".\n"
}

// AskedTier is the tier an image MCP asks a drawing at, for PixelsSaid:
// the one sent as resolution, else one given as size ("4K").
func AskedTier(tier, size string) string {
	if tier != "" {
		return tier
	}
	return TierOf(size)
}
