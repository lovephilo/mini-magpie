package gateway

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

// tierOf is s as a resolution tier, "1K", "2K" or "4K", in any case; "" for
// anything else.
func tierOf(s string) string {
	switch t := strings.ToUpper(strings.TrimSpace(s)); t {
	case "1K", "2K", "4K":
		return t
	}
	return ""
}

// isPixels is whether size is WIDTHxHEIGHT.
func isPixels(size string) bool {
	w, h, ok := strings.Cut(strings.ToLower(strings.TrimSpace(size)), "x")
	if !ok {
		return false
	}
	x, err1 := strconv.Atoi(strings.TrimSpace(w))
	y, err2 := strconv.Atoi(strings.TrimSpace(h))
	return err1 == nil && err2 == nil && x > 0 && y > 0
}

// settleTier reads a drawing's tier: resolution as given, or a tier given
// as size ("4K"; d.shape() leaves it out where the tier is sent). A
// WIDTHxHEIGHT size is the size asked, and no tier goes beside it. A
// resolution that isn't a tier (or auto) is an error.
func (d *drawing) settleTier(resolution string) error {
	resolution = strings.TrimSpace(resolution)
	t := tierOf(resolution)
	if t == "" && resolution != "" && !strings.EqualFold(resolution, "auto") {
		return fmt.Errorf("resolution is 1K, 2K or 4K (or auto for the model's own), not %q", resolution)
	}
	if st := tierOf(d.Size); st != "" && t == "" && !strings.EqualFold(resolution, "auto") {
		t = st
	}
	if isPixels(d.Size) {
		t = ""
	}
	d.Tier = t
	return nil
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
	case tierOf(arg) != "":
		return tierOf(arg), nil
	case arg != "":
		return "", fmt.Errorf("resolution is 1K, 2K or 4K (or auto for the model's own), not %q", arg)
	}
	if size = strings.TrimSpace(size); size != "" && !strings.EqualFold(size, "auto") && !strings.Contains(size, ":") {
		return "", nil
	}
	return tierOf(settings.Load().ImageResolution), nil
}

// tierEdge is the long side, in pixels, a tier names.
func tierEdge(t string) int {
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

// bareModel is a model id as its maker names it: without models/ or a
// relay's vendor/ before it, in lower case.
func bareModel(model string) string {
	m := strings.ToLower(strings.TrimSpace(model))
	if i := strings.LastIndex(m, "/"); i >= 0 {
		m = m[i+1:]
	}
	return m
}

// geminiImage is whether model is a Gemini image model (Nano Banana) that
// takes an imageSize past 1K.
func geminiImage(model string) bool {
	m := bareModel(model)
	return (strings.HasPrefix(m, "gemini-") || strings.HasPrefix(m, "nano-banana")) && takesImageSize(model)
}

// fixedSizes is whether model draws only at sizes of its own, none of
// them past 1536px: DALL·E's and GPT Image 1's (1, 1.5, mini).
func fixedSizes(model string) bool {
	m := bareModel(model)
	return strings.HasPrefix(m, "dall-e") || strings.HasPrefix(m, "gpt-image-1") || strings.HasPrefix(m, "chatgpt-image")
}

// gptImageAny is whether model is GPT Image 2 or later, which draws at any
// WIDTHxHEIGHT within its limits.
func gptImageAny(model string) bool {
	m := bareModel(model)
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

// ratioParts is a ratio "16:9" as its two sides; 1:1 for none.
func ratioParts(r string) (float64, float64) {
	a, b, ok := strings.Cut(strings.ReplaceAll(r, " ", ""), ":")
	x, err1 := strconv.ParseFloat(a, 64)
	y, err2 := strconv.ParseFloat(b, 64)
	if !ok || err1 != nil || err2 != nil || x <= 0 || y <= 0 {
		return 1, 1
	}
	return x, y
}

// tierPixels is WIDTHxHEIGHT for tier t at ratio r (1:1 for none): its long
// side the tier's, each side a multiple of 16. gpt holds it to GPT Image
// 2's limits: an edge of 3840 at most, 655,360 to 8,294,400 pixels.
func tierPixels(t, r string, gpt bool) string {
	a, b := ratioParts(r)
	edge := float64(tierEdge(t))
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

// imagesAPISize is the size an OpenAI-shaped images API is sent for d:
// d's own, or with a tier, the WIDTHxHEIGHT the tier is at d's ratio
// for a model that takes it.
func imagesAPISize(p provider.Provider, model string, d drawing) string {
	if d.Tier == "" || p.IsRemoteMagpie() {
		return d.Size
	}
	m := strings.ToLower(model)
	switch {
	case fixedSizes(model) || senseNovaDrawer(m):
		return d.shape()
	}
	r := aspectOf(d.shape())
	return tierPixels(d.Tier, r, gptImageAny(model) || drawsCodex(p))
}

// chatImageConfig is the image_config a chat model is asked to draw with:
// the ratio, and for a Gemini image model the image_size (a tier, or what
// a pixel size asks past 1K). A request that supplies neither gets no
// image_config.
func chatImageConfig(model string, d drawing) map[string]string {
	c := map[string]string{}
	if r := aspectOf(d.shape()); r != "" {
		c["aspect_ratio"] = r
	}
	t := d.Tier
	if t == "" {
		t = imageSizeOf(d.Size)
	}
	if t != "" && geminiImage(model) {
		c["image_size"] = t
	}
	if len(c) == 0 {
		return nil
	}
	return c
}

// tierRefused is whether a vendor's refusal of a drawing asked at a tier
// may be of the tier: a 400 or 422, which is asked once more at the
// model's own size.
func tierRefused(d drawing, code int, err error) bool {
	return d.Tier != "" && err != nil && (code == 400 || code == 422)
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
		if e := tierEdge(tier); e > 0 && max(x, y) < e*3/4 {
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
	return tierOf(size)
}
