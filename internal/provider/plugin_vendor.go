package provider

import (
	"net"
	"strings"
)

// PluginAPI is the upstream base URL declared by the plugin.
func (p Provider) PluginAPI() string {
	if !p.IsPlugin() {
		return ""
	}
	return p.Account.plugin.API
}

// VendorHost is the upstream host used to shape requests. A plugin can
// declare it through its API URL, while Host identifies the plugin itself.
func (p Provider) VendorHost() string {
	if h := HostOf(p.PluginAPI()); h != "" && !onThisNetwork(h) {
		return h
	}
	return p.Host()
}

func onThisNetwork(h string) bool {
	if s, _, err := net.SplitHostPort(h); err == nil {
		h = s
	}
	h = strings.Trim(h, "[]")
	if h == "localhost" || strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".local") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified())
}
