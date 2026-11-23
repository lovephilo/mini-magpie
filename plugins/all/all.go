// Package all registers every built-in plugin. Only magpie's main imports
// it: core never imports a plugin, and a plugin never imports another.
package all

import (
	_ "github.com/lovephilo/mini-magpie/plugins/budget"
	_ "github.com/lovephilo/mini-magpie/plugins/gateway"
	_ "github.com/lovephilo/mini-magpie/plugins/groups"
	_ "github.com/lovephilo/mini-magpie/plugins/library"
	_ "github.com/lovephilo/mini-magpie/plugins/middleware"
	_ "github.com/lovephilo/mini-magpie/plugins/otel"
	_ "github.com/lovephilo/mini-magpie/plugins/redact"
	_ "github.com/lovephilo/mini-magpie/plugins/rotation"
	_ "github.com/lovephilo/mini-magpie/plugins/routing"
	_ "github.com/lovephilo/mini-magpie/plugins/search"
	_ "github.com/lovephilo/mini-magpie/plugins/sessions"
	_ "github.com/lovephilo/mini-magpie/plugins/tools"
	_ "github.com/lovephilo/mini-magpie/plugins/usage"
	_ "github.com/lovephilo/mini-magpie/plugins/warmups"
)
