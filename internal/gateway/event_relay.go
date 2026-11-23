package gateway

import (
	"net/http"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// unansweredWhy is the error of a reply that ended with neither
// its stop nor an error: nothing said, or its words cut short.
func unansweredWhy(said string) string {
	if said == "" {
		return "it ended without an answer"
	}
	return errEndedShort.Error()
}

// relay writes the provider’s events as a streaming or buffered reply.
func relay(w http.ResponseWriter, r *http.Request, from provider.Protocol, name string, req *Request, events <-chan Event, usage *Usage,
	abort func()) (int, string) {
	stream := req.Stream
	if stream {
		// an error before any of the answer — out of quota, rate limited —
		// is a status, not a stream, so another account can take over
		// — unless the provider is heard from first with nothing of the
		// answer yet, queued or thinking (KAlive): the client is then
		// sent the reply's start and kept alive while it waits, as a
		// translated stream's is, or Codex hangs up at its idle timeout
		// with only comments heard (#2316)
		var head []Event
		alive := false
		for ev := range events {
			if ev.Kind == KAlive {
				alive = true
				break
			}
			head = append(head, ev)
			if ev.Kind != KStart && ev.Kind != KUsage {
				break
			}
		}
		if n := len(head); !alive && (n == 0 || head[n-1].Kind == KError) {
			msg := name + " ended without an answer"
			code := 502
			if n > 0 {
				code, msg = head[n-1].Status, head[n-1].Text
			}
			code = relayErrorStatus(code, msg)
			abort()
			// what the reply's start used, the conversation
			// written to the account's cache, is the failed try's, kept
			// with its row when the request goes on to another (serve)
			for _, ev := range head {
				if ev.Kind == KStart || ev.Kind == KUsage {
					usage.add(ev.Usage)
				}
			}
			if n > 0 {
				usage.add(Usage{ErrType: head[n-1].Code, RequestID: head[n-1].RequestID})
			}
			return writeError(w, from, code, name+": "+msg), msg
		}
		sw := newSSEWriter(w)
		enc := encoder(from, sw, req, usage)
		var failed, said, stop string
		see := func(ev Event) {
			switch ev.Kind {
			case KAlive:
				if sw.quiet() >= keepaliveGap {
					enc.keepalive()
				}
				return
			case KError:
				failed = ev.Text
			case KStart, KUsage:
				usage.add(ev.Usage)
				usage.add(Usage{Served: ev.Model, RequestID: ev.RequestID})
			case KText:
				said += ev.Text
			case KStop:
				stop = ev.Stop
			}
			enc.event(ev)
		}
		for _, ev := range head {
			see(ev)
		}
		if alive {
			see(Event{Kind: KAlive})
		}
		// a client waiting on a reply that goes on is kept from its idle
		// timeout while none of it comes (#436)
		relayEvents(events, sw, enc, func(ev Event) bool {
			see(ev)
			return true
		})
		// a reply that ended with neither its stop nor an error was cut
		// short, or never said: finished, it went as the turn's end, the
		// client taking nothing, or part of the answer, for the answer
		if failed == "" && stop == "" && r.Context().Err() == nil {
			see(Event{Kind: KError, Text: name + ": " + unansweredWhy(said), Status: http.StatusBadGateway})
		}
		// an error event already ended the reply in the client's protocol
		if failed == "" {
			enc.finish()
		}
		return 200, failed
	}
	var col collector
	var said, stop string
	for ev := range events {
		switch ev.Kind {
		case KText:
			said += ev.Text
		case KStop:
			stop = ev.Stop
		}
		col.add(ev)
	}
	if col.err == "" && stop == "" && r.Context().Err() == nil {
		// as in a stream: an answer of nothing, the reply's segment
		// closed with nothing said, went as a 200 with content null and
		// no usage (steven_4422)
		col.err, col.errStatus = unansweredWhy(said), http.StatusBadGateway
	}
	if col.err != "" {
		// a status, as in a stream, so another account can take over;
		// what the reply's start used is the failed try's. Words said
		// before the failure are no answer either: handed whole, they
		// went as a 200, the turn's end, and the agent took a reply cut
		// short for a finished one (#4822); nothing has reached the
		// client yet, so it is told the failure, as a translated reply
		// cut short is (errEndedShort)
		code, msg := col.errStatus, col.err
		code = relayErrorStatus(code, msg)
		abort()
		usage.add(col.res.Usage)
		usage.add(Usage{ErrType: col.errCode})
		return writeError(w, from, code, name+": "+msg), msg
	}
	res := col.finish()
	usage.add(res.Usage)
	usage.add(Usage{Served: res.Model})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(200)
	_, _ = w.Write(renderUsage(from, res, req, usage))
	return 200, col.err
}

func relayErrorStatus(status int, message string) int {
	if status >= 400 {
		return status
	}
	if quotaSaid(message) {
		return http.StatusTooManyRequests
	}
	return http.StatusBadGateway
}
