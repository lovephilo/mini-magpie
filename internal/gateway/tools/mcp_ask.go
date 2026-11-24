package tools

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// MCPMessage is a JSON-RPC 2.0 message exchanged over MCP Streamable HTTP.
type MCPMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	// a client's answer to a request of the server's (AskClient)
	Result json.RawMessage `json:"result,omitempty"`
	Error  json.RawMessage `json:"error,omitempty"`
}

// ReadMCPBody reads a request body of at most limit bytes, answering 413
// for a longer one. A LimitReader alone ends at the limit as if the body
// had, so a valid message padded past it was read as its prefix and run
// (#1766); one byte more tells a body that ended from one that was cut.
func ReadMCPBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, bool) {
	if r.Body == nil {
		return nil, true
	}
	tooLarge := func() ([]byte, bool) {
		w.Header().Set("Connection", "close")
		http.Error(w, "the request body is longer than this server takes", http.StatusRequestEntityTooLarge)
		return nil, false
	}
	if r.ContentLength > limit {
		return tooLarge()
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return nil, false
	}
	if int64(len(body)) > limit {
		return tooLarge()
	}
	return body, true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// A request magpie's own MCP server makes of its client while it answers
// one of the client's (MCP Streamable HTTP): the POST is answered with an
// event stream instead of JSON, the request is one event on it, the client
// POSTs its answer, and the reply ends the stream. The hub asks so for an
// agent's roots (hubRoots).

type mcpExchangeKey struct{}

// MCPExchange is one POST's answer: canStream when the client takes an
// event stream back for it, streamed once the stream has begun.
type MCPExchange struct {
	w         http.ResponseWriter
	canStream bool
	mu        sync.Mutex
	streamed  bool
}

// NewMCPExchange builds a streamable MCP exchange backed by w.
func NewMCPExchange(w http.ResponseWriter, canStream bool) *MCPExchange {
	return &MCPExchange{w: w, canStream: canStream}
}

// WithMCPExchange attaches x to ctx.
func WithMCPExchange(ctx context.Context, x *MCPExchange) context.Context {
	return context.WithValue(ctx, mcpExchangeKey{}, x)
}

// MCPExchangeFrom returns the MCPExchange stored in ctx, or nil.
func MCPExchangeFrom(ctx context.Context) *MCPExchange {
	x, _ := ctx.Value(mcpExchangeKey{}).(*MCPExchange)
	return x
}

// Header exposes the underlying response headers (e.g. Mcp-Session-Id).
func (x *MCPExchange) Header() http.Header { return x.w.Header() }

// Streamed reports whether the exchange has already switched to SSE streaming.
func (x *MCPExchange) Streamed() bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.streamed
}

// Send writes m as one event of the stream, beginning it.
func (x *MCPExchange) Send(m any) {
	b, _ := json.Marshal(m)
	x.mu.Lock()
	defer x.mu.Unlock()
	if !x.streamed {
		h := x.w.Header()
		h.Set("Content-Type", "text/event-stream")
		h.Set("Cache-Control", "no-cache")
		x.w.WriteHeader(http.StatusOK)
		x.streamed = true
	}
	fmt.Fprintf(x.w, "event: message\ndata: %s\n\n", b)
	http.NewResponseController(x.w).Flush()
}

// clientAsked are the requests made of clients, by id, each waiting for its answer.
var clientAsked sync.Map // string(id) -> chan MCPMessage

// ClientAnswered hands a client's answer to the request it is of; one of
// nothing asked is let be.
func ClientAnswered(m MCPMessage) {
	if ch, ok := clientAsked.LoadAndDelete(string(m.ID)); ok {
		ch.(chan MCPMessage) <- m
	}
}

var ErrCantAsk = errors.New("the client takes no event stream back")

// AskClient makes a request of the client whose call ctx is of, and is its
// answer, given within wait.
func AskClient(ctx context.Context, method string, params any, wait time.Duration) (MCPMessage, error) {
	x := MCPExchangeFrom(ctx)
	if x == nil || !x.canStream {
		return MCPMessage{}, ErrCantAsk
	}
	id, _ := json.Marshal("magpie-" + rand.Text())
	ch := make(chan MCPMessage, 1)
	clientAsked.Store(string(id), ch)
	defer clientAsked.Delete(string(id))
	req := map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(id), "method": method}
	if params != nil {
		req["params"] = params
	}
	x.Send(req)
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case m := <-ch:
		return m, nil
	case <-t.C:
		return MCPMessage{}, fmt.Errorf("the client didn't answer %s in %s", method, wait)
	case <-ctx.Done():
		return MCPMessage{}, ctx.Err()
	}
}
