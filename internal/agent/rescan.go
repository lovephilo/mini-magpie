package agent

import (
	"github.com/lovephilo/mini-magpie/internal/proc"
)

// Rescan forgets what was found of the agents on this machine a while ago,
// so the next read of them looks again at once: the reader asked for it with
// the Agents page's refresh (#844), having just installed an agent, or
// removed one, or changed its settings outside magpie. What is read from an
// agent's files every time needs nothing forgotten; these are the answers
// kept for a while because asking was slow (such as the installed apps), and where each command was found on PATH (proc.LookPath).
func Rescan() {
	proc.Forget()
	forgetLooks() // a profile made since shows by its name

	// where updates come from is asked again, too: a version published
	// after magpie started showed no update until the memo ran out (#4980)
	latests.expireAll()

}
