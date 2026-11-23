package provider

// Import ChatGPT sign-ins from Codex CLI, CLIProxyAPI, Cockpit Tools,
// CodexBar and Sub2API exports, or from refresh tokens on separate lines.
// A refresh rotates the token, so the old file can no longer sign in.

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/lovephilo/mini-magpie/internal/settings"
)

// ImportedAccount is what became of one account in an import.
type ImportedAccount struct {
	// User is the account's email, or "#n" (its place in the file) when
	// the file doesn't say and the account could not be identified.
	User string `json:"user"`
	// Status: "added", "updated" (in magpie already, now with this
	// sign-in), "exists" (in magpie already with this very sign-in),
	// "failed".
	Status string `json:"status"`
	Plan   string `json:"plan,omitempty"`
	Error  string `json:"error,omitempty"`
	// File is the place (from 1) of a file, among several imported at
	// once, that held no account to read: User is empty then, and Error
	// says why. A file that can't be read is said so, never passed over.
	File int `json:"file,omitempty"`
}

const maxAccountImport = 200

// jsonStr is the first of keys that x has as a non-empty string.
func jsonStr(x map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := x[k].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// loginImport is one account read from a file.
type loginImport struct {
	email, idToken, accessToken, refreshToken, accountID string
	err                                                  string
	file                                                 int // file number when it held no account
}

// bareImport rejects a Claude setup-token before contacting the Codex backend.
func bareImport(line string) loginImport {
	token := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "export "))
	token = strings.Trim(strings.TrimPrefix(token, "CLAUDE_CODE_OAUTH_TOKEN="), `"'`)
	if strings.HasPrefix(token, "sk-ant-oat") {
		return loginImport{err: "a Claude setup-token, not a ChatGPT sign-in"}
	}
	return loginImport{refreshToken: strings.TrimSpace(line)}
}

// parseLoginImport reads the ChatGPT accounts in one import file.
func parseLoginImport(data string) ([]loginImport, error) {
	s := strings.TrimSpace(strings.TrimPrefix(data, "\xef\xbb\xbf"))
	if s == "" {
		return nil, errors.New("nothing to import")
	}
	var out []loginImport
	if s[0] == '[' || s[0] == '{' {
		var v any
		if err := json.Unmarshal([]byte(s), &v); err != nil {
			return nil, fmt.Errorf("not valid JSON: %v", err)
		}
		if x, ok := v.(map[string]any); ok && x["swapVersion"] != nil {
			return nil, errors.New("a Claude account export, not Codex's")
		}
		var walk func(v any)
		walk = func(v any) {
			switch x := v.(type) {
			case []any:
				for _, it := range x {
					walk(it)
				}
			case map[string]any:
				// a Sub2API account: its vendor in platform, its sign-in
				// in credentials
				if c, ok := x["credentials"].(map[string]any); ok && jsonStr(x, "platform") != "" {
					out = append(out, sub2apiEntry(x, c))
					return
				}
				// a cswap account: credentials and config, no platform
				if _, ok := x["config"].(map[string]any); ok && x["credentials"] != nil && jsonStr(x, "email") != "" {
					out = append(out, loginImport{email: jsonStr(x, "email"), err: "a Claude account (claude-swap's), not Codex's"})
					return
				}
				if es, ok := codexbarEntries(x); ok {
					out = append(out, es...)
					return
				}
				if as, ok := x["accounts"].([]any); ok && jsonStr(x, "refresh_token", "refreshToken") == "" {
					walk(as)
					return
				}
				out = append(out, loginEntry(x))
			case string:
				out = append(out, bareImport(x))
			default:
				out = append(out, loginImport{err: "not an account"})
			}
		}
		walk(v)
	} else {
		for _, line := range strings.Split(s, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if e := bareImport(line); e.err != "" {
				out = append(out, e)
				continue
			}
			// an address (a sign-in's callback among them) is never sent to
			// the vendor as a token
			if strings.ContainsAny(line, " \t") || looksLikeAddress(line) {
				out = append(out, loginImport{err: "not a refresh token"})
				continue
			}
			out = append(out, loginImport{refreshToken: line})
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no accounts in it")
	}
	return out, nil
}

// loginEntry reads one account object.
func loginEntry(x map[string]any) loginImport {
	e := loginImport{email: jsonStr(x, "email")}
	src := x
	if t, ok := x["tokens"].(map[string]any); ok {
		src = t
	}
	e.idToken = jsonStr(src, "id_token", "idToken")
	e.accessToken = jsonStr(src, "access_token", "accessToken")
	e.refreshToken = jsonStr(src, "refresh_token", "refreshToken")
	e.accountID = jsonStr(src, "account_id", "accountId")
	typ := jsonStr(x, "type")
	switch {
	case typ != "" && !strings.EqualFold(typ, "codex"):
		e.err = fmt.Sprintf("a %s sign-in, not Codex's", typ)
	case x["claudeAiOauth"] != nil:
		e.err = "not a Codex sign-in"
	case e.refreshToken == "" && jsonStr(x, "OPENAI_API_KEY", "api_key", "apiKey") != "":
		e.err = "an API key, not a sign-in; add it as a key instead"
	case e.refreshToken == "" && (e.accessToken != "" || jsonStr(x, "personal_access_token") != ""):
		e.err = accessOnlyErr
	}
	return e
}

// codexbarEntries reads codexbar's config.json, as its CodexBarConfigStore
// writes it: {version, active, openAI: {remoteConnectionAccounts: […]},
// providers: [{id, kind, accounts: […]}]}. The ChatGPT sign-ins are the
// accounts of the provider of kind "openai_oauth" and the remote
// connection's, each {id, kind: "oauth_tokens" or "api_key", email,
// openAIAccountId, accessToken, refreshToken, idToken, …}: the account's
// workspace is openAIAccountId, its id is codexbar's own. The other
// providers are other vendors' API endpoints, not accounts, and are left
// alone. A sign-in in both places is read once.
func codexbarEntries(x map[string]any) ([]loginImport, bool) {
	ps, ok := x["providers"].([]any)
	if !ok {
		return nil, false
	}
	var accts []any
	for _, p := range ps {
		if p, ok := p.(map[string]any); ok && jsonStr(p, "kind") == "openai_oauth" {
			as, _ := p["accounts"].([]any)
			accts = append(accts, as...)
		}
	}
	if o, ok := x["openAI"].(map[string]any); ok {
		as, _ := o["remoteConnectionAccounts"].([]any)
		accts = append(accts, as...)
	}
	var out []loginImport
	seen := map[string]bool{}
	for _, a := range accts {
		a, ok := a.(map[string]any)
		if !ok {
			continue
		}
		e := loginImport{email: jsonStr(a, "email"), idToken: jsonStr(a, "idToken"), accessToken: jsonStr(a, "accessToken"),
			refreshToken: jsonStr(a, "refreshToken"), accountID: jsonStr(a, "openAIAccountId")}
		if e.refreshToken != "" {
			if seen[e.refreshToken] {
				continue
			}
			seen[e.refreshToken] = true
		}
		switch {
		case jsonStr(a, "kind") == "api_key":
			e.err = "an API key, not a sign-in; add it as a key instead"
		case e.refreshToken == "" && e.accessToken != "":
			e.err = accessOnlyErr
		}
		out = append(out, e)
	}
	return out, true
}

// accessOnlyErr: an account with an access token and no refresh token (a
// ChatGPT web session, an access-token export) works for days at most and
// can't be renewed, so it isn't kept as an account that would just stop,
// unless it is imported access token only (ImportCodexAccessOnly).
const accessOnlyErr = "only an access token, no refresh_token: it would stop working within days and can't be renewed; sign in to this account instead, or import it as access token only"

// sub2apiEntry reads a ChatGPT sign-in from Sub2API's account export.
func sub2apiEntry(x, c map[string]any) loginImport {
	platform := jsonStr(x, "platform")
	extra, _ := x["extra"].(map[string]any)
	e := loginImport{email: cmp.Or(jsonStr(c, "email", "email_address"), jsonStr(extra, "email_address", "email")),
		idToken: jsonStr(c, "id_token"), accessToken: jsonStr(c, "access_token"), refreshToken: jsonStr(c, "refresh_token"),
		accountID: jsonStr(c, "chatgpt_account_id", "account_id")}
	if n := jsonStr(x, "name"); e.email == "" && strings.Contains(n, "@") {
		e.email = n // Cockpit Tools names each account by its email
	}
	switch typ := strings.ToLower(jsonStr(x, "type")); {
	case !strings.EqualFold(platform, "openai"):
		e.err = fmt.Sprintf("a %s account, not Codex's", platform)
	case typ == "apikey":
		e.err = "an API key, not a sign-in; add it as a key instead"
	case typ != "oauth":
		e.err = "not a Codex sign-in"
	case e.refreshToken == "" && e.accessToken != "":
		e.err = accessOnlyErr
	}
	return e
}

// ImportLogins imports ChatGPT sign-ins, one file's text per entry.
func ImportLogins(ctx context.Context, agent string, files []string) ([]ImportedAccount, error) {
	return importLogins(ctx, agent, files, false)
}

// ImportCodexAccessOnly is ImportLogins for ChatGPT accounts kept access
// token only (codex_access_only.go): each is kept with the access token
// the file has, never refreshed, so the sign-in it came from stays signed
// in. One whose access token has run out isn't taken.
func ImportCodexAccessOnly(ctx context.Context, files []string) ([]ImportedAccount, error) {
	return importLogins(ctx, "codex", files, true)
}

func importLogins(ctx context.Context, agent string, files []string, accessOnly bool) ([]ImportedAccount, error) {
	if settings.AccountDiscoveryOff() {
		return nil, errAccountDiscoveryOff
	}
	if !BuiltinSubscription(agent) {
		return nil, fmt.Errorf("accounts can't be imported for %s", agent)
	}
	var all []loginImport
	for i, f := range files {
		es, err := parseLoginImport(f)
		if accessOnly {
			for j := range es {
				// an access token alone is what is wanted here
				if es[j].err == accessOnlyErr && es[j].accessToken != "" {
					es[j].err = ""
				}
			}
		}
		if err != nil {
			if len(files) == 1 {
				return nil, err
			}
			// one file of several that holds none: said, not passed over
			all = append(all, loginImport{file: i + 1, err: err.Error()})
			continue
		}
		all = append(all, es...)
	}
	if len(all) == 0 {
		return nil, errors.New("no accounts in these files")
	}
	if len(all) > maxAccountImport {
		return nil, fmt.Errorf("%d accounts; at most %d at a time", len(all), maxAccountImport)
	}
	// the refresh tokens magpie holds already, the agent's own included
	have := map[string]string{}
	// kept access token only, an account is told by its access token: one
	// imported again with a newer one (the other computer's Codex renewed
	// it) updates it
	haveAccess := map[string]string{}
	loginsMu.Lock()
	ls := readLogins()
	if l, ok := liveLogin(agent); ok {
		ls = append(ls, l)
	}
	var kept []savedLogin
	for _, l := range ls {
		if l.Agent != agent {
			continue
		}
		kept = append(kept, l)
		if t := loginRefreshToken(l); t != "" {
			have[t] = l.User
		}
		if t := loginAccessToken(l); t != "" {
			haveAccess[t] = l.User
		}
	}
	loginsMu.Unlock()

	out := make([]ImportedAccount, len(all))
	seen := map[string]bool{}
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for i, e := range all {
		name := e.email
		if name == "" && e.file == 0 {
			name = fmt.Sprintf("#%d", i+1)
		}
		key := e.refreshToken
		if accessOnly {
			key = e.accessToken
		}
		switch {
		case e.err != "":
			out[i] = ImportedAccount{User: name, File: e.file, Status: "failed", Error: e.err}
			continue
		case accessOnly && e.accessToken == "":
			out[i] = ImportedAccount{User: name, Status: "failed", Error: "no access_token in it"}
			continue
		case accessOnly && haveAccess[e.accessToken] != "":
			out[i] = ImportedAccount{User: haveAccess[e.accessToken], Status: "exists"}
			continue
		case accessOnly && seen[key]:
			out[i] = ImportedAccount{User: name, Status: "failed", Error: "in the files twice"}
			continue
		case accessOnly:
		case e.refreshToken == "":
			out[i] = ImportedAccount{User: name, Status: "failed", Error: "no refresh_token in it"}
			continue
		case have[e.refreshToken] != "":
			out[i] = ImportedAccount{User: have[e.refreshToken], Status: "exists"}
			continue
		case seen[e.refreshToken]:
			out[i] = ImportedAccount{User: name, Status: "failed", Error: "in the files twice"}
			continue
		}
		seen[key] = true
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			c, cancel := context.WithTimeout(ctx, 45*time.Second)
			defer cancel()
			if accessOnly {
				out[i] = importAccessOnly(e, name, kept)
				return
			}
			out[i] = importLogin(c, e, name, kept)
		}()
	}
	wg.Wait()
	for _, r := range out {
		if r.Status == "added" || r.Status == "updated" {
			_ = ShowAccount(agent)
			break
		}
	}
	return out, nil
}

// loginRefreshToken is the refresh token a saved sign-in holds.
func loginRefreshToken(l savedLogin) string {
	switch l.Agent {
	case "codex":
		var a codexAuth
		if json.Unmarshal(l.Auth, &a) == nil {
			return a.Tokens.RefreshToken
		}

	}
	return ""
}

// loginAccessToken is the access token a saved ChatGPT sign-in holds.
func loginAccessToken(l savedLogin) string {
	var a codexAuth
	if l.Agent == "codex" && json.Unmarshal(l.Auth, &a) == nil {
		return a.Tokens.AccessToken
	}
	return ""
}

// importAccessOnly keeps one ChatGPT account access token only, as the
// file has it: nothing is asked of ChatGPT, whose refresh would rotate
// the file's sign-in. Its id_token says whose account it is.
func importAccessOnly(e loginImport, name string, kept []savedLogin) ImportedAccount {
	fail := func(msg string) ImportedAccount {
		return ImportedAccount{User: name, Status: "failed", Error: msg}
	}
	if accessTokenRunOut(e.accessToken, time.Now()) {
		return fail("its access token has expired; export it again from where it is signed in")
	}
	if e.idToken == "" {
		return fail("no id_token in it, which says whose account it is; import Codex's auth.json, or an export that keeps it")
	}
	l, err := codexLogin(e.idToken, e.accessToken, e.refreshToken, e.accountID)
	if err != nil {
		return fail(err.Error())
	}
	l.AccessOnly = true
	status := "added"
	for _, k := range kept {
		if sameLogin(k, l) {
			status = "updated"
			break
		}
	}
	if _, err := addLogin(l); err != nil {
		return fail(err.Error())
	}
	return ImportedAccount{User: l.User, Status: status, Plan: l.Plan}
}

// importLogin checks one account as a sign-in is finished and keeps it.
func importLogin(ctx context.Context, e loginImport, name string, kept []savedLogin) ImportedAccount {
	fail := func(msg string) ImportedAccount {
		return ImportedAccount{User: name, Status: "failed", Error: msg}
	}
	raw := map[string]any{"tokens": map[string]any{"refresh_token": e.refreshToken}}
	if _, err := codexRefresh(ctx, raw, codexRefreshForced); err != nil {
		var refused refreshRefused
		if errors.As(err, &refused) {
			return fail("ChatGPT didn't take the refresh token — it has been used since (by the tool it came from, which refreshes it), expired or signed out")
		}
		return fail(err.Error())
	}
	tokens := raw["tokens"].(map[string]any)
	str := func(k string) string { s, _ := tokens[k].(string); return s }
	l, err := codexLogin(cmp.Or(str("id_token"), e.idToken), str("access_token"), str("refresh_token"), e.accountID)
	if err != nil {
		return fail(err.Error())
	}
	status := "added"
	for _, k := range kept {
		if sameLogin(k, l) {
			status = "updated"
			break
		}
	}
	if _, err := addLogin(l); err != nil {
		return fail(err.Error())
	}
	return ImportedAccount{User: l.User, Status: status, Plan: l.Plan}
}
