package codex

// Why a ChatGPT account's usage read failed, in words the account's row
// can say (hmy on Discord: five ChatGPT accounts in use, each saying only
// "Allowance unavailable"). The read's error used to be Go's: the bare
// status text ("Forbidden", "Unauthorized"), a JSON decode error, or a
// transport error naming the URL. The GUI read none of them, so the card
// said nothing it could act on, and why was in a tooltip at best.
//
// The words keep what the old ones were matched for: the status text
// (passing in quota_last.go, keeping the last reading over a 429 or a
// 5xx), a transport error's own words ("timeout", "connection refused"),
// and the vendor's answer itself (codexExpired, codexRevoked), which
// errors.As still finds through Unwrap.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// StatusError is satisfied by upstream HTTP status errors carrying status and body.
type StatusError interface {
	error
	HTTPStatus() int
	HTTPBody() []byte
}

// UsageFailed is a failed /wham/usage read: err as it was, and the
// words it is said in.
type UsageFailed struct {
	err   error
	words string
}

func (e *UsageFailed) Error() string { return e.words }
func (e *UsageFailed) Unwrap() error { return e.err }

// UsageWords is err, a failed /wham/usage read, with words that say
// why. A read held back (errNotAsked) is left as it is.
func UsageWords(err, errNotAsked error) error {
	if err == nil || (errNotAsked != nil && (errors.Is(err, errNotAsked) || strings.Contains(err.Error(), errNotAsked.Error()))) {
		return err
	}
	var se StatusError
	var ue *url.Error
	var syn *json.SyntaxError
	var te *json.UnmarshalTypeError
	switch {
	case errors.As(err, &se):
		return &UsageFailed{err, StatusWords(se.HTTPStatus(), se.HTTPBody())}
	case errors.As(err, &ue):
		return &UsageFailed{err, "couldn't reach chatgpt.com for the usage read: " + ue.Err.Error()}
	case errors.As(err, &syn), errors.As(err, &te):
		return &UsageFailed{err, "ChatGPT's usage reply isn't one magpie reads: " + err.Error()}
	}
	return err
}

// StatusWords says what a non-2xx /wham/usage answer was.
func StatusWords(code int, body []byte) string {
	status := strings.TrimSpace(fmt.Sprintf("HTTP %d %s", code, http.StatusText(code)))
	if CloudflareChallenge(body) {
		// Cloudflare's "Just a moment..." page, sent in place of the
		// backend's answer to a client it wants a browser check of
		return "ChatGPT's Cloudflare check turned the usage read away (" + status + "): chatgpt.com wants a browser check from this network; a proxy or VPN address is the usual cause"
	}
	said := Said(body)
	if said != "" {
		said = ": " + said
	}
	return "ChatGPT answered the usage read with " + status + said
}

// CloudflareChallenge says body is Cloudflare's challenge page rather
// than anything the backend wrote.
func CloudflareChallenge(body []byte) bool {
	b := bytes.ToLower(body)
	return bytes.Contains(b, []byte("<html")) && (bytes.Contains(b, []byte("just a moment")) ||
		bytes.Contains(b, []byte("challenge-platform")) || bytes.Contains(b, []byte("cf_chl")) ||
		bytes.Contains(b, []byte("cf-chl")) || bytes.Contains(b, []byte("attention required")))
}

// Said is the backend's own words in an error body.
func Said(body []byte) string {
	var v struct {
		Detail json.RawMessage `json:"detail"`
		Error  json.RawMessage `json:"error"`
	}
	if json.Unmarshal(body, &v) != nil {
		return ""
	}
	said := ""
	for _, raw := range []json.RawMessage{v.Detail, v.Error} {
		if len(raw) == 0 || said != "" {
			continue
		}
		var s string
		if json.Unmarshal(raw, &s) == nil {
			said = s
			continue
		}
		var o struct {
			Message string `json:"message"`
			Code    string `json:"code"`
		}
		if json.Unmarshal(raw, &o) == nil {
			said = o.Message
			if said == "" {
				said = o.Code
			}
		}
	}
	said = strings.Join(strings.Fields(said), " ")
	if r := []rune(said); len(r) > 200 {
		said = string(r[:199]) + "…"
	}
	return said
}
