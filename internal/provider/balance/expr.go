package balance

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lovephilo/mini-magpie/internal/edit"
	"github.com/lovephilo/mini-magpie/internal/lazyre"
	"github.com/lovephilo/mini-magpie/internal/steady"
)

// Common relay balance query paths and default field expressions.
// new-api's /api/usage/token tells a key what is left on it and is asked with
// the key alone; /api/user/self tells the account's quota ($1 per 500000) to
// the account's access token with the user's id in New-Api-User.
const (
	NewAPIKeyUsage  = "/api/usage/token"
	NewAPIUserSelf  = "/api/user/self"
	NewAPIQuotaPath = "$data.quota / 500000"
	NewAPIKeyPath   = "$data.total_available / 500000"
	// CreditGrants is OpenAI's legacy credit query:
	// {"total_granted":…,"total_used":…,"total_available":…} in dollars.
	CreditGrants = "/dashboard/billing/credit_grants"
	// Sub2APIProfile is a sub2api panel's account profile, told to its login JWT.
	Sub2APIProfile = "/api/v1/user/profile"
	// Sub2APIKeyUsage is a sub2api panel's usage query for a key, which tells
	// what is left on it (remaining, USD) without a login.
	Sub2APIKeyUsage = "/v1/usage"

	SplitGranted = "Granted"
	SplitTopUp   = "Topped up"

	// ErrUndetected is shown on a relay looked at with neither probe telling a
	// balance.
	ErrUndetected = "no balance query found at this address: give its Balance URL in the provider's settings"
)

// ErrNoBalance signals that no balance source was found for a provider.
var ErrNoBalance = errors.New("no balance in the reply")

// tokenQueries are the account queries that only a balance token can ask,
// each paired with the same panel's key query and default account field.
var tokenQueries = []struct{ account, key, field string }{
	{Sub2APIProfile, Sub2APIKeyUsage, "$data.balance"},
	{NewAPIUserSelf, NewAPIKeyUsage, NewAPIQuotaPath},
}

// balanceKeyNames matches placeholder names for an API key in a Balance URL
// or header value: {key}, {apiKey}, {api_key}, {API_KEY}, {token}, {{key}},
// ${API_KEY}.
var balanceKeyNames = lazyre.New(`(?i)\$?\{\{?\s*(?:key|api[_-]?key|token)\s*\}?\}`)

// Part is one amount of a balance field, for a card to show each of several on
// a line of its own, its label apart from its figure: Percent is its share,
// 0 to 100, when it was asked as one ("%" after it), for a meter.
type Part struct {
	Label   string   `json:"label,omitempty"`
	Text    string   `json:"text"`
	Percent *float64 `json:"percent,omitempty"`
	// Error is why the amount couldn't be read, its Text then "—".
	Error string `json:"error,omitempty"`
	// Expires is when the part counts no more, for a balance typed with credit
	// that expires; the GUI says in how many days, its Label then empty.
	Expires *time.Time `json:"expires,omitempty"`
}

func writeFileAtomic(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	target, err := edit.Target(path)
	if err != nil {
		return err
	}
	return steady.WriteFile(target, b, 0o600)
}

// URLPath returns a balance URL's path without a trailing slash.
func URLPath(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return strings.TrimRight(u.Path, "/")
}

// DefaultPathForURL returns the default balance field expression for a known
// relay query URL when field is empty, or field unchanged otherwise.
func DefaultPathForURL(rawURL, field string) string {
	if strings.TrimSpace(field) != "" {
		return field
	}
	switch path := URLPath(rawURL); {
	case path == NewAPIUserSelf:
		return NewAPIQuotaPath
	case path == NewAPIKeyUsage:
		return NewAPIKeyPath
	case path == Sub2APIProfile:
		return "$data.balance"
	case path == Sub2APIKeyUsage:
		return "$remaining"
	case strings.HasSuffix(path, CreditGrants):
		return "$total_available"
	}
	return field
}

// RewriteTokenQuery rewrites an account-level balance URL to the same panel's
// key-level query when no balance token (nor custom Authorization/Cookie
// header) is configured. It also clears BalanceToken when it is just the API
// key itself pasted into the token box.
func RewriteTokenQuery(rawURL, field, token, key string, headers map[string]string) (outURL, outField, outToken string) {
	outURL, outField, outToken = rawURL, field, token
	t := strings.TrimSpace(outToken)
	if len(t) > 7 && strings.EqualFold(t[:7], "bearer ") {
		t = strings.TrimSpace(t[7:])
	}
	if t != "" && t == strings.TrimSpace(key) {
		outToken = ""
	}
	if outURL == "" || strings.TrimSpace(outToken) != "" {
		return outURL, outField, outToken
	}
	for k, v := range headers {
		if strings.TrimSpace(v) != "" && (strings.EqualFold(k, "Authorization") || strings.EqualFold(k, "Cookie")) {
			return outURL, outField, outToken
		}
	}
	u, err := url.Parse(strings.TrimSpace(outURL))
	if err != nil || u.Host == "" {
		return outURL, outField, outToken
	}
	path := strings.TrimRight(u.Path, "/")
	for _, q := range tokenQueries {
		base, ok := strings.CutSuffix(path, q.account)
		if !ok {
			continue
		}
		u.Path, u.RawPath, u.RawQuery, u.Fragment = base+q.key, "", "", ""
		outURL = u.String()
		if strings.TrimSpace(outField) == q.field {
			outField = ""
		}
		return outURL, outField, outToken
	}
	return outURL, outField, outToken
}

// ErrKeyUsageWithToken describes pairing a balance token with new-api's key
// usage query, naming the account query in its place.
func ErrKeyUsageWithToken(raw string) error {
	self := NewAPIUserSelf
	if u, err := url.Parse(strings.TrimSpace(raw)); err == nil && u.Host != "" {
		self = u.Scheme + "://" + u.Host + NewAPIUserSelf
	}
	return errKeyQueryWithToken(raw, self, NewAPIQuotaPath, "access token")
}

// ErrSub2APIKeyUsageWithToken describes pairing a login token with sub2api's
// key usage query, naming the profile query in its place.
func ErrSub2APIKeyUsageWithToken(raw string) error {
	profile := Sub2APIProfile
	if u, err := url.Parse(strings.TrimSpace(raw)); err == nil && u.Host != "" {
		profile = u.Scheme + "://" + u.Host + Sub2APIProfile
	}
	return errKeyQueryWithToken(raw, profile, "$data.balance", "login token")
}

func errKeyQueryWithToken(raw, accountURL, accountField, token string) error {
	return fmt.Errorf("the Balance URL %s takes the API key, not the %s: set it to %s (Balance field %s) for the account's balance, or remove the token for the key's own", raw, token, accountURL, accountField)
}

// Refusal extracts the error message from a {"success":false,"message":…}
// new-api refusal payload.
func Refusal(b []byte) (string, bool) {
	var r struct {
		Success *bool  `json:"success"`
		Message string `json:"message"`
	}
	if json.Unmarshal(b, &r) != nil || r.Success == nil || *r.Success || strings.TrimSpace(r.Message) == "" {
		return "", false
	}
	return strings.TrimSpace(r.Message), true
}

// NewAPIUserHint prepends actionable guidance when a new-api refusal mentions
// the New-Api-User header.
func NewAPIUserHint(msg string) string {
	if !strings.Contains(strings.ToLower(msg), "new-api-user") {
		return msg
	}
	return "fill in your user ID (shown in the site's personal settings) under this provider's Account balance, beside its access token; the relay said: " + msg
}

// MethodOf validates and normalizes a BalanceMethod (default GET; accepts GET
// or POST).
func MethodOf(m string) (string, error) {
	switch strings.ToUpper(strings.TrimSpace(m)) {
	case "", http.MethodGet:
		return http.MethodGet, nil
	case http.MethodPost:
		return http.MethodPost, nil
	}
	return "", fmt.Errorf("the balance method %q is neither GET nor POST", m)
}

// WithKey substitutes key placeholder tokens in s, URL-escaping when inURL.
func WithKey(s, key string, inURL bool) string {
	if inURL {
		key = url.QueryEscape(key)
	}
	return balanceKeyNames.ReplaceAllLiteralString(s, key)
}

// Authorization formats a balance token for the Authorization header: a JWT
// gets a Bearer prefix, while explicit schemes and raw new-api access tokens
// pass through unchanged.
func Authorization(token string) string {
	if strings.Contains(token, " ") {
		return token
	}
	if strings.HasPrefix(token, "eyJ") && strings.Count(token, ".") == 2 {
		return "Bearer " + token
	}
	return token
}

// IsUnrestricted reports whether a sub2api key usage payload reports
// mode == "unrestricted" (account-wide balance).
func IsUnrestricted(body []byte) bool {
	var r struct {
		Mode string `json:"mode"`
	}
	return json.Unmarshal(body, &r) == nil && r.Mode == "unrestricted"
}

// Money formats an amount with its currency sign prefix: "¥12.34".
func Money(sign string, v float64) string {
	return sign + strconv.FormatFloat(v, 'f', 2, 64)
}

// Number reads an amount given as a JSON number or numeric string.
func Number(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	}
	return 0, false
}

// SplitWords renders a balance split on one line in English for TUI/CLI:
// "granted ¥10.00 · topped up ¥100.00".
func SplitWords(split []Part) string {
	out := make([]string, 0, len(split))
	for _, p := range split {
		if p.Expires != nil {
			out = append(out, p.Text+" until "+p.Expires.Add(-time.Second).Format("Jan 2"))
			continue
		}
		out = append(out, strings.ToLower(p.Label)+" "+p.Text)
	}
	return strings.Join(out, " · ")
}

// JoinParts joins balance parts on one line: "5h 0% · week 3.4% · $70.00".
func JoinParts(parts []Part) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p.Label != "" {
			out = append(out, p.Label+" "+p.Text)
		} else {
			out = append(out, p.Text)
		}
	}
	return strings.Join(out, " · ")
}

// CardParts returns parts when a card should display separate rows/meters
// (multiple parts or a single percentage meter), or nil for a single plain
// figure.
func CardParts(parts []Part) []Part {
	if len(parts) > 1 || len(parts) == 1 && parts[0].Percent != nil {
		return parts
	}
	return nil
}

// ReadPath evaluates a balance path/expression against JSON body b and returns
// the joined display string.
func ReadPath(b []byte, path string) (string, error) {
	parts, err := ReadParts(b, path)
	if err != nil {
		return "", err
	}
	return JoinParts(parts), nil
}

// ReadParts evaluates a semicolon-separated list of labeled balance
// expressions against JSON body b.
func ReadParts(b []byte, path string) ([]Part, error) {
	if !strings.Contains(path, ";") && !strings.Contains(path, ":") {
		v, pct, err := readBalanceOne(b, path)
		if err != nil {
			return nil, err
		}
		return []Part{{Text: v, Percent: pct}}, nil
	}
	var out []Part
	var first error
	read := false
	for part := range strings.SplitSeq(path, ";") {
		if strings.TrimSpace(part) == "" {
			continue
		}
		label, expr, ok := strings.Cut(part, ":")
		if !ok {
			label, expr = "", part
		}
		label = strings.TrimSpace(label)
		v, pct, err := readBalanceOne(b, expr)
		if err != nil {
			if label != "" {
				err = fmt.Errorf("%s: %w", label, err)
			}
			if first == nil {
				first = err
			}
			out = append(out, Part{Label: label, Text: "—", Error: err.Error()})
			continue
		}
		read = true
		out = append(out, Part{Label: label, Text: v, Percent: pct})
	}
	if len(out) == 0 {
		return nil, errors.New("no balance path: where in the reply the amount is, e.g. data.balance")
	}
	if !read {
		return nil, first
	}
	return out, nil
}

func readBalanceOne(b []byte, path string) (string, *float64, error) {
	path = strings.TrimSpace(path)
	sign := ""
	for _, s := range []string{"$", "¥", "€", "£"} {
		if rest, ok := strings.CutPrefix(path, s); ok {
			sign, path = s, strings.TrimSpace(rest)
			break
		}
	}
	percent := false
	if rest, ok := strings.CutSuffix(path, "%"); ok {
		percent, path = true, strings.TrimSpace(rest)
	}
	if path == "" {
		return "", nil, errors.New("no balance path: where in the reply the amount is, e.g. data.balance")
	}
	var reply any
	if err := json.Unmarshal(b, &reply); err != nil {
		return "", nil, errors.New("the reply is not JSON")
	}
	e := &balanceExpr{src: path, reply: reply}
	if e.lone() {
		v, err := e.at(path)
		if err != nil {
			return "", nil, err
		}
		if n, ok := Number(v); ok {
			return balanceAmount(sign, n, percent), balanceShare(n, percent), nil
		}
		if s, ok := v.(string); ok && s != "" && !percent {
			return sign + s, nil, nil
		}
		return "", nil, fmt.Errorf("%q in the reply is not an amount", path)
	}
	n, err := e.number()
	if err != nil {
		return "", nil, err
	}
	if math.IsInf(n, 0) || math.IsNaN(n) {
		return "", nil, fmt.Errorf("the balance path divides by nothing")
	}
	return balanceAmount(sign, n, percent), balanceShare(n, percent), nil
}

func balanceShare(n float64, percent bool) *float64 {
	if !percent {
		return nil
	}
	p := n * 100
	return &p
}

func balanceAmount(sign string, n float64, percent bool) string {
	if percent {
		return sign + strings.TrimSuffix(strconv.FormatFloat(n*100, 'f', 1, 64), ".0") + "%"
	}
	return Money(sign, n)
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

// balanceExpr reads a balance path's arithmetic expression over JSON paths,
// wildcards ("*"), filters ("[status=active]"), and aggregations (sum, count,
// max, min).
type balanceExpr struct {
	src   string
	i     int
	reply any
}

type balanceVal struct {
	n     float64
	ns    []float64
	many  bool
	items []any
}

var balanceFuncs = map[string]func([]float64) (float64, error){
	"sum": func(ns []float64) (float64, error) {
		s := 0.0
		for _, n := range ns {
			if !math.IsNaN(n) {
				s += n
			}
		}
		return s, nil
	},
	"count": func(ns []float64) (float64, error) {
		c := 0.0
		for _, n := range ns {
			if !math.IsNaN(n) {
				c++
			}
		}
		return c, nil
	},
	"max": func(ns []float64) (float64, error) { return balanceExtreme(ns, "max", 1) },
	"min": func(ns []float64) (float64, error) { return balanceExtreme(ns, "min", -1) },
}

func balanceExtreme(ns []float64, name string, sign float64) (float64, error) {
	best, found := 0.0, false
	for _, n := range ns {
		if !math.IsNaN(n) && (!found || (n-best)*sign > 0) {
			best, found = n, true
		}
	}
	if !found {
		return 0, fmt.Errorf("%s() of the balance path has nothing to take it of", name)
	}
	return best, nil
}

func (e *balanceExpr) space() {
	for e.i < len(e.src) && e.src[e.i] == ' ' {
		e.i++
	}
}

func (e *balanceExpr) lone() bool {
	return !strings.ContainsAny(e.src, "+-*/() [") && e.src != "" && !isDigit(e.src[0])
}

func (e *balanceExpr) number() (float64, error) {
	v, err := e.sum()
	if err == nil && e.i < len(e.src) {
		err = fmt.Errorf("the balance path has %q it can't read", e.src[e.i:])
	}
	if err == nil && v.many {
		err = errors.New("the balance path has several values where one is wanted: put them in sum(), max(), min() or count()")
	}
	return v.n, err
}

func (e *balanceExpr) sum() (balanceVal, error) {
	v, err := e.product()
	for err == nil {
		e.space()
		if e.i >= len(e.src) || (e.src[e.i] != '+' && e.src[e.i] != '-') {
			break
		}
		op := e.src[e.i]
		e.i++
		var w balanceVal
		if w, err = e.product(); err == nil {
			v, err = balanceOp(v, w, op)
		}
	}
	return v, err
}

func (e *balanceExpr) product() (balanceVal, error) {
	v, err := e.unary()
	for err == nil {
		e.space()
		if e.i >= len(e.src) || (e.src[e.i] != '*' && e.src[e.i] != '/') {
			break
		}
		op := e.src[e.i]
		e.i++
		var w balanceVal
		if w, err = e.unary(); err == nil {
			v, err = balanceOp(v, w, op)
		}
	}
	return v, err
}

func balanceOp(v, w balanceVal, op byte) (balanceVal, error) {
	one := func(a, b float64) float64 {
		switch op {
		case '+':
			return a + b
		case '-':
			return a - b
		case '*':
			return a * b
		}
		if b == 0 {
			return math.NaN()
		}
		return a / b
	}
	if !v.many && !w.many {
		if op == '/' && w.n == 0 {
			return v, errors.New("the balance path divides by 0")
		}
		return balanceVal{n: one(v.n, w.n)}, nil
	}
	if v.many && w.many && len(v.ns) != len(w.ns) {
		return v, fmt.Errorf("the balance path puts %d values with %d", len(v.ns), len(w.ns))
	}
	size := max(len(v.ns), len(w.ns))
	out := make([]float64, size)
	for i := range out {
		a, b := v.n, w.n
		if v.many {
			a = v.ns[i]
		}
		if w.many {
			b = w.ns[i]
		}
		out[i] = one(a, b)
	}
	return balanceVal{ns: out, many: true}, nil
}

func (e *balanceExpr) unary() (balanceVal, error) {
	e.space()
	if e.i >= len(e.src) {
		return balanceVal{}, errors.New("the balance path ends where a number or a path should be")
	}
	switch c := e.src[e.i]; {
	case c == '-':
		e.i++
		v, err := e.unary()
		if err != nil {
			return v, err
		}
		return balanceOp(balanceVal{n: 0}, v, '-')
	case c == '(':
		e.i++
		return e.closed(e.sum())
	case isDigit(c) || c == '.':
		j := e.i
		for j < len(e.src) && (isDigit(e.src[j]) || e.src[j] == '.') {
			j++
		}
		n, err := strconv.ParseFloat(e.src[e.i:j], 64)
		if err != nil {
			return balanceVal{}, fmt.Errorf("the balance path has %q, not a number", e.src[e.i:j])
		}
		e.i = j
		return balanceVal{n: n}, nil
	}
	j := e.i
	for j < len(e.src) {
		c := e.src[j]
		if c == '[' {
			k := strings.IndexByte(e.src[j:], ']')
			if k < 0 {
				return balanceVal{}, errors.New("the balance path has a [ without its ]")
			}
			j += k + 1
			continue
		}
		if c == '*' && (j == e.i || e.src[j-1] == '.') {
			j++
			continue
		}
		if strings.IndexByte("+-*/() ", c) >= 0 {
			break
		}
		j++
	}
	if j == e.i {
		return balanceVal{}, fmt.Errorf("the balance path has %q where a number or a path should be", e.src[e.i:])
	}
	path := e.src[e.i:j]
	e.i = j
	if f, ok := balanceFuncs[path]; ok && e.i < len(e.src) && e.src[e.i] == '(' {
		e.i++
		v, err := e.closed(e.sum())
		if err != nil {
			return v, err
		}
		ns := v.ns
		if !v.many {
			ns = []float64{v.n}
		}
		if path == "count" && v.items != nil {
			ns = make([]float64, 0, len(v.items))
			for _, x := range v.items {
				if x != nil {
					ns = append(ns, 1)
				}
			}
		}
		n, err := f(ns)
		return balanceVal{n: n}, err
	}
	vs, many, err := e.all(path)
	if err != nil {
		return balanceVal{}, err
	}
	if !many {
		n, ok := Number(vs[0])
		if !ok {
			return balanceVal{}, fmt.Errorf("%q in the reply is not a number", path)
		}
		return balanceVal{n: n}, nil
	}
	ns := make([]float64, len(vs))
	for i, x := range vs {
		ns[i] = math.NaN()
		if n, ok := Number(x); ok {
			ns[i] = n
		}
	}
	return balanceVal{ns: ns, many: true, items: vs}, nil
}

func (e *balanceExpr) closed(v balanceVal, err error) (balanceVal, error) {
	if err != nil {
		return v, err
	}
	e.space()
	if e.i >= len(e.src) || e.src[e.i] != ')' {
		return v, errors.New("the balance path has a ( without its )")
	}
	e.i++
	return v, nil
}

func (e *balanceExpr) at(path string) (any, error) {
	vs, many, err := e.all(path)
	if err != nil {
		return nil, err
	}
	if many {
		return nil, fmt.Errorf("%q is several values: put it in sum(), max(), min() or count()", path)
	}
	return vs[0], nil
}

func (e *balanceExpr) all(path string) ([]any, bool, error) {
	segs, err := balanceSegments(path)
	if err != nil {
		return nil, false, err
	}
	vs, many := []any{e.reply}, false
	for _, s := range segs {
		var next []any
		for _, v := range vs {
			if v == nil {
				next = append(next, nil)
				continue
			}
			next = append(next, s.step(v)...)
		}
		many = many || s.spreads()
		vs = next
		if !many && (len(vs) != 1 || vs[0] == nil) {
			return nil, false, fmt.Errorf("nothing at %q in the reply", path)
		}
	}
	return vs, many, nil
}

type balanceSegment struct {
	key   string
	tests []balanceTest
}

type balanceTest struct {
	path []string
	not  bool
	want string
}

func (s balanceSegment) spreads() bool { return s.key == "*" || len(s.tests) > 0 }

func (s balanceSegment) step(v any) []any {
	if s.key == "*" {
		v = balanceItems(v)
	} else if s.key != "" {
		v = balanceChild(v, s.key)
	}
	if len(s.tests) == 0 {
		if s.key == "*" {
			return v.([]any)
		}
		return []any{v}
	}
	items, ok := v.([]any)
	if !ok {
		items = []any{v}
	}
	var out []any
	for _, x := range items {
		if x != nil && s.passes(x) {
			out = append(out, x)
		}
	}
	return out
}

func (s balanceSegment) passes(x any) bool {
	for _, t := range s.tests {
		v := x
		for _, k := range t.path {
			if v = balanceChild(v, k); v == nil {
				break
			}
		}
		got := ""
		switch y := v.(type) {
		case string:
			got = y
		case float64:
			got = strconv.FormatFloat(y, 'f', -1, 64)
		case bool:
			got = strconv.FormatBool(y)
		}
		if (v != nil && got == t.want) == t.not {
			return false
		}
	}
	return true
}

func balanceChild(v any, k string) any {
	switch x := v.(type) {
	case map[string]any:
		return x[k]
	case []any:
		if i, err := strconv.Atoi(k); err == nil && i >= 0 && i < len(x) {
			return x[i]
		}
	}
	return nil
}

func balanceItems(v any) []any {
	switch x := v.(type) {
	case []any:
		return x
	case map[string]any:
		keys := slices.Sorted(maps.Keys(x))
		out := make([]any, len(keys))
		for i, k := range keys {
			out[i] = x[k]
		}
		return out
	}
	return []any{}
}

func balanceSegments(path string) ([]balanceSegment, error) {
	var out []balanceSegment
	for rest := path; ; {
		end := 0
		for end < len(rest) && rest[end] != '.' {
			if rest[end] == '[' {
				k := strings.IndexByte(rest[end:], ']')
				if k < 0 {
					return nil, errors.New("the balance path has a [ without its ]")
				}
				end += k
			}
			end++
		}
		seg, err := balanceSegmentOf(rest[:end], path)
		if err != nil {
			return nil, err
		}
		out = append(out, seg)
		if end == len(rest) {
			return out, nil
		}
		rest = rest[end+1:]
	}
}

func balanceSegmentOf(raw, path string) (balanceSegment, error) {
	key, tests, _ := strings.Cut(raw, "[")
	s := balanceSegment{key: key}
	if key == "" && tests == "" {
		return s, fmt.Errorf("nothing at %q in the reply", path)
	}
	for tests != "" {
		body, after, ok := strings.Cut(tests, "]")
		if !ok {
			return s, errors.New("the balance path has a [ without its ]")
		}
		t := balanceTest{}
		left, want, ok := strings.Cut(body, "=")
		if !ok || strings.TrimSpace(left) == "" {
			return s, fmt.Errorf("the balance path has [%s], not a test like [status=active]", body)
		}
		if l, isNot := strings.CutSuffix(left, "!"); isNot {
			t.not, left = true, l
		}
		t.path = strings.Split(strings.TrimSpace(left), ".")
		t.want = strings.Trim(strings.TrimSpace(want), `'"`)
		s.tests = append(s.tests, t)
		tests = strings.TrimPrefix(after, "[")
	}
	return s, nil
}
