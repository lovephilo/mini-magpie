package transport

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/lovephilo/mini-magpie/internal/appdir"
)

// ListeningFile is the file in magpie's config folder where the process
// serving the gateway writes where it listens and who it is, for a command
// run in another shell to find it (ljlwlcz on X: a systemd service had
// MAGPIE_ADDR=0.0.0.0:10100, and `magpie healthcheck` and `magpie update`
// run without it looked at 3425), and for a watchdog to read, which can't
// tell magpie.exe tray and magpie.exe mcp image apart by name.
const ListeningFile = "gateway.json"

// Listening is what that file holds.
type Listening struct {
	// Addr is the address the gateway listens on, as the listener has it
	// (0.0.0.0:10100)
	Addr string `json:"addr"`
	// Pid and Serves say which process: how it was started (app, tray, web,
	// serve or tui)
	Pid     int    `json:"pid"`
	Serves  string `json:"serves"`
	Version string `json:"version"`
	Started string `json:"started"`
	// Host is the machine's name, a pod's in Kubernetes: two pods on one
	// volume (a rolling update) each run magpie as pid 1, so the pid alone
	// doesn't say the file is this process's
	Host string `json:"host,omitempty"`
}

// podName is this machine's (or pod's) name, "" when it can't be read.
var podName = func() string { h, _ := os.Hostname(); return h }()

// PodName returns this machine's or pod's hostname ("" when unknown).
func PodName() string { return podName }

// ListeningPath is where the file is.
func ListeningPath() string { return filepath.Join(appdir.Config(), ListeningFile) }

var processStart = time.Now()

// RecordListening writes where this process listens, through a temp file
// renamed over the old one: a command reading it never sees half of it.
// Best effort; without the file a command looks at the address it knows.
func RecordListening(addr net.Addr, serves, version string) {
	if addr == nil {
		return
	}
	b, err := json.Marshal(OwnListening(addr.String(), serves, version))
	if err != nil {
		return
	}
	p := ListeningPath()
	if os.MkdirAll(filepath.Dir(p), 0o700) != nil {
		return
	}
	// a temp file of its own: named by the pid, another pod's magpie, pid
	// 1 too, wrote the same one meanwhile
	f, err := os.CreateTemp(filepath.Dir(p), ListeningFile+".*.tmp")
	if err != nil {
		return
	}
	tmp := f.Name()
	_, werr := f.Write(b)
	if cerr := f.Close(); werr != nil || cerr != nil || os.Chmod(tmp, 0o600) != nil || os.Rename(tmp, p) != nil {
		os.Remove(tmp)
	}
}

// OwnListening is the file's content for this process listening on addr.
func OwnListening(addr, serves, version string) Listening {
	return Listening{Addr: addr, Pid: os.Getpid(), Serves: serves, Version: version, Started: processStart.UTC().Format(time.RFC3339), Host: podName}
}

// mine says l was written by this process: its pid, start and machine.
// One from before Host was written has none, and is judged by the rest.
func (l Listening) mine() bool {
	return l.Pid == os.Getpid() && l.Started == processStart.UTC().Format(time.RFC3339) && (l.Host == "" || l.Host == podName)
}

// ForgetListening removes the file when it is this process's: one that took
// the gateway over (handover.go), or a pod on the same volume, has written
// its own by then.
func ForgetListening() {
	if l, ok := ReadListening(); ok && l.mine() {
		os.Remove(ListeningPath())
	}
}

// ReadListening reads the file; ok is false when there is none or it
// doesn't parse, which says nothing about whether a gateway runs.
func ReadListening() (Listening, bool) {
	var l Listening
	b, err := os.ReadFile(ListeningPath())
	if err != nil || json.Unmarshal(b, &l) != nil || l.Addr == "" || l.Pid <= 0 {
		return Listening{}, false
	}
	if _, _, err := net.SplitHostPort(l.Addr); err != nil {
		return Listening{}, false
	}
	return l, true
}

// LoopbackURL is the URL a program on this computer reaches addr at: a
// gateway on every interface is reached on loopback.
func LoopbackURL(addr string) string {
	if h, p, err := net.SplitHostPort(addr); err == nil && (h == "" || net.ParseIP(h) != nil && net.ParseIP(h).IsUnspecified()) {
		addr = net.JoinHostPort("127.0.0.1", p)
	}
	return "http://" + addr
}
