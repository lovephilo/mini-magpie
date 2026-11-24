package transport

import (
	"net/http"

	"github.com/lovephilo/mini-magpie/internal/usageapi"
)

// ClientIP is the address a request came from, for its usage row: the
// connection's own (PeerAddr), never a forwarding header, which anyone can
// write. "" when RemoteAddr isn't an address.
func ClientIP(r *http.Request) string {
	a, ok := PeerAddr(r)
	if !ok || !a.IsValid() {
		return ""
	}
	return a.String()
}

// WithoutClientIPs is a ledger page with the address each call came from
// taken out: the gateway's usage API answers other computers (Remote
// magpie, a shared gateway's key holders), and where this computer's
// clients connect from stays on it. The Usage page reads it from the GUI's
// own /api/usage/requests.
func WithoutClientIPs(l usageapi.Ledger) usageapi.Ledger {
	for i := range l.Rows {
		l.Rows[i].ClientIP = ""
	}
	return l
}
