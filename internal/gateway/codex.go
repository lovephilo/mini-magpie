package gateway

import (
	"context"
	"net/http"
	"time"

	"github.com/lovephilo/mini-magpie/internal/gateway/codex"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Package-internal bridge to internal/gateway/codex preserving gateway's
// Codex compaction guard, rate-limit / image-limit tracking, large-body
// drop framing, tool-name reverse mapping, usage-limit reply passthrough,
// turn-state routing, and WebSocket transport helpers.
type (
	compactFails   = codex.CompactFails
	codexLimitsTap = codex.LimitsTap
	codexSocket    = codex.Socket
	spawnChoice    = codex.SpawnChoice
)

const (
	compactFailsMost      = codex.CompactFailsMost
	codexLearnAgain       = codex.LearnAgain
	codexDropBody         = codex.DropBody
	codexResetSaid        = codex.ResetSaid
	codexSocketBeta       = codex.SocketBeta
	spawnMore             = codex.SpawnMore
	spawnMost             = codex.SpawnMost
	spawnCatalog          = codex.SpawnCatalog
	tierField             = codex.TierField
	movedCodexSuggestions = codex.MovedSuggestions
)

func newCodexSocket(next http.RoundTripper) codexSocket {
	return codex.Socket{
		Next:       next,
		BodyLimit:  defaultBodyLimit,
		DecodeBody: decodedBody,
		Accounting: codex.SocketAccounting{
			ToSocket:     toSocket,
			ToHTTP:       toHTTP,
			SentOnSocket: sentOnSocket,
			WroteSocket:  wroteSocket,
		},
	}
}

func compactKey(body []byte) string               { return codex.CompactKey(body) }
func wantsWhole(ctx context.Context) bool         { return codex.WantsWhole(ctx) }
func asksCompaction(ctx context.Context) bool     { return codex.AsksCompaction(ctx) }
func inCompaction(ctx context.Context) bool       { return codex.InCompaction(ctx) }
func askCompaction(r *http.Request) *http.Request { return codex.AskCompaction(r) }
func askAsSent(r *http.Request) *http.Request     { return codex.AskAsSent(r) }
func askWhole(r *http.Request) *http.Request      { return codex.AskWhole(r) }

func imageLimitName(name string) bool { return codex.ImageLimitName(name) }
func codexImageHeaderLimit(h http.Header, now time.Time) (provider.CodexLimit, bool) {
	return codex.ImageHeaderLimit(h, now)
}
func heardCodexImage(p provider.Provider, h http.Header) { codex.HeardImage(p, h) }
func imageHeardOf(agent, user string, now time.Time) (provider.CodexLimit, bool) {
	return codex.ImageHeardOf(agent, user, now)
}

func heardCodexLimits(p provider.Provider, res *http.Response) { codex.HeardLimits(p, res) }
func heardCodexCredits(p provider.Provider, h http.Header)     { codex.HeardCredits(p, h) }
func codexHeaderCredits(h http.Header) (on, ok bool)           { return codex.HeaderCredits(h) }
func codexEventCredits(data []byte) (on, ok bool)              { return codex.EventCredits(data) }
func noteCodexAnswered(agent, user string, now time.Time)      { codex.NoteAnswered(agent, user, now) }
func codexAnsweredLately(agent, user string, now time.Time) bool {
	return codex.AnsweredLately(agent, user, now)
}
func codexHeaderLimits(h http.Header, now time.Time) []provider.CodexLimit {
	return codex.HeaderLimits(h, now)
}
func codexEventLimits(data []byte, now time.Time) []provider.CodexLimit {
	return codex.EventLimits(data, now)
}

func codexDropped(res *http.Response, size int) *http.Response { return codex.Dropped(res, size) }
func edgeMayDrop(status, size int) bool                        { return codex.EdgeMayDrop(status, size) }
func edgeSaidDrop(status int, head []byte) bool                { return codex.EdgeSaidDrop(status, head) }
func codexReset(status int, body []byte) bool                  { return codex.Reset(status, body) }

func codexNamesBack(tools []Tool) map[string]string { return codex.NamesBack(tools) }
func codexRenamedIn(body []byte) map[string]string  { return codex.RenamedIn(body) }

func codexOutRefusal(p provider.Provider, proto provider.Protocol, status int, b []byte) bool {
	return codex.OutRefusal(p, proto, status, b)
}
func writeCodexOut(w http.ResponseWriter, h http.Header, status int, msg string, b []byte) int {
	return codex.WriteOut(w, h, status, msg, b, writeVendorError)
}

func codexTurnAccount(p provider.Provider, signed http.Header) string {
	return codex.TurnAccount(p, signed)
}
func codexTurnOf(in http.Header, body []byte) string {
	m := requestSessionMetadata(in, body)
	return codex.TurnKey(m.Thread, m.Turn)
}
func heardCodexTurnState(acct, turn string, res *http.Response) {
	codex.HeardTurnState(acct, turn, res)
}
func codexTurnStateOf(in http.Header, acct, turn string) string {
	return codex.TurnStateOf(in, acct, turn)
}

func withoutClientMetadata(body []byte, key string) []byte {
	return codex.WithoutClientMetadata(body, key)
}
func codexKeepDrain()               { codex.KeepDrain() }
func codexKeptCount() int           { return codex.KeptCount() }
func codexShunned(host string) bool { return codex.Shunned(host) }
func hopHeader(k string) bool       { return codex.HopHeader(k) }

func setNoteCodexLimits(fn func(agent, user string, ls []provider.CodexLimit)) func() {
	return codex.SetNoteLimits(fn)
}
func setNoteCodexCredits(fn func(agent, user string, on bool)) func() {
	return codex.SetNoteCredits(fn)
}
func resetCodexImageHeard()                   { codex.ResetImageHeard() }
func resetCodexAnswered() func()              { return codex.ResetAnswered() }
func setCodexSocketOff(off bool)              { codex.SetSocketOff(off) }
func resetCodexSocketState()                  { codex.ResetSocketState() }
func setCodexKeepIdle(d time.Duration) func() { return codex.SetKeepIdle(d) }

func spawnAgentModels(r *http.Request, body []byte, lead string, codexPath bool) []byte {
	return codex.SpawnAgentModels(body, lead, codexPath, func(shown []provider.Entry, off func(string) bool) []provider.Entry {
		return keyListed(r, shown, off)
	})
}
func spawnChoices(r *http.Request, lead string, codexPath bool) []spawnChoice {
	return codex.SpawnChoices(lead, codexPath, func(shown []provider.Entry, off func(string) bool) []provider.Entry {
		return keyListed(r, shown, off)
	})
}

func codexTiered(r *http.Request, body []byte, model string) []byte {
	return codex.Tiered(fromCodex(r.Header) || agentOf(r) == "codex", body, model)
}
func keyTiered(r *http.Request, body []byte, model string) []byte {
	return codex.KeyTiered(r, body, model)
}
func fastTier(body []byte) []byte                     { return codex.FastTier(body) }
func withServiceTier(body []byte, tier string) []byte { return codex.WithServiceTier(body, tier) }

func codexSignInToken() (string, string, error) { return codex.SignInToken() }
func codexOwnOffMagpie(r *http.Request, body []byte, model string) (*http.Request, string) {
	isCodex := fromCodex(r.Header) || agentOf(r) == "codex"
	kind := requestCallKind(r.Header, requestSessionMetadata(r.Header, body))
	_, keyHeld := keyHolds(r)
	_, accHeld := accountHolds(r)
	return codex.OwnOffMagpie(r, body, model, CodexPath, isCodex, kind, keyHeld || accHeld)
}
func codexOwnModel(model string) bool { return codex.OwnModel(model) }
func codexSideSet(kind string) bool   { return codex.SideSet(kind) }

func codexSuggestionsTo(r *http.Request, agent, kind, asked string) string {
	return codex.SuggestionsTo(agent == "codex" || fromCodex(r.Header), kind, asked, func(to string) string {
		return compactRefused(r, to)
	})
}
func withSuggestionsAsked(r *http.Request, asked string) *http.Request {
	return codex.WithSuggestionsAsked(r, asked)
}
func suggestionsAskedOf(r *http.Request) string { return codex.SuggestionsAskedOf(r) }

func codexCompactTo(r *http.Request, asked string, native bool, nativeOf func(string) bool) string {
	return codex.CompactTo(asked, native, nativeOf, func(to string) string {
		return compactRefused(r, to)
	})
}

// compactRefused says why a compaction can't be put on to, a model or
// routing group: disabled, not served by that exact id, or not the
// gateway key's to use; "" when it can.
func compactRefused(r *http.Request, to string) string {
	if _, off := idOff(to); off {
		return "it is disabled in magpie"
	}
	if w := provider.Unserved(to); w != "" {
		return w
	}
	if who, held := keyHolds(r); held || withGatewayKey(r) {
		g, ms, isGroup := provider.FindGroup(to)
		p, model, ok := provider.Resolve(to)
		if isGroup && !groupGiven(r, who, held, g, ms) || held && !isGroup && (!ok || !modelAllowed(who, p, model)) {
			return "the gateway key may not use it"
		}
	}
	return ""
}
