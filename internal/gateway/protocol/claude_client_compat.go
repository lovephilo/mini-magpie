package protocol

import (
	"slices"

	"github.com/lovephilo/mini-magpie/internal/lazyre"
)

func CacheMark1h() map[string]string {
	return map[string]string{"type": "ephemeral", "ttl": "1h"}
}

func WithoutBillingHeader(system string) string {
	return BillingHeader.ReplaceAllString(system, "")
}

// BillingHeader is the line with its fields (cc_version=…; cc_entrypoint=…;
// cch=…;), which the block after follows with no newline between.
var BillingHeader = lazyre.New(`^x-anthropic-billing-header:(\s*[A-Za-z_]+=[^;\s]*;)*\s*`)

// WithImages says m has an image of its own, not in a tool result.
func WithImages(m Message) bool {
	return slices.ContainsFunc(m.Parts, func(p Part) bool { return p.Kind == Image })
}
