package transport

import (
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
)

var (
	memEnvMu sync.RWMutex
	memGOOS  = runtime.GOOS
	memRoot  = "/"
)

// MemEnv returns the current OS name and filesystem root used for memory limit
// detection.
func MemEnv() (goos, root string) {
	memEnvMu.RLock()
	defer memEnvMu.RUnlock()
	return memGOOS, memRoot
}

// SetMemEnv overrides the OS name and root directory used by MemLimit/MemOwn
// in tests and returns a restore function.
func SetMemEnv(goos, root string) func() {
	memEnvMu.Lock()
	prevGOOS, prevRoot := memGOOS, memRoot
	memGOOS, memRoot = goos, root
	memEnvMu.Unlock()
	return func() {
		memEnvMu.Lock()
		memGOOS, memRoot = prevGOOS, prevRoot
		memEnvMu.Unlock()
	}
}

// MemOwn says MemLimit reads this computer, so where it reads nothing
// the computer's memory may stand in. A test's root is not this computer
// even when it names this computer's system: such a root, holding
// nothing, read the test machine's own memory as its own (#5118, on Linux
// CI and WSL).
func MemOwn() bool {
	goos, root := MemEnv()
	return goos == runtime.GOOS && root == "/"
}

// MemLimit is the memory magpie's processes may use, in bytes, and where
// that is said; 0 when not known.
func MemLimit(goos, root string) (int64, string) {
	if goos != "linux" {
		return 0, ""
	}
	var limit int64
	var why string
	least := func(n int64, from string) {
		if n > 0 && (limit == 0 || n < limit) {
			limit, why = n, from
		}
	}
	if b, err := os.ReadFile(filepath.Join(root, "proc/meminfo")); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if f := strings.Fields(line); len(f) >= 2 && f[0] == "MemTotal:" {
				if kb, err := strconv.ParseInt(f[1], 10, 64); err == nil {
					least(kb<<10, "MemTotal")
				}
			}
		}
	}
	b, err := os.ReadFile(filepath.Join(root, "proc/self/cgroup"))
	if err != nil {
		return limit, why
	}
	cgroups := filepath.Join(root, "sys/fs/cgroup")
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		parts := strings.SplitN(line, ":", 3)
		if len(parts) != 3 {
			continue
		}
		switch {
		case parts[0] == "0" && parts[1] == "":
			// v2: this cgroup's limits and every one above it. The
			// cgroup path is a "/" path whatever the host reads it on,
			// so the walk is path's: filepath's root is "\" on Windows,
			// where dir never read "/" and the loop never ended (#4113).
			for dir := path.Clean("/" + parts[2]); ; dir = path.Dir(dir) {
				for _, name := range []string{"memory.max", "memory.high"} {
					if n, ok := readLimit(filepath.Join(cgroups, dir, name)); ok {
						least(n, "cgroup "+path.Join(dir, name))
					}
				}
				if dir == "/" {
					break
				}
			}
		case slices.Contains(strings.Split(parts[1], ","), "memory"):
			// v1: the memory controller's group, or the container's root
			// where the host's path isn't mounted
			for _, dir := range []string{filepath.Join(cgroups, "memory", parts[2]), filepath.Join(cgroups, "memory")} {
				if n, ok := readLimit(filepath.Join(dir, "memory.limit_in_bytes")); ok {
					least(n, "cgroup memory.limit_in_bytes")
					break
				}
			}
		}
	}
	return limit, why
}

// readLimit is a cgroup memory limit file's bytes; "max", a file not
// there or not read, is none.
func readLimit(path string) (int64, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	n, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}
