package gateway

import (
	"encoding/json"
	"image"

	"github.com/lovephilo/mini-magpie/internal/gateway/media"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Package-internal bridge to internal/gateway/media preserving concise call
// sites in gateway while new subpackages import internal/gateway/media directly.
type (
	imageAt     = media.ImageAt
	imageLimits = media.ImageLimits
	fitEntry    = media.FitEntry
)

const (
	imageOmitted       = media.ImageOmitted
	imageRef           = media.ImageRef
	webpRefused        = media.WebPRefused
	codexImageMaxBytes = media.CodexImageMaxBytes
	fitBudget          = media.FitBudget
	fittedBudget       = media.FittedBudgetDefault
	fittedIdle         = media.FittedIdle
)

var zhipuImageRefusal = media.ZhipuImageRefusal

func stdBase64(s string) (string, bool) { return media.StdBase64(s) }
func mayHoldOddBase64(body []byte) bool { return media.MayHoldOddBase64(body) }
func stdBase64Body(proto provider.Protocol, b []byte) []byte {
	return media.StdBase64Body(proto, b)
}

func takesOriginalDetail(p provider.Provider) bool { return media.TakesOriginalDetail(p) }
func originalAsHigh(body []byte) []byte            { return media.OriginalAsHigh(body) }

func mayHoldWebP(body []byte) bool                        { return media.MayHoldWebP(body) }
func webpAsJPEG(proto provider.Protocol, b []byte) []byte { return media.WebPAsJPEG(proto, b) }

func mayHoldHEIC(body []byte) bool                        { return media.MayHoldHEIC(body) }
func heicAsJPEG(proto provider.Protocol, b []byte) []byte { return media.HEICAsJPEG(proto, b) }
func isHEIC(b []byte) bool                                { return media.IsHEIC(b) }

func textOnlyBody(proto provider.Protocol, body []byte) ([]byte, bool) {
	return media.TextOnlyBody(proto, body)
}
func hasImage(proto provider.Protocol, body []byte) bool { return media.HasImage(proto, body) }
func hasUnportableCurrentImage(body []byte) bool         { return media.HasUnportableCurrentImage(body) }
func walkImages(proto provider.Protocol, body []byte, swap func(imageAt) (json.RawMessage, error)) ([]byte, error) {
	return media.WalkImages(proto, body, swap)
}
func textBlock(proto provider.Protocol, text string) json.RawMessage {
	return media.TextBlock(proto, text)
}

func keptImageOf(ref string) (string, bool)    { return media.KeptImageOf(ref) }
func leanImages(body []byte, keep bool) []byte { return media.LeanImages(body, keep) }

func codexImagesFit(p provider.Provider, to provider.Protocol, body []byte) []byte {
	return media.CodexImagesFit(p, to, body)
}
func codexImageRefit(b64 string, l imageLimits) fitEntry { return media.CodexImageRefit(b64, l) }
func imageHolds(cfg image.Config, format string) (int, bool) {
	return media.ImageHolds(cfg, format)
}
func fitHolds(url string) int                    { return media.FitHolds(url) }
func fitInHand(holds []int, budget int) [][2]int { return media.FitInHand(holds, budget) }
