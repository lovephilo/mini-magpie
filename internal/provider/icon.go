package provider

import (
	"context"
	"net"
	"net/http"
	"time"

	"github.com/lovephilo/mini-magpie/internal/plugin"
	"github.com/lovephilo/mini-magpie/internal/provider/icon"
)

// Package-internal and public bridge to internal/provider/icon preserving
// provider's icon storage, SSRF-guarded fetch, favicon discovery, thumbnail
// scaling, and plugin icon caching APIs.
const (
	iconPrefix = icon.Prefix
	iconSide   = icon.IconSide
	// MaxIcon is the largest picture magpie keeps for a provider.
	MaxIcon = icon.MaxIcon
)

func local(host string) bool                    { return icon.LocalHost(host) }
func iconURL(raw string) (string, error)        { return icon.ValidateURL(raw) }
func IconDir() string                           { return icon.IconDir() }
func IconFile(name string) string               { return icon.IconFile(name) }
func StoreIcon(data []byte) (string, error)     { return icon.StoreIcon(data) }
func StoreIconFile(path string) (string, error) { return icon.StoreIconFile(path) }
func FetchIcon(ctx context.Context, rawURL string) (string, error) {
	return icon.FetchIcon(ctx, rawURL)
}
func setIconClient(fn func() *http.Client) func() { return icon.SetClient(fn) }
func guardClient() *http.Client                   { return icon.GuardClient() }
func iconIPs(host string, ips []net.IPAddr) ([]net.IPAddr, error) {
	return icon.FilterIPs(host, ips)
}
func publicIP(ip net.IP) bool { return icon.PublicIP(ip) }
func publicDial(ctx context.Context, dial func(context.Context, string, string) (net.Conn, error), network, addr string) (net.Conn, error) {
	return icon.PublicDial(ctx, dial, network, addr)
}
func fetchIcon(ctx context.Context, c *http.Client, u string) (string, error) {
	return icon.FetchWithClient(ctx, c, u)
}
func pruneIcons(f file) {
	icons := make([]string, 0, len(f.Providers))
	for _, p := range f.Providers {
		if p.Icon != "" {
			icons = append(icons, p.Icon)
		}
	}
	icon.PruneIcons(icons)
}

func FaviconFor(ctx context.Context, base, name string) (string, error) {
	return icon.FaviconFor(ctx, base, name)
}
func IconFromURL(ctx context.Context, raw, name, base string) (string, string, error) {
	return icon.IconFromURL(ctx, raw, name, base)
}
func iconFromURL(ctx context.Context, c *http.Client, raw, name string, check func(string) (string, error)) (string, string, error) {
	return icon.IconFromURLWithClient(ctx, c, raw, name, check)
}
func faviconSites(base string) ([]string, error) { return icon.FaviconSites(base) }
func favicon(ctx context.Context, c *http.Client, sites []string, name string, check func(string) (string, error)) (string, error) {
	return icon.FaviconWithClient(ctx, c, sites, name, check)
}

func IconServed(name string) (path, ctype string) { return icon.IconServed(name) }
func pruneSmallIcons()                            { icon.PruneSmallIcons() }

func PluginIcon(pp plugin.Provider) string { return icon.PluginIcon(pp) }
func MarketIcon(said string) string        { return icon.MarketIcon(said) }
func MarketPicture(said string) bool       { return icon.MarketPicture(said) }
func PluginOwnIcon(said string) string     { return icon.PluginOwnIcon(said) }
func RepoIcons(said []string, wait time.Duration) []string {
	return icon.RepoIcons(said, wait)
}
func keptPluginIcons() []string { return icon.KeptPluginIcons() }
func setFetchPluginIcon(fn func(context.Context, string) (string, error)) func() {
	return icon.SetFetchPluginIcon(fn)
}
func resetPluginIconCache()    { icon.ResetPluginIconCache() }
func pluginIconBusyCount() int { return icon.PluginIconBusyCount() }
func expirePluginIconSeen()    { icon.ExpirePluginIconSeen() }
