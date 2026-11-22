package provider

// PassesUserAgent says a request to p goes with the User-Agent of the agent
// that sent it (#1851): p is a key+URL provider, and the user didn't set
// it to go as magpie (MagpieUserAgent). A signed-in account and a
// plugin's provider sign as their own client, and a Remote magpie sees
// magpie's User-Agent.
func (p Provider) PassesUserAgent() bool {
	return !p.MagpieUserAgent && p.Account == nil && !p.OwnClient()
}

// OwnClient reports whether requests use magpie's own User-Agent.
func (p Provider) OwnClient() bool { return p.IsRemoteMagpie() }
