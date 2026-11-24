// Package gwtool is the gateway's tool point (P3 of
// docs/subsystems/plugin-runtime.md): the tools magpie answers itself for
// an agent, in place of the vendor. A plugin serves a tool by its name
// while it is on (Serve). In the process serving the gateway (Gate), a
// tool no plugin serves is neither offered nor answered; a process not
// serving the gateway (the CLI, the TUI) has them all, as before the
// point was there.
//
// WebSearch is plugins/search's: magpie's web search for a model that
// can't search by itself. Off, a vendor that searches by itself still
// does; magpie offers no search of its own. PluginTools is plugins/tools':
// the tools community plugins give, served to every agent over MCP. Off,
// the server lists none and runs none.
package gwtool

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// WebSearch is magpie's web search: the stand-in web_search tool, the
// search MCP server and Codex's search when ChatGPT can't answer it.
const WebSearch = "web_search"

// PluginTools are the tools the user's plugins give (their OpenCode tool
// hook), served over magpie's plugin tools MCP server.
const PluginTools = "plugin_tools"

// SearchPage is one web page returned by a search API.
type SearchPage struct {
	Title, URL, Text string
	Age              string
}

// SearchRefusedError reports that a search API refused the key it was
// asked with (401/402/403/429/432/433) so the caller can rest that key
// and try the next one.
type SearchRefusedError struct {
	Status     int
	Msg        string
	RetryAfter string
}

func (e SearchRefusedError) Error() string { return e.Msg }

// SearchAPIRequest carries the parameters for one external search API call.
type SearchAPIRequest struct {
	API       provider.SearchAPI
	Query     string
	Count     int
	PageText  int
	UserAgent string
	Client    *http.Client
	Tap       func(ctx context.Context, req *http.Request, sent []byte, res *http.Response) *http.Response
}

// SearchAPIFunc executes one built-in external search API request.
type SearchAPIFunc func(ctx context.Context, req SearchAPIRequest) ([]SearchPage, error)

// ErrSearchAPIOff is returned when a built-in external search API is asked
// while plugins/search has not registered its search API driver.
var ErrSearchAPIOff = errors.New("magpie's Web search built-in isn't serving search APIs; turn it on in Plugins › Built-in")

var gate struct {
	sync.Mutex
	gated      int            // Gate calls not yet stopped
	served     map[string]int // name → Serve calls not yet removed
	searchAPIs []*SearchAPIFunc
}

// ServeSearchAPI registers fn as the external search API executor until
// remove is called. Registrations stack; the most recent active one serves.
func ServeSearchAPI(fn SearchAPIFunc) (remove func()) {
	e := &fn
	gate.Lock()
	gate.searchAPIs = append(gate.searchAPIs, e)
	gate.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			gate.Lock()
			defer gate.Unlock()
			gate.searchAPIs = slices.DeleteFunc(slices.Clone(gate.searchAPIs), func(x *SearchAPIFunc) bool { return x == e })
		})
	}
}

// SearchAPI returns the currently registered external search API executor.
func SearchAPI() (SearchAPIFunc, bool) {
	gate.Lock()
	defer gate.Unlock()
	if n := len(gate.searchAPIs); n > 0 {
		return *gate.searchAPIs[n-1], true
	}
	return nil, false
}

// Gate makes every tool wait on Serve until stop: the gateway calls it as
// it starts serving.
func Gate() (stop func()) {
	gate.Lock()
	gate.gated++
	gate.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			gate.Lock()
			gate.gated--
			gate.Unlock()
		})
	}
}

// Serve serves the tool name until remove: its plugin calls it while it
// is on.
func Serve(name string) (remove func()) {
	gate.Lock()
	if gate.served == nil {
		gate.served = map[string]int{}
	}
	gate.served[name]++
	gate.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			gate.Lock()
			gate.served[name]--
			gate.Unlock()
		})
	}
}

// Served says whether the tool name is offered and answered here now.
func Served(name string) bool {
	gate.Lock()
	defer gate.Unlock()
	return gate.gated == 0 || gate.served[name] > 0
}
