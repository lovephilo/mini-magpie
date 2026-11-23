package settings

// KeepOwn puts back cur's settings that are this computer's own, which a
// sync or a restored backup never brings from another: the window's size,
// place and whether it was maximised, the proxy (and plugin downloads'), the gateway's port, whether it
// is shared on the local network and the addresses let in to it, the
// address Claude Desktop is pointed at (DesktopGateway), what
// its MCP router says of itself, what this magpie is called (Name), the Dock, gateway mode,
// whether agents' sign-ins are read, when allowances are read, the terminal app a session resumes
// in, the quick panel's shortcut, whether the local masking model is on
// (it is downloaded on this computer alone),
// whether every agent's telemetry is off (in this computer's files),
// and what the menu bar or tray shows beside magpie's icon (yoooo on
// Discord: usage turned off on a Mac came back from a Windows box that
// shows it; Lullaby: sharing turned on at home came on at work).
func (s *Settings) KeepOwn(cur Settings) {
	s.GatewayConversations = cur.GatewayConversations
	s.SessionReads = cur.SessionReads
	s.UIFont, s.CodeFont = cur.UIFont, cur.CodeFont
	s.Window, s.Proxy, s.Port, s.Dock, s.DockWindow, s.Lightweight = cur.Window, cur.Proxy, cur.Port, cur.Dock, cur.DockWindow, cur.Lightweight
	s.DockNever, s.DockSettled = cur.DockNever, cur.DockSettled
	s.ProxyCustom, s.Proxies, s.ProxyNames = cur.ProxyCustom, cur.Proxies, cur.ProxyNames
	s.PluginProxy, s.PluginProxyCustom = cur.PluginProxy, cur.PluginProxyCustom
	s.UpdateProxy, s.UpdateProxyCustom = cur.UpdateProxy, cur.UpdateProxyCustom
	s.UpdateSource = cur.UpdateSource
	s.WindowMaximised, s.KeepAwake, s.KeepAwakeDisplay = cur.WindowMaximised, cur.KeepAwake, cur.KeepAwakeDisplay
	s.WindowAt, s.OnTop = cur.WindowAt, cur.OnTop
	s.TrayUsages, s.TrayUsage, s.TrayUsageEvery, s.TrayNoLogos, s.TrayNoBird, s.TrayPace, s.TrayNoCost = cur.TrayUsages, cur.TrayUsage, cur.TrayUsageEvery, cur.TrayNoLogos, cur.TrayNoBird, cur.TrayPace, cur.TrayNoCost
	s.TrayWindows, s.TrayNoNumber, s.TrayCurrency = cur.TrayWindows, cur.TrayNoNumber, cur.TrayCurrency
	s.GatewayMode = cur.GatewayMode
	s.QuotaReads = cur.QuotaReads
	s.NoAccountDiscovery = cur.NoAccountDiscovery
	s.LAN, s.AllowIPs, s.MTLS, s.HTTPS = cur.LAN, cur.AllowIPs, cur.MTLS, cur.HTTPS
	s.RouterNote, s.RouterAllTools, s.RouterNoCode = cur.RouterNote, cur.RouterAllTools, cur.RouterNoCode
	s.Name = cur.Name // what this magpie is called
	s.FetchPrivate = cur.FetchPrivate
	s.SessionTerminal = cur.SessionTerminal
	s.CodexOpen = cur.CodexOpen
	s.PanelShortcut = cur.PanelShortcut
	s.RedactModel, s.RedactModelName, s.RedactModelScore = cur.RedactModel, cur.RedactModelName, cur.RedactModelScore
	s.RedactModelOff, s.RedactModelAuto = cur.RedactModelOff, cur.RedactModelAuto
	s.RedactModelDir = cur.RedactModelDir // a folder of this computer's
	s.RequestArchiveLocal, s.RequestArchiveLocalMB = cur.RequestArchiveLocal, cur.RequestArchiveLocalMB
	s.AgentsHere = cur.AgentsHere
	// the agents' telemetry is in this computer's files, turned off by
	// this computer's switch
	s.AgentTelemetryOff = cur.AgentTelemetryOff
}
