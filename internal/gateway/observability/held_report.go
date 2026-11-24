package observability

import (
	"bytes"
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lovephilo/mini-magpie/internal/appdir"
	"github.com/lovephilo/mini-magpie/internal/lazyre"
)

// A request magpie holds too long before routing it is stopped with a 504
// (giveUp), and what held it is written to a report of its own: the GUI
// app's log goes only to a stderr its user never sees, so the log alone
// can't be sent with a bug report. The report is a small file in HeldDir,
// the last heldKept of them kept, and the Routing page's row for the
// request copies it (Route.Held).
//
// What it holds: when, magpie's version and system, the method and path,
// the model asked for and the agent, how long it was held, each kind of
// wait magpie knew it was in and for how long, the body room's state, how
// many requests were in flight, and where every goroutine stood (function
// names and lines, no values). Never the request's body or headers.

// HeldKept is how many reports are kept, the newest.
const HeldKept = 5

// heldStacksMost bounds the stacks in one report.
const heldStacksMost = 128 << 10

// HeldDir is the folder the reports of held requests are saved in.
func HeldDir() string { return filepath.Join(appdir.Cache(), "held") }

// HeldWhere is HeldDir as the error says it: home as ~.
func HeldWhere() string {
	p := HeldDir()
	if home, err := os.UserHomeDir(); err == nil && home != "" && strings.HasPrefix(p, home+string(filepath.Separator)) {
		return "~" + p[len(home):]
	}
	return p
}

// heldName is a report's file name: held-<UTC time>-<nanoseconds>.txt, so
// names sort in the order written.
var heldName = lazyre.New(`^held-\d{8}-\d{6}-\d{9}\.txt$`)

// heldMu keeps two reports' writes and prunes apart, and heldLast is
// when the last was named.
var (
	heldMu   sync.Mutex
	heldLast time.Time
)

// WriteHeld saves report in HeldDir, through a temp file renamed into
// place, keeps the newest HeldKept, and answers its file name.
func WriteHeld(report string) (string, error) {
	heldMu.Lock()
	defer heldMu.Unlock()
	dir := HeldDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	// a clock coarser than a nanosecond (Windows') names two reports
	// alike: the later one is a nanosecond on
	now := time.Now().UTC().Round(0)
	if !now.After(heldLast) {
		now = heldLast.Add(time.Nanosecond)
	}
	heldLast = now
	name := fmt.Sprintf("held-%s-%09d.txt", now.Format("20060102-150405"), now.Nanosecond())
	tmp, err := os.CreateTemp(dir, ".held-*")
	if err != nil {
		return "", err
	}
	_, err = tmp.WriteString(report)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), filepath.Join(dir, name))
	}
	if err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	if es, err := os.ReadDir(dir); err == nil {
		var names []string
		for _, e := range es {
			if heldName.MatchString(e.Name()) {
				names = append(names, e.Name())
			}
		}
		slices.Sort(names)
		for len(names) > HeldKept {
			os.Remove(filepath.Join(dir, names[0]))
			names = names[1:]
		}
	}
	return name, nil
}

// HeldReport is the saved report named name, for the Routing page; a name
// that isn't a report's is refused, so nothing else in the folder or out
// of it is read.
func HeldReport(name string) (string, error) {
	if !heldName.MatchString(name) {
		return "", os.ErrNotExist
	}
	b, err := os.ReadFile(filepath.Join(HeldDir(), name))
	return string(b), err
}

// HeldReportParams carries the facts formatted into a held-request report.
type HeldReportParams struct {
	Status      int
	Version     string
	Serves      string
	Method      string
	Path        string
	Model       string
	Agent       string
	Held        time.Duration
	Where       string
	Waits       string
	BodyRead    string
	BodyHeld    int64
	BodyRoom    int64
	BodyWhy     string
	BodyWaiting int
	InFlight    int
	Own         HeldStack
}

// FormatHeldReport renders a held-request diagnostic report from p plus a
// bounded snapshot of all goroutines.
func FormatHeldReport(p HeldReportParams) string {
	var b strings.Builder
	fmt.Fprintf(&b, "magpie held a request before routing it, and stopped it with %d\n\n", p.Status)
	fmt.Fprintf(&b, "time: %s\n", time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&b, "magpie: %s (%s/%s, served by %s)\n", cmp.Or(p.Version, "dev"), runtime.GOOS, runtime.GOARCH, cmp.Or(p.Serves, "?"))
	fmt.Fprintf(&b, "request: %s %s\n", p.Method, p.Path)
	fmt.Fprintf(&b, "model: %s\n", cmp.Or(p.Model, "? (not read yet)"))
	fmt.Fprintf(&b, "agent: %s\n", p.Agent)
	fmt.Fprintf(&b, "held: %s,%s\n", p.Held, p.Where)
	fmt.Fprintf(&b, "known waits:%s\n", cmp.Or(strings.TrimPrefix(p.Waits, ";"), " none"))
	// the step that held it, by name, though it is no wait magpie knows
	// of: the first of magpie's own functions on its handler's stack
	fmt.Fprintf(&b, "stood at: %s\n", cmp.Or(p.Own.At, "? (its goroutine not found)"))
	// a slow body from a body that stopped coming: what had come, and
	// when the last of it did
	fmt.Fprintf(&b, "body read: %s\n", p.BodyRead)
	fmt.Fprintf(&b, "body room: %d of %d bytes held (%s), %d waiting\n", p.BodyHeld, p.BodyRoom, cmp.Or(p.BodyWhy, "unset"), p.BodyWaiting)
	fmt.Fprintf(&b, "requests in flight: %d\n", p.InFlight)
	if p.Own.Stack != "" {
		fmt.Fprintf(&b, "\nwhere this request stood:\n%s\n", p.Own.Stack)
	}
	fmt.Fprintf(&b, "\nwhere every goroutine stood:\n%s", HeldStacks())
	return b.String()
}

// heldStacksAt and heldStacksLast are the last dump of the goroutines for
// a report, and when: a burst of held requests takes one dump.
var (
	heldStacksMu   sync.Mutex
	heldStacksAt   time.Time
	heldStacksLast string
)

// HeldStacks is every goroutine's stack, alike ones counted once, at most
// heldStacksMost of it.
func HeldStacks() string {
	heldStacksMu.Lock()
	defer heldStacksMu.Unlock()
	if heldStacksLast != "" && time.Since(heldStacksAt) < 10*time.Second {
		return heldStacksLast
	}
	var b bytes.Buffer
	_ = pprof.Lookup("goroutine").WriteTo(&b, 1)
	if b.Len() > heldStacksMost {
		b.Truncate(heldStacksMost)
		b.WriteString("\n… (cut)\n")
	}
	heldStacksAt, heldStacksLast = time.Now(), b.String()
	return heldStacksLast
}

// HeldStack is where a held request's handler stood: its stack, with no
// values, and At, the first of magpie's own functions on it with what it
// waited in ("gateway.(*Server).serveAgent (sync.Mutex.Lock, 2 minutes)").
type HeldStack struct {
	Stack string
	At    string
}

// heldOwnMost bounds the dump HeldOwn looks for one goroutine in.
const heldOwnMost = 64 << 20

// heldModule is magpie's own functions' prefix.
const heldModule = "github.com/lovephilo/mini-magpie/internal/"

// heldArgs is a frame's argument words, and heldPC its pc offset: values,
// which a report never holds.
var (
	heldArgs = lazyre.New(`\([^()]*\)$`)
	heldPC   = lazyre.New(` \+0x[0-9a-f]+$`)
)

// GoroutineID is the calling goroutine's id, as its stack names it.
func GoroutineID() uint64 {
	var buf [64]byte
	n := runtime.Stack(buf[:], false)
	rest, ok := strings.CutPrefix(string(buf[:n]), "goroutine ")
	if !ok {
		return 0
	}
	id, _, _ := strings.Cut(rest, " ")
	v, _ := strconv.ParseUint(id, 10, 64)
	return v
}

// HeldOwn is where goroutine gid stands now; zero when it isn't found.
func HeldOwn(gid uint64) HeldStack {
	if gid == 0 {
		return HeldStack{}
	}
	buf := make([]byte, 1<<20)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) || len(buf) >= heldOwnMost {
			buf = buf[:n]
			break
		}
		buf = make([]byte, 2*len(buf))
	}
	return HeldOf(string(buf), gid)
}

// HeldOf is goroutine gid's stack in dump, every goroutine's as
// runtime.Stack writes them.
func HeldOf(dump string, gid uint64) HeldStack {
	head := fmt.Sprintf("goroutine %d [", gid)
	i := 0
	if !strings.HasPrefix(dump, head) {
		j := strings.Index(dump, "\n"+head)
		if j < 0 {
			return HeldStack{}
		}
		i = j + 1
	}
	block := dump[i:]
	if j := strings.Index(block, "\n\n"); j >= 0 {
		block = block[:j]
	}
	lines := strings.Split(strings.TrimRight(block, "\n"), "\n")
	state := ""
	if l := lines[0]; strings.HasSuffix(l, "]:") {
		state = l[len(head) : len(l)-2]
	}
	var out HeldStack
	for k, l := range lines {
		switch {
		case k == 0:
		case strings.HasPrefix(l, "\t"):
			l = heldPC.ReplaceAllString(l, "")
		default:
			l = heldArgs.ReplaceAllString(l, "")
			if fn, ok := strings.CutPrefix(l, heldModule); ok && out.At == "" && !strings.HasPrefix(l, "created by ") {
				out.At = fn
				if state != "" {
					out.At += " (" + state + ")"
				}
			}
		}
		lines[k] = l
	}
	out.Stack = strings.Join(lines, "\n")
	return out
}
