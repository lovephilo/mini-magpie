package protocol

import (
	"slices"
	"strings"

	"github.com/tidwall/gjson"

	"github.com/lovephilo/mini-magpie/internal/gateway/wirejson"
	"github.com/lovephilo/mini-magpie/internal/lazyre"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Claude Code's auto mode checks each action with a classifier (#250).
// Behind a gateway, its first requests ask the API to do it: the
// dangerous-tool-use beta and a `safeguards` field, answered by
// `safeguard_results` in the reply: a whole reply's own, a stream's in its
// message_delta's delta. Anthropic's own API (and a relay in front of it)
// gets them as they were sent, relayed or built (buildAnthropic), and the
// results come back as it gave them, on a stream made of a whole reply too
// (anthropicWholeEvents). Any other model neither sees them nor answers
// them (serverReview), and magpie says nothing on the API's behalf.
//
// What Claude Code does with a reply that has no results is Anthropic's
// choice. Up to 2.1.316, with its flag (tengu_bright_dragonfly) off, it
// classified locally for the rest of the session, naming the gateway in a
// notice; with it on, every action the check would have judged asked for
// approval ("Auto mode can't check actions in this session … your
// requests go through 127.0.0.1:3425, which doesn't pass it through",
// chenxiang0010 on Discord). 2.1.322 reads the flag as on wherever it
// can't read flags or send telemetry (WJe in its bundle:
// DISABLE_TELEMETRY, CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC,
// DO_NOT_TRACK, CLAUDE_CODE_DISABLE_FEATURE_FLAGS, DISABLE_GROWTHBOOK),
// unless CLAUDE_CODE_AUTO_MODE_SERVER is "0". So a user who turned
// Claude Code's telemetry off, on magpie's Agents page or in their shell,
// had every action refused on a model whose route drops the results, a
// Claude model on a relay as well as DeepSeek (JoyYoung2Lucky on X).
// With "0", Claude Code asks for no review and runs its local classifier
// from the start, which magpie serves on any model.
//
// So the agent's wiring writes CLAUDE_CODE_AUTO_MODE_SERVER=0 in Claude
// Code's settings unless every model Claude Code can reach through magpie
// is one whose results surely come back (AutoModeAnswered: Anthropic's own
// API, or the Claude subscription, whose bridge hands the review to Claude
// Code's own binary). A relay may pass the field through or drop it, and
// /model can take a session from a reviewed model to one that isn't, so
// either turns the review off; Claude Code's environment, the shell's
// included, can't be read from here to tell whether it would fall back.
//
// Locally, the classifier is a request of its own on the session's model:
// the transcript in <transcript> blocks, a system prompt asking for
// <block>yes</block> or <block>no</block>, thinking turned off, and for its
// first stage 64 tokens to answer in (stopping at </block>). A model that
// reasons whatever it is told spends those 64 tokens reasoning and answers
// nothing, which Claude Code reads as no verdict and blocks the action.

// serverReviewBeta begins the beta Claude Code asks the review by
// (dangerous-tool-use-2026-09-03).
const serverReviewBeta = "dangerous-tool-use-"

// IsServerReviewBeta reports whether b is Claude Code's auto-mode server review beta.
func IsServerReviewBeta(b string) bool { return strings.HasPrefix(b, serverReviewBeta) }

// ServerReview fits auto mode's review to what a request to an Anthropic
// endpoint reaches: the betas asked, fitted to p (Betas), and the body.
// Only Claude reviews actions, so a body naming another vendor's model
// (DeepSeek's, Kimi's, behind their Anthropic APIs) goes without the beta
// and the safeguards: a vendor that checks the fields it is sent turns the
// whole request away over them. If the provider refuses the review beta,
// the retry drops its safeguards too.
func ServerReview(u UnfitTracker, p provider.Provider, asked []string, body []byte) ([]string, []byte) {
	model := gjson.GetBytes(body, "model").String()
	claude := model == "" || AutoModeReviewed(p, model)
	if !claude {
		asked = slices.DeleteFunc(slices.Clone(asked), IsServerReviewBeta)
	}
	betas := Betas(u, p, asked)
	if !claude || slices.ContainsFunc(asked, IsServerReviewBeta) && !slices.ContainsFunc(betas, IsServerReviewBeta) {
		if gjson.GetBytes(body, "safeguards").Exists() {
			body = wirejson.WithoutFields(body, "safeguards")
		}
	}
	return betas, body
}

// AutoModeReviewed reports whether a request to Anthropic's Messages API
// can carry Claude Code's safeguards for a Claude model.
func AutoModeReviewed(p provider.Provider, model string) bool {
	if provider.HostOf(p.Base(provider.Anthropic)) == "api.anthropic.com" {
		return true
	}
	return p.Account == nil && AnthropicModel.MatchString(model)
}

// AutoModeReviewable reports whether Claude Code, asking for model at p
// through magpie, can have its actions reviewed: AutoModeReviewed, on a
// route that reaches the Messages API. A Claude model p serves only on
// Chat or Responses (a relay with no Anthropic endpoint, or one the user
// set to be asked on another API) is asked translated, and a translation
// carries neither the safeguards nor their results (nexnull on Discord).
// The agent's wiring asks this before a request is made; serverReview,
// on the Messages route already, asks AutoModeReviewed.
func AutoModeReviewable(p provider.Provider, model string) bool {
	if !AutoModeReviewed(p, model) {
		return false
	}
	if p.Base(provider.Anthropic) == "" {
		return false
	}
	apis := p.APIs(model)
	return apis == nil || slices.Contains(apis, provider.Anthropic)
}

// AutoModeAnswered reports whether Anthropic's API returns the review.
func AutoModeAnswered(p provider.Provider, model string) bool {
	return AutoModeReviewable(p, model) && provider.HostOf(p.Base(provider.Anthropic)) == "api.anthropic.com"
}

// AutoModeClassifier reports whether req is Claude Code's auto mode
// classifier asking about an action.
func AutoModeClassifier(req *Request) bool {
	if len(req.Tools) > 0 || !strings.Contains(req.System, "<block>") && !strings.Contains(req.System, "<severity>") {
		return false
	}
	for _, m := range req.Messages {
		if m.Role != "user" {
			continue
		}
		for _, p := range m.Parts {
			if p.Kind == Text && strings.HasPrefix(strings.TrimSpace(p.Text), "<transcript>") {
				return true
			}
		}
	}
	return false
}

// HasReply reports whether msgs hold a reply: without one, a request is
// a one-off ask however many user messages it comes in.
func HasReply(msgs []Message) bool {
	for _, m := range msgs {
		if m.Role == "assistant" {
			return true
		}
	}
	return false
}

// FitAutoModeClassifier asks a model that isn't Claude, for Claude Code's
// auto mode classifier, to reason least — none when it can go without, its
// lowest level otherwise — with room for that reasoning and the verdict.
// A model whose levels aren't known (one on a relay the user added, under
// the relay's own name for it) is asked for none too, as magpie's own ask
// (OwnEffort): left to the vendor, a model that reasons did so at its
// default over the whole policy and transcript, and Claude Code, which
// waits 60 seconds an attempt for the verdict (2.1.310), closed the
// request first (CyberCaius on Discord: every classifier request 499 on
// a new-api relay's gpt6.1-sol). One that turns none away is asked at
// low, and one that takes no effort at all without it (forwardTranslated).
func FitAutoModeClassifier(p provider.Provider, model string, req *Request) {
	if AnthropicModel.MatchString(model) || !AutoModeClassifier(req) {
		return
	}
	if req.MaxTokens > 0 && req.MaxTokens < ClassifierRoom {
		req.MaxTokens += ClassifierRoom
	}
	if req.Effort == "" {
		if levels := p.Efforts(model); len(levels) > 0 {
			req.Effort = FitEffort("none", levels)
		} else {
			req.Effort, req.OwnEffort = "none", true
		}
	}
}

// OwnEffortField is the effort magpie added (OwnEffort), remembered in
// unfit for a model whose upstream turned the field away.
func OwnEffortField(model string) string { return "own effort\x00" + model }

var (
	// effortFieldUnknown is an upstream that doesn't know the effort's
	// field: OpenAI's "Unrecognized request argument supplied:
	// reasoning_effort", a validator's "Extra inputs are not permitted"
	effortFieldUnknown = lazyre.New(`(?i)(?:unrecogni[sz]ed|unknown|unsupported|unexpected|extra)\s+(?:request\s+)?(?:argument|parameter|field|property|name|key)s?(?:\s+supplied)?\W{0,4}reasoning(?:[._]effort)?\b|\breasoning(?:[._]effort)?['"\x60]?\W{0,4}(?:extra inputs are not permitted|is not (?:supported|allowed|permitted)|unsupported)`)
)

// OwnEffortRefused reads a 400 to the effort magpie added (OwnEffort) as
// turned away, and whether it was the level sent (value) rather than the
// field. effortNamed reports whether body explicitly refused the sent level.
// Anything else is the request's own fault and reaches the client.
func OwnEffortRefused(status int, body []byte, sent string, effortNamed func([]byte, string) bool) (refused, value bool) {
	if !BadRequest(status) || sent == "" {
		return false, false
	}
	named := effortNamed != nil && effortNamed(body, sent)
	if !named && !effortFieldUnknown.Match(body) {
		return false, false
	}
	low := strings.ToLower(string(body))
	for _, q := range []string{"'", `"`, "`", `\"`} {
		if strings.Contains(low, q+sent+q) {
			return true, true
		}
	}
	return true, false
}

// AutoModeClassifierBody is FitAutoModeClassifier for a request relayed to
// an Anthropic endpoint as it was sent: a model that isn't Claude gets the
// room to reason in. The rest of the body is left alone.
func AutoModeClassifierBody(model string, body []byte) []byte {
	if AnthropicModel.MatchString(model) || !AutoModeClassifierAsk(body) {
		return body
	}
	asked := gjson.GetBytes(body, "max_tokens").Int()
	if asked <= 0 || asked >= ClassifierRoom {
		return body
	}
	return wirejson.WithFields(body, map[string]any{"max_tokens": asked + ClassifierRoom})
}

// AutoModeClassifierAsk reports whether body, a Messages API request, is
// Claude Code's auto mode classifier asking about an action. The bytes
// are looked at before the body is parsed: every request passes here.
func AutoModeClassifierAsk(body []byte) bool {
	if !wirejson.BodyHas(body, "<transcript>") || !wirejson.BodyHas(body, "<block>") && !wirejson.BodyHas(body, "<severity>") {
		return false
	}
	req, err := ParseAnthropic(body)
	return err == nil && AutoModeClassifier(req)
}
