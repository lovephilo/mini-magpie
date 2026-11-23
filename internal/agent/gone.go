package agent

import "github.com/lovephilo/mini-magpie/internal/proc"

func (a *Agent) cliHeld() (held, known bool) {
	if a.Bin != "" && (a.binsOwn(binAt(a.Bin)) || a.binsOwn(proc.FindTool(a.Bin))) {
		return true, true
	}
	if a.sign != nil && a.sign() {
		return true, true
	}
	return false, true
}
