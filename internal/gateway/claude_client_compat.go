package gateway

import (
	"slices"

	"github.com/lovephilo/mini-magpie/internal/lazyre"
)

func cacheMark1h() map[string]string {
	return map[string]string{"type": "ephemeral", "ttl": "1h"}
}

func withoutBillingHeader(system string) string {
	return billingHeader.ReplaceAllString(system, "")
}

// billingHeader is the line with its fields (cc_version=…; cc_entrypoint=…;
// cch=…;), which the block after follows with no newline between.
var billingHeader = lazyre.New(`^x-anthropic-billing-header:(\s*[A-Za-z_]+=[^;\s]*;)*\s*`)

// withImages says m has an image of its own, not in a tool result.
func withImages(m Message) bool {
	return slices.ContainsFunc(m.Parts, func(p Part) bool { return p.Kind == Image })
}
