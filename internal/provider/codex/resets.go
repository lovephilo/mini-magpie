package codex

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"time"
)

// ResetCredits is how many rate-limit resets an account holds and the soonest
// one of them runs out; Until is nil when none does, or when details could not
// be read (UntilUnread then).
type ResetCredits struct {
	Count       int         `json:"count"`
	Until       *time.Time  `json:"until,omitempty"`
	ByWindow    bool        `json:"byWindow,omitempty"`
	FiveHour    int         `json:"fiveHour,omitempty"`
	Weekly      int         `json:"weekly,omitempty"`
	Team        bool        `json:"team,omitempty"`
	Each        []ResetCard `json:"each,omitempty"`
	UntilUnread bool        `json:"-"`
}

// ResetCard is one reset: when it runs out (nil: never), optional window kind,
// and optional credit ID.
type ResetCard struct {
	Until  *time.Time `json:"until,omitempty"`
	Window string     `json:"window,omitempty"`
	ID     string     `json:"id,omitempty"`
}

// SortResetCards orders resets by soonest expiry first, never-expiring last.
func SortResetCards(cs []ResetCard) {
	slices.SortStableFunc(cs, func(a, b ResetCard) int {
		switch {
		case a.Until == nil && b.Until == nil:
			return 0
		case a.Until == nil:
			return 1
		case b.Until == nil:
			return -1
		}
		return a.Until.Compare(*b.Until)
	})
}

// Words formats the reset count in English.
func (r ResetCredits) Words() string {
	n := func(c int, unit string) string {
		if c == 1 {
			return "1 " + unit
		}
		return fmt.Sprintf("%d %ss", c, unit)
	}
	if !r.ByWindow {
		return n(r.Count, "reset")
	}
	var out []string
	if r.FiveHour > 0 {
		out = append(out, n(r.FiveHour, "five-hour reset"))
	}
	if r.Weekly > 0 {
		out = append(out, n(r.Weekly, "weekly reset"))
	}
	if len(out) == 0 {
		return ""
	}
	s := out[0]
	for _, part := range out[1:] {
		s += " · " + part
	}
	return s
}

// ResetDetailsTimeout bounds best-effort lookup of reset expiry timestamps.
var ResetDetailsTimeout = 4 * time.Second

type resetDetailsWaitKey struct{}

// WithResetDetailsWait overrides ResetDetailsTimeout for calls using ctx.
func WithResetDetailsWait(ctx context.Context, d time.Duration) context.Context {
	return context.WithValue(ctx, resetDetailsWaitKey{}, d)
}

// ResetsWire models the /wham/rate-limit-reset-credits response payload.
type ResetsWire struct {
	AvailableCount int                `json:"available_count"`
	Credits        []ResetsWireCredit `json:"credits"`
}

// ResetsWireCredit is one entry in ResetsWire.Credits.
type ResetsWireCredit struct {
	ID        string  `json:"id"`
	ResetType string  `json:"reset_type"`
	Status    string  `json:"status"`
	GrantedAt string  `json:"granted_at"`
	ExpiresAt *string `json:"expires_at"`
}

// First returns the available credit ID expiring soonest (never-expiring last).
func (w ResetsWire) First() (id string, at *time.Time) {
	for _, c := range w.Credits {
		if c.Status != "available" || c.ID == "" {
			continue
		}
		var t *time.Time
		if c.ExpiresAt != nil {
			if p, err := time.Parse(time.RFC3339, *c.ExpiresAt); err == nil {
				t = &p
			}
		}
		if id == "" || t != nil && (at == nil || t.Before(*at)) {
			id, at = c.ID, t
		}
	}
	return id, at
}

// Held reports whether credit is still available in w.
func (w ResetsWire) Held(credit string) bool {
	return slices.ContainsFunc(w.Credits, func(c ResetsWireCredit) bool {
		return c.ID == credit && c.Status == "available"
	})
}

// Soonest returns the soonest expiry time across available credits, or nil.
func (w ResetsWire) Soonest() *time.Time {
	_, at := w.First()
	return at
}

// Each returns all available credits sorted soonest-first.
func (w ResetsWire) Each() []ResetCard {
	var out []ResetCard
	for _, c := range w.Credits {
		if c.Status != "available" || c.ID == "" {
			continue
		}
		r := ResetCard{ID: c.ID}
		if c.ExpiresAt != nil {
			if p, err := time.Parse(time.RFC3339, *c.ExpiresAt); err == nil {
				r.Until = &p
			}
		}
		out = append(out, r)
	}
	SortResetCards(out)
	return out
}

// FetchResets builds ResetCredits for count using fetchJSON to query
// base+"/wham/rate-limit-reset-credits" best-effort within the wait deadline.
func FetchResets(ctx context.Context, base string, count int, fetchJSON func(ctx context.Context, url string, dst any) error) *ResetCredits {
	if count <= 0 {
		return nil
	}
	out := &ResetCredits{Count: count}
	wait := ResetDetailsTimeout
	if d, ok := ctx.Value(resetDetailsWaitKey{}).(time.Duration); ok {
		wait = d
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	var w ResetsWire
	if err := fetchJSON(ctx, base+"/wham/rate-limit-reset-credits", &w); err != nil {
		out.UntilUnread = true
	} else {
		out.Until = w.Soonest()
		if each := w.Each(); len(each) == count {
			out.Each = each
		}
	}
	return out
}

// ResetOutcome describes the server response after consuming a reset credit.
type ResetOutcome struct {
	Code    string `json:"code"`
	Windows int    `json:"windows"`
}

// Text renders the outcome in English.
func (o ResetOutcome) Text() string {
	switch o.Code {
	case "reset":
		if o.Windows == 1 {
			return "1 window started again"
		}
		return fmt.Sprintf("%d windows started again", o.Windows)
	case "nothing_to_reset":
		return "nothing to reset — no window has been used, and the reset is kept"
	case "no_credit":
		return "no reset left on the account"
	case "already_redeemed", "already_used":
		return "that reset was already used"
	}
	return o.Code
}

// ConsumeReset posts a reset credit consumption request using client and headers.
func ConsumeReset(ctx context.Context, base, token string, headers map[string]string, credit, id string, client *http.Client) (ResetOutcome, error) {
	var out ResetOutcome
	body, _ := json.Marshal(map[string]string{"credit_id": credit, "redeem_request_id": id})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/wham/rate-limit-reset-credits/consume", bytes.NewReader(body))
	if err != nil {
		return out, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	res, err := client.Do(req)
	if err != nil {
		return out, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return out, fmt.Errorf("Codex reset: %s", http.StatusText(res.StatusCode))
	}
	var wire struct {
		Code         string `json:"code"`
		WindowsReset int    `json:"windows_reset"`
	}
	if err := json.Unmarshal(b, &wire); err != nil || wire.Code == "" {
		return out, errors.New("Codex reset: an answer that says nothing")
	}
	return ResetOutcome{Code: wire.Code, Windows: wire.WindowsReset}, nil
}

// NewRedeemID generates a random UUIDv4 idempotency key for ConsumeReset.
func NewRedeemID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
