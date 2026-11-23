package agent

import "github.com/lovephilo/mini-magpie/internal/proc"

func (a *Agent) cliHeld() (held, known bool) {
	if a.Bin != "" && (binAt(a.Bin) != "" || proc.FindTool(a.Bin) != "") {
		return true, true
	}
	return false, true
}
