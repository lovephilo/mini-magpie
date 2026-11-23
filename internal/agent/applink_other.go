//go:build !windows && !(darwin && cgo)

package agent

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/lovephilo/mini-magpie/internal/appdir"
	"github.com/lovephilo/mini-magpie/internal/proc"
)

// systemLinkHandler asks xdg-mime which desktop entry opens scheme's
// links, as xdg-open does, and looks for that entry and its program. No xdg-mime, or a failed query, is unknown,
// and so is KDE's empty answer: kde-open reads KDE's own service cache,
// which can know a handler xdg-mime's lookup doesn't.
func systemLinkHandler(scheme string) (string, bool, error) {
	if runtime.GOOS == "darwin" {
		return "", false, errors.New("no launch services without cgo")
	}
	kde := strings.Contains(strings.ToUpper(appdir.Getenv("XDG_CURRENT_DESKTOP")), "KDE")
	tool := proc.FindTool("xdg-mime")
	if tool == "" {
		return "", false, errors.New("no xdg-mime")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := proc.CommandContext(ctx, tool, "query", "default", "x-scheme-handler/"+scheme).Output()
	if err != nil {
		return "", false, err
	}
	if name := strings.TrimSpace(string(out)); name != "" {
		return desktopHandler(name, xdgDataDirs())
	}
	if kde {
		return "", false, errors.New("xdg-mime: no answer under KDE")
	}
	return "", false, nil
}

// xdgDataDirs are the folders whose applications/ hold desktop entries,
// the user's first, as xdg-open reads them.
func xdgDataDirs() []string {
	data := appdir.Getenv("XDG_DATA_HOME")
	if data == "" {
		if home, err := os.UserHomeDir(); err == nil {
			data = filepath.Join(home, ".local", "share")
		}
	}
	dirs := []string{data}
	sys := os.Getenv("XDG_DATA_DIRS")
	if sys == "" {
		sys = "/usr/local/share:/usr/share"
	}
	for _, d := range filepath.SplitList(sys) {
		if filepath.IsAbs(d) {
			dirs = append(dirs, d)
		}
	}
	return dirs
}

// desktopArgs is the command line a desktop entry's Exec gives for link,
// its program not looked for yet; nil with no Exec.
func desktopArgs(entry, link string) []string {
	line := ""
	in := false
	for _, l := range strings.Split(entry, "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") {
			in = l == "[Desktop Entry]"
			continue
		}
		if k, v, ok := strings.Cut(l, "="); in && ok && strings.TrimSpace(k) == "Exec" {
			line = strings.TrimSpace(v)
			break
		}
	}
	var argv []string
	var arg strings.Builder
	has, quoted, gaveURL := false, false, false
	for i := 0; i < len(line); i++ {
		switch c := line[i]; {
		case quoted && c == '\\' && i+1 < len(line):
			i++
			arg.WriteByte(line[i])
		case c == '"':
			quoted, has = !quoted, true
		case !quoted && (c == ' ' || c == '\t'):
			if has {
				argv = append(argv, arg.String())
			}
			arg.Reset()
			has = false
		case c == '%' && i+1 < len(line):
			i++
			switch line[i] {
			case '%':
				arg.WriteByte('%')
				has = true
			case 'u', 'U':
				arg.WriteString(link)
				has, gaveURL = true, true
			}
		default:
			arg.WriteByte(c)
			has = true
		}
	}
	if has {
		argv = append(argv, arg.String())
	}
	if len(argv) == 0 {
		return nil
	}
	if !gaveURL {
		argv = append(argv, link)
	}
	return argv
}

// desktopHandler is the program the desktop entry name runs, looked for
// in dirs' applications/ as xdg-open does.
func desktopHandler(name string, dirs []string) (exe string, found bool, err error) {
	if !strings.HasSuffix(name, ".desktop") || strings.ContainsAny(name, "/\\") {
		return "", true, nil
	}
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		for _, rel := range entryPaths(name) {
			path := filepath.Join(dir, "applications", rel)
			b, rerr := os.ReadFile(path)
			if errors.Is(rerr, fs.ErrNotExist) {
				continue
			}
			if rerr != nil {
				return "", false, rerr
			}
			argv := desktopArgs(string(b), "")
			if len(argv) == 0 {
				// no Exec: xdg-open passes it by, as with none
				return path, true, nil
			}
			if filepath.IsAbs(argv[0]) {
				return argv[0], true, nil
			}
			if p, lerr := proc.LookPath(argv[0]); lerr == nil {
				return p, true, nil
			}
			return "", false, nil
		}
	}
	if len(dirs) == 0 || dirs[0] == "" {
		return "", false, nil
	}
	return filepath.Join(dirs[0], "applications", name), true, nil
}

// entryPaths are where under applications/ an entry's id can be: the
// id itself, or with its dashes standing for subfolders (kde-foo.desktop
// as kde/foo.desktop), as the Desktop Entry Specification names them.
func entryPaths(id string) []string {
	paths := []string{id}
	for i := 0; i < len(id); i++ {
		if id[i] == '-' {
			paths = append(paths, filepath.Join(strings.ReplaceAll(id[:i], "-", "/"), id[i+1:]))
		}
	}
	return paths
}
