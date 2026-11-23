package gateway

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/lazyre"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

// A model's cap on the images of one request.
//
// The refused request is sent again with its oldest images each replaced
// by a short text, as many as bring it to the cap, and the account's
// later requests to that model are fitted the same way before they are
// sent (forwardOnce). The latest user message is kept whole; when its own
// images are over the cap, nothing is left out and the refusal goes on.
//
// Other vendors hold a request to a cap of their own and say so in their
// own words (#6849): 100milionseek "At most 8 images per request
// (MAX_IMAGES)." and Coarena "A request may carry at most 8 images.", the
// vendor's name first. Those are learned the same way, by provider and
// model, whatever id the user gave the provider: the words name the
// vendor. A cap the user sets on a provider (Provider.MaxImages, for all
// its models or for one) needs no refusal to know, and is fitted before
// the first request is sent; a refusal naming a smaller one still lowers
// it, since a request over it can't be served.
//
// A request under the cap, and one to a provider with none set or
// learned, goes as it came.

// imageCapWords are error messages that name the maximum image count.
var imageCapWords = []*lazyre.RE{
	lazyre.New(`100milionseek: At most (\d+) images per request \(MAX_IMAGES\)`),
	lazyre.New(`Coarena: A request may carry at most (\d+) images\.`),
}

// imageOverCap stands where an image over the cap was left out. It goes
// to the vendor, so it names neither magpie nor the vendor.
const imageOverCap = "[An earlier image was omitted here to keep this request within the model's image limit.]"

// learnedImageCap reads a positive image limit from an upstream refusal.
func learnedImageCap(b []byte) int {
	words := string(wordsOf(b))
	for _, re := range imageCapWords {
		if m := re.FindStringSubmatch(words); m != nil {
			if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
				return n
			}
		}
	}
	return 0
}

// under is whether a cap is kept under a key that starts with prefix.
func (c *bodyCaps) under(prefix string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.m {
		if strings.HasPrefix(k, prefix) {
			return true
		}
	}
	return false
}

// imageCapKey is where the cap of p's model is kept.
func imageCapKey(p provider.Provider, body []byte) string {
	return p.ID + "\x00" + modelOf(body)
}

// userImageCap is the cap the user set on p for the model body asks
// for, 0 for none. The body names the vendor's id for it, and the user
// set it by the id magpie lists it under, which a model's own upstream
// name (SetModelID) can tell apart.
func userImageCap(p provider.Provider, body []byte) int {
	if len(p.MaxImages) == 0 {
		return 0
	}
	model := modelOf(body)
	if n := p.MaxImages[model]; n > 0 {
		return n
	}
	wires := settings.Shared().Wires()
	for id, n := range p.MaxImages {
		if id != "*" && n > 0 && provider.UpstreamNameIn(wires, p.ID, id) == model {
			return n
		}
	}
	return p.MaxImages["*"]
}

// imageCap is the most images one request to p may carry: the smaller of
// the user's own MaxImages and the cap a refusal taught that model, 0
// for neither.
func (s *Server) imageCap(p provider.Provider, body []byte) int {
	if len(p.MaxImages) == 0 && !s.imageCaps.under(p.ID+"\x00") {
		// most requests: nothing read of the body
		return 0
	}
	own, learned := userImageCap(p, body), s.imageCaps.of(imageCapKey(p, body))
	if own > 0 && (learned <= 0 || own < learned) {
		return own
	}
	return learned
}

// withinImageCap is body as it goes to p: its oldest images left out down
// to the cap p's model takes, when one is known and body is over it.
func (s *Server) withinImageCap(p provider.Provider, to provider.Protocol, path string, body []byte) []byte {
	if countsTokens(path) {
		return body
	}
	n := s.imageCap(p, body)
	if n <= 0 {
		return body
	}
	out, left, ok := withoutImagesOver(to, body, n)
	if ok && left > 0 {
		log.Printf("%s: the request has more images than the %d %s takes; the %d oldest left out", p.Name, n, modelOf(body), left)
		return out
	}
	return body
}

// withoutImagesOver is body with its oldest history images replaced by
// imageOverCap, as many as bring it to most images; the rest of it byte
// for byte as it came. ok is false, and body as it came, when leaving
// every earlier one out doesn't bring it there.
func withoutImagesOver(to provider.Protocol, body []byte, most int) (out []byte, left int, ok bool) {
	over := len(bodyImages(to, body, 0, true, imageOverCap)) - most
	if over <= 0 {
		return body, 0, true
	}
	imgs := bodyImages(to, body, 0, false, imageOverCap)
	if len(imgs) < over {
		return body, 0, false
	}
	var b bytes.Buffer
	b.Grow(len(body))
	last := 0
	for _, im := range imgs[:over] {
		b.Write(body[last:im.at])
		b.WriteString(im.with)
		last = im.end
	}
	b.Write(body[last:])
	return b.Bytes(), over, true
}

// refitImageCap is forward's answer to res, a refusal of body for too
// many images that names the cap (imageCapWords): the cap learned, and
// the request sent again with its oldest images left out, when that
// brings it under the cap it was sent at.
func (s *Server) refitImageCap(ctx context.Context, p provider.Provider, to provider.Protocol, path string, body []byte, in http.Header, res *http.Response) (*http.Response, error) {
	if res.StatusCode != http.StatusBadRequest || countsTokens(path) {
		return res, nil
	}
	b := peekError(res)
	n := learnedImageCap(b)
	if n <= 0 {
		return res, nil
	}
	was := s.imageCap(p, body)
	s.imageCaps.learn(imageCapKey(p, body), n)
	if n = s.imageCap(p, body); n == was {
		// sent fitted to it already: the refusal is about the latest
		// message's own images, and asking again changes nothing
		return res, nil
	}
	if _, left, ok := withoutImagesOver(to, body, n); !ok || left == 0 {
		return res, nil
	}
	log.Printf("%s refused a request to %s for its images (HTTP %d: %s); asking again with no more than %d", p.Name, modelOf(body), res.StatusCode, provider.APIError(b, ""), n)
	res.Body.Close()
	// forwardOnce fits it to the cap just learned
	return s.forwardOnce(ctx, p, to, path, body, in)
}
