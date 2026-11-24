package media

import (
	"bytes"
	"container/list"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tidwall/gjson"

	"github.com/lovephilo/mini-magpie/internal/gateway/wirejson"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Codex's own client sizes every inline image it sends to ChatGPT before
// sending it (openai/codex, codex-rs/utils/image and
// core/src/image_preparation.rs): one larger than its limits is scaled
// down with a triangle filter and written again in its own format — PNG
// as PNG, JPEG as JPEG at quality 85 — and a GIF as PNG; one that fits
// goes as it came. Another agent signed in to the same ChatGPT account
// through magpie sends its screenshots whole, and ChatGPT dropped
// ylorn's (Discord, v0.1.1179) once one took a turn past about 1 MiB.
// CodexImagesFit does what Codex's client does, for a Codex account only.
//
// The limits are Codex's: detail auto, high or none fits 2048 px a side
// and 2500 patches of 32 px; "original" 6000 px and 10000 patches. Codex
// refuses "low" itself, and it is left as sent. WebP, which Go's standard
// library doesn't decode, is left as sent too.
func CodexImagesFit(p provider.Provider, to provider.Protocol, body []byte) []byte {
	if p.Account == nil || p.Account.Agent != "codex" || to != provider.Responses || !wirejson.BodyHas(body, `input_image`) {
		return body
	}
	// One walk of the body: each input item, and the parts of the items
	// with an image in them, read where they sit. Looking each part up
	// again by its path from the top read the body from its start for
	// every image: in a Computer Use turn of 160 screenshots, gigabytes of
	// JSON read for one request (fflake33, Discord).
	var jobs []fitJob
	wirejson.GetIn(body, "input").ForEach(func(_, item gjson.Result) bool {
		if !strings.Contains(item.Raw, "input_image") {
			return true
		}
		item.ForEach(func(key, parts gjson.Result) bool {
			if key.Str != "content" && key.Str != "output" || !parts.IsArray() {
				return true
			}
			parts.ForEach(func(_, part gjson.Result) bool {
				// the part's members read once, not once for each
				var kind, detail, url gjson.Result
				part.ForEach(func(k, v gjson.Result) bool {
					// the first of a key given twice, as Get reads it
					switch {
					case k.Str == "type" && !kind.Exists():
						kind = v
					case k.Str == "detail" && !detail.Exists():
						detail = v
					case k.Str == "image_url" && !url.Exists():
						url = v
					}
					return true
				})
				if kind.String() != "input_image" {
					return true
				}
				end := url.Index + len(url.Raw)
				if url.Type != gjson.String || url.Index <= 0 || end > len(body) || string(body[url.Index:end]) != url.Raw || !strings.HasPrefix(url.Str, "data:") {
					return true
				}
				if limits, ok := codexImageLimits(detail.String()); ok {
					jobs = append(jobs, fitJob{at: url.Index, end: end, url: url.Str, l: limits})
				}
				return true
			})
			return true
		})
		return true
	})
	if len(jobs) == 0 {
		return body
	}
	fitAll(jobs)
	slices.SortFunc(jobs, func(a, b fitJob) int { return a.at - b.at })
	// the rest of the request goes byte for byte as it came, for the
	// prompt cache
	var out bytes.Buffer
	last, swapped := 0, false
	for _, j := range jobs {
		if !j.changed || j.at < last {
			continue
		}
		if !swapped {
			out.Grow(len(body))
			swapped = true
		}
		out.Write(body[last:j.at])
		out.WriteByte('"')
		out.WriteString(j.with)
		out.WriteByte('"')
		last = j.end
	}
	if !swapped {
		return body
	}
	out.Write(body[last:])
	return out.Bytes()
}

// fitJob is one image of a request: where its data URL's JSON string
// sits, the URL, the limits it is fitted to, and what it is sent as.
type fitJob struct {
	at, end int
	url     string
	l       ImageLimits
	key     [32]byte
	with    string
	changed bool
}

// fitWorkers is how many images of a request are made again at once:
// each holds a decoded screenshot and its resize, near 100 MB for a
// Retina one.
const fitWorkers = 4

// FitBudget is how many bytes of decoded image one request may hold at
// once, across fitWorkers of them. fitWorkers alone bounds nothing: four
// images made side by side, each up to what one image may hold, is 4
// times CodexImageMaxBytes, and a request that asks for that much is a
// process the system kills (yg6888 on Discord: a few agents at once put
// the heap past 300 MB with 1.5 MB bodies). A request's images are made in
// batches that fit here together, so the second batch waits for the first.
const FitBudget = 512 << 20

// fitAll fits each job's image: as it was kept (fitted), or else made
// again, the images not kept made side by side.
func fitAll(jobs []fitJob) {
	fitted.letGo()
	var todo []int
	for i := range jobs {
		j := &jobs[i]
		comma := strings.IndexByte(j.url, ',')
		if comma < 0 || !strings.HasSuffix(j.url[:comma], ";base64") {
			continue
		}
		j.key = fitKey(j.url, j.l)
		if e, ok := fitted.get(j.key); ok {
			j.with, j.changed = e.URL(), e.Data != nil
			continue
		}
		todo = append(todo, i)
	}
	if len(todo) == 0 {
		return
	}
	// the same screenshot twice in a request is made once
	made := map[[32]byte]*FitEntry{}
	var order []int
	for _, i := range todo {
		if _, ok := made[jobs[i].key]; !ok {
			made[jobs[i].key] = &FitEntry{}
			order = append(order, i)
		}
	}
	// what each will hold once made, from its header, so that the batches
	// below hold no more than FitBudget between them
	holds := make([]int, len(order))
	for n, i := range order {
		holds[n] = FitHolds(jobs[i].url)
	}
	for _, b := range FitInHand(holds, FitBudget) {
		fitBatch(jobs, order[b[0]:b[1]], made)
	}
	for _, i := range order {
		fitted.put(jobs[i].key, *made[jobs[i].key])
	}
	for _, i := range todo {
		e := made[jobs[i].key]
		jobs[i].with, jobs[i].changed = e.URL(), e.Data != nil
	}
}

// FitInHand splits what is to be made into the batches made one after
// another: no batch holds more than budget once its images are made,
// except one image that holds more than the budget by itself, which is
// made alone and turned away by CodexImageRefit. Each batch is a pair of
// where it starts and where it ends in holds.
func FitInHand(holds []int, budget int) [][2]int {
	var out [][2]int
	for at := 0; at < len(holds); {
		room, end := budget, at
		for ; end < len(holds); end++ {
			if holds[end] > room {
				break
			}
			room -= holds[end]
		}
		if end == at {
			end++
		}
		out = append(out, [2]int{at, end})
		at = end
	}
	return out
}

// fitBatch makes the images of a batch, fitWorkers of them at once.
func fitBatch(jobs []fitJob, batch []int, made map[[32]byte]*FitEntry) {
	next := make(chan int)
	var wg sync.WaitGroup
	for range min(fitWorkers, runtime.GOMAXPROCS(0), len(batch)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				j := jobs[i]
				*made[j.key] = CodexImageRefit(j.url[strings.IndexByte(j.url, ',')+1:], j.l)
			}
		}()
	}
	for _, i := range batch {
		next <- i
	}
	close(next)
	wg.Wait()
}

type ImageLimits struct{ Side, Patches int }

// codexPatch is the patch a Responses model reads an image in.
const codexPatch = 32

func codexImageLimits(detail string) (ImageLimits, bool) {
	switch detail {
	case "", "auto", "high":
		return ImageLimits{2048, 2500}, true
	case "original":
		return ImageLimits{6000, 10000}, true
	}
	return ImageLimits{}, false
}

func (l ImageLimits) fit(w, h int) bool {
	pw, ph := (w+codexPatch-1)/codexPatch, (h+codexPatch-1)/codexPatch
	return w <= l.Side && h <= l.Side && pw*ph <= l.Patches
}

// Size is the size Codex's prompt_image_output_dimensions_for_limits
// gives an image of w by h: as it is when it fits; scaled to the longest
// side allowed; and then, if it still has too many patches, scaled by
// area with the patch grid rounded down.
func (l ImageLimits) Size(w, h int) (int, int) {
	w, h = max(w, 1), max(h, 1)
	if l.fit(w, h) {
		return w, h
	}
	scale := math.Min(float64(l.Side)/float64(max(w, h)), 1)
	w = max(int(math.Round(float64(w)*scale)), 1)
	h = max(int(math.Round(float64(h)*scale)), 1)
	if l.fit(w, h) {
		return w, h
	}
	fw, fh := float64(w), float64(h)
	scale = math.Sqrt(codexPatch * codexPatch * float64(l.Patches) / fw / fh)
	pw, ph := fw*scale/codexPatch, fh*scale/codexPatch
	scale *= math.Min(math.Floor(pw)/pw, math.Floor(ph)/ph)
	return max(int(math.Floor(fw*scale)), 1), max(int(math.Floor(fh*scale)), 1)
}

// CodexImageMaxBytes is what one image may hold once decoded, its pixels
// and the bytes they came in: past it the image goes as it came.
//
// It used to be 80<<20 pixels, which is not what a decode holds. A header
// of a few bytes says what size an image is and the decoder allocates what
// it says before it reads a pixel, so 65 bytes declaring 8000x8000 at 16
// bits a channel held 512 MB, and four of them in one request held 1.8 GB
// (measured with runtime.MemStats). The bits a channel costs are the
// format's, and ImageHolds reads them from the header.
const CodexImageMaxBytes = 320 << 20

// holdsMost is the most ImageHolds tells: one past the budget, so that a
// declared size no int holds still counts as too large.
const holdsMost = CodexImageMaxBytes + 1

// ImageHolds is what decoding an image of this header config holds: its
// pixels in the image its format makes of them. That's the format's own
// check above, so that the bytes a request holds follow the size it
// declares and the bits each channel costs, not the pixels alone.
func ImageHolds(cfg image.Config, format string) (int, bool) {
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return 0, false
	}
	// 4 bytes a pixel for RGBA, which anything with colour or alpha is
	// decoded into; 1 for grey; 2 for grey with 16 bits a channel and 8
	// for colour with 16, as image/png's readImagePass allocates them.
	bytesPerPixel := 4
	switch {
	case cfg.ColorModel == color.GrayModel:
		bytesPerPixel = 1
	case format == "png" && cfg.ColorModel == color.Gray16Model:
		bytesPerPixel = 2
	case format == "png" && (cfg.ColorModel == color.RGBA64Model || cfg.ColorModel == color.NRGBA64Model):
		bytesPerPixel = 8
	}
	pixels := int64(cfg.Width) * int64(cfg.Height)
	if pixels <= 0 || pixels*int64(bytesPerPixel) > holdsMost {
		return holdsMost, true
	}
	return int(pixels) * bytesPerPixel, true
}

// FitHolds is what making an image of url will hold, from its header
// alone, so that nothing is decoded to find out: its pixels and the bytes
// they came in, as CodexImageRefit counts them. The header is read from
// the base64 as a stream, as far as the format needs, so a JPEG whose
// frame header sits behind a large EXIF segment is still counted; an
// image whose header can't be read at all isn't made either.
func FitHolds(url string) int {
	comma := strings.IndexByte(url, ',')
	if comma < 0 || !strings.HasSuffix(url[:comma], ";base64") {
		return 0
	}
	b64 := url[comma+1:]
	if len(b64) > CodexImageMaxBytes {
		return 0 // CodexImageRefit turns it away before decoding
	}
	cfg, format, err := image.DecodeConfig(base64.NewDecoder(base64.StdEncoding, strings.NewReader(b64)))
	if err != nil {
		return 0
	}
	holds, ok := ImageHolds(cfg, format)
	if !ok {
		return 0
	}
	return min(base64.StdEncoding.DecodedLen(len(b64))+holds, holdsMost)
}

// FitEntry is what an image is sent as: Data in Mime, or, with no Data,
// the image as it came.
type FitEntry struct {
	Mime string
	Data []byte
}

// URL is the entry's data URL, or "" for the image as it came.
func (e FitEntry) URL() string {
	if e.Data == nil {
		return ""
	}
	return "data:" + e.Mime + ";base64," + base64.StdEncoding.EncodeToString(e.Data)
}

// fitKey names an image's data URL fitted to l.
func fitKey(url string, l ImageLimits) [32]byte {
	h := sha256.New()
	var n [16]byte
	binary.LittleEndian.PutUint64(n[:8], uint64(l.Side))
	binary.LittleEndian.PutUint64(n[8:], uint64(l.Patches))
	h.Write(n[:])
	io.WriteString(h, url)
	var k [32]byte
	h.Sum(k[:0])
	return k
}

// FittedBudgetDefault is how many bytes of fitted images are kept by default,
// and FittedIdle how long one is kept unsent. fittedMost bounds the entries,
// as most images go as they came and hold no bytes.
const (
	FittedBudgetDefault = 256 << 20
	FittedIdle          = time.Hour
	fittedMost          = 8192
)

// fitted holds what CodexImageRefit made of the images a conversation
// sends again on every turn, so that a past screenshot is decoded, resized
// and encoded once, not on each turn. It is bounded by the bytes it holds
// (budget), dropping the least recently used first, and drops what
// no request has sent for FittedIdle. The 64-entry map it replaces was
// cleared when full, so past 64 screenshots every turn made each of them
// again (fflake33, Discord).
//
// A request looks up all its images before it keeps any it made, so a
// conversation larger than the budget still finds the images kept since
// its last turn, rather than dropping each just before it is sent again.
var fitted = &fitCache{m: map[[32]byte]*list.Element{}, budget: FittedBudgetDefault}

type fitCache struct {
	sync.Mutex
	m      map[[32]byte]*list.Element
	order  list.List // of *fitItem, the most recently used first
	bytes  int
	budget int
}

type fitItem struct {
	key  [32]byte
	e    FitEntry
	used time.Time
}

// ResetFittedForTest replaces the fitted-image cache contents with an empty
// cache bounded by budget and returns a restore closure.
func ResetFittedForTest(budget int) func() {
	fitted.Lock()
	prevM := fitted.m
	prevOrder := fitted.order
	prevBytes := fitted.bytes
	prevBudget := fitted.budget
	fitted.m = map[[32]byte]*list.Element{}
	fitted.order = list.List{}
	fitted.bytes = 0
	fitted.budget = budget
	fitted.Unlock()
	return func() {
		fitted.Lock()
		fitted.m = prevM
		fitted.order = prevOrder
		fitted.bytes = prevBytes
		fitted.budget = prevBudget
		fitted.Unlock()
	}
}

// FittedStats returns the current cached entry count, total bytes, and active budget.
func FittedStats() (entries, bytes, budget int) {
	fitted.Lock()
	defer fitted.Unlock()
	return len(fitted.m), fitted.bytes, fitted.budget
}

// AgeFittedForTest backdates all cached fitted-image entries by age.
func AgeFittedForTest(age time.Duration) {
	fitted.Lock()
	defer fitted.Unlock()
	t := time.Now().Add(-age)
	for el := fitted.order.Front(); el != nil; el = el.Next() {
		el.Value.(*fitItem).used = t
	}
}

// LetGoFitted drops cached fitted images that have gone unsent for FittedIdle.
func LetGoFitted() { fitted.letGo() }

// RefitsCount returns the cumulative count of images decoded and re-encoded.
func RefitsCount() int64 { return refits.Load() }

// letGo drops what has gone unsent for FittedIdle.
func (c *fitCache) letGo() {
	c.Lock()
	defer c.Unlock()
	now := time.Now()
	for back := c.order.Back(); back != nil && now.Sub(back.Value.(*fitItem).used) > FittedIdle; back = c.order.Back() {
		c.drop(back)
	}
}

func (c *fitCache) get(k [32]byte) (FitEntry, bool) {
	c.Lock()
	defer c.Unlock()
	el, ok := c.m[k]
	if !ok {
		return FitEntry{}, false
	}
	it := el.Value.(*fitItem)
	it.used = time.Now()
	c.order.MoveToFront(el)
	return it.e, true
}

func (c *fitCache) put(k [32]byte, e FitEntry) {
	c.Lock()
	defer c.Unlock()
	if _, ok := c.m[k]; ok || len(e.Data) > c.budget {
		return
	}
	for c.bytes+len(e.Data) > c.budget || len(c.m) >= fittedMost {
		c.drop(c.order.Back())
	}
	c.m[k] = c.order.PushFront(&fitItem{key: k, e: e, used: time.Now()})
	c.bytes += len(e.Data)
}

func (c *fitCache) drop(el *list.Element) {
	it := c.order.Remove(el).(*fitItem)
	delete(c.m, it.key)
	c.bytes -= len(it.e.Data)
}

// refits counts the images CodexImageRefit decodes and writes again.
var refits atomic.Int64

// CodexImageRefit is an image's base64 resized and written again, or an
// entry with no Data when it goes as it came.
func CodexImageRefit(b64 string, l ImageLimits) FitEntry {
	if len(b64) > CodexImageMaxBytes {
		return FitEntry{} // more than it may hold before it is decoded
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return FitEntry{}
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return FitEntry{}
	}
	// what the pixels and the bytes they came in will hold together, so
	// that a header of a few bytes can't ask for a gigabyte
	holds, ok := ImageHolds(cfg, format)
	if !ok || len(raw)+holds > CodexImageMaxBytes {
		return FitEntry{}
	}
	w, h := l.Size(cfg.Width, cfg.Height)
	if w == cfg.Width && h == cfg.Height && format != "gif" {
		return FitEntry{}
	}
	refits.Add(1)
	var src image.Image
	switch format {
	case "png":
		src, err = png.Decode(bytes.NewReader(raw))
	case "jpeg":
		src, err = jpeg.Decode(bytes.NewReader(raw))
	case "gif":
		src, err = gif.Decode(bytes.NewReader(raw))
	default:
		return FitEntry{}
	}
	if err != nil {
		return FitEntry{}
	}
	if w != cfg.Width || h != cfg.Height {
		src = TriangleResize(src, w, h)
	}
	var out bytes.Buffer
	mime := "image/png"
	if format == "jpeg" {
		mime = "image/jpeg"
		err = jpeg.Encode(&out, src, &jpeg.Options{Quality: 85})
	} else {
		err = png.Encode(&out, src)
	}
	if err != nil {
		return FitEntry{}
	}
	return FitEntry{Mime: mime, Data: out.Bytes()}
}

// TriangleResize scales src to w by h with a triangle (linear) filter
// widened by the scale when shrinking, as the image crate's
// FilterType::Triangle does, one axis and then the other.
func TriangleResize(src image.Image, w, h int) *image.RGBA {
	b := src.Bounds()
	rgba, ok := src.(*image.RGBA)
	if !ok || rgba.Rect.Min != (image.Point{}) {
		rgba = image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(rgba, rgba.Rect, src, b.Min, draw.Src)
	}
	sw, sh := b.Dx(), b.Dy()
	// across: sw×sh → w×sh
	mid := make([]float32, w*sh*4)
	for x, k := range triangleWeights(sw, w) {
		for y := 0; y < sh; y++ {
			row := rgba.Pix[y*rgba.Stride:]
			var r, g, bl, a float32
			for i, wt := range k.w {
				p := row[(k.from+i)*4:]
				r += wt * float32(p[0])
				g += wt * float32(p[1])
				bl += wt * float32(p[2])
				a += wt * float32(p[3])
			}
			o := (y*w + x) * 4
			mid[o], mid[o+1], mid[o+2], mid[o+3] = r, g, bl, a
		}
	}
	// down: w×sh → w×h
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y, k := range triangleWeights(sh, h) {
		for x := 0; x < w; x++ {
			var c [4]float32
			for i, wt := range k.w {
				o := ((k.from+i)*w + x) * 4
				c[0] += wt * mid[o]
				c[1] += wt * mid[o+1]
				c[2] += wt * mid[o+2]
				c[3] += wt * mid[o+3]
			}
			o := y*dst.Stride + x*4
			for ch := range c {
				dst.Pix[o+ch] = uint8(min(max(math.Round(float64(c[ch])), 0), 255))
			}
			// premultiplied: no channel past its alpha
			for ch := 0; ch < 3; ch++ {
				dst.Pix[o+ch] = min(dst.Pix[o+ch], dst.Pix[o+3])
			}
		}
	}
	return dst
}

type tap struct {
	from int
	w    []float32
}

// triangleWeights are, for each of n outputs along an axis of src
// pixels, the source pixels it reads from and their weights.
func triangleWeights(src, n int) []tap {
	ratio := float64(src) / float64(n)
	scale := math.Max(ratio, 1)
	support := scale // the triangle's own support is 1
	taps := make([]tap, n)
	for i := range taps {
		center := (float64(i) + 0.5) * ratio
		from := max(int(math.Floor(center-support)), 0)
		to := min(int(math.Ceil(center+support)), src)
		var ws []float32
		var sum float64
		for j := from; j < to; j++ {
			wt := math.Max(1-math.Abs((float64(j)+0.5-center)/scale), 0)
			ws = append(ws, float32(wt))
			sum += wt
		}
		if sum == 0 {
			j := min(max(int(center), 0), src-1)
			taps[i] = tap{j, []float32{1}}
			continue
		}
		for k := range ws {
			ws[k] = float32(float64(ws[k]) / sum)
		}
		taps[i] = tap{from, ws}
	}
	return taps
}
