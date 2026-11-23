package hook_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// allowedTestSeams lists the remaining exported package-level func variables
// that have zero production cross-package writers and exist strictly as
// default-implemented test seams (clocks, paths, environment toggles).
// Adding any new exported mutable package-level func variable under internal/
// or plugins/ fails this test; use internal/hook.Slot[F] behind a typed Set*
// setter instead.
var allowedTestSeams = map[string]bool{
	"internal/access.Now":               true,
	"internal/maskrec.Dir":              true,
	"internal/memdistill.Path":          true,
	"internal/memembed.Root":            true,
	"internal/memembed.StatePath":       true,
	"internal/memory.Path":              true,
	"internal/oidc.Now":                 true,
	"internal/settings.DefaultTextSize": true,
	"internal/source.China":             true,
	"internal/usage.Clock":              true,
	"internal/usage.LogCalls":           true,
}

func TestNoExportedMutableFuncGlobals(t *testing.T) {
	root := filepath.Join("..", "..")
	fset := token.NewFileSet()
	found := map[string]string{}

	for _, dir := range []string{"internal", "plugins"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "testdata" || d.Name() == "node_modules" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			file, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				t.Fatalf("parse %s: %v", path, err)
			}
			relDir, err := filepath.Rel(root, filepath.Dir(path))
			if err != nil {
				return err
			}
			pkgPath := filepath.ToSlash(relDir)
			for _, decl := range file.Decls {
				gd, ok := decl.(*ast.GenDecl)
				if !ok || gd.Tok != token.VAR {
					continue
				}
				for _, spec := range gd.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					for i, name := range vs.Names {
						if !name.IsExported() {
							continue
						}
						if isFuncVar(vs, i) {
							key := pkgPath + "." + name.Name
							pos := fset.Position(name.Pos())
							found[key] = pos.String()
						}
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}

	var unexpected []string
	for key, pos := range found {
		if !allowedTestSeams[key] {
			unexpected = append(unexpected, key+" ("+pos+")")
		}
	}
	slices.Sort(unexpected)
	if len(unexpected) > 0 {
		t.Errorf("exported mutable package-level func globals forbidden (use hook.Slot[F] + Set*):\n  %s",
			strings.Join(unexpected, "\n  "))
	}

	var stale []string
	for key := range allowedTestSeams {
		if _, ok := found[key]; !ok {
			stale = append(stale, key)
		}
	}
	slices.Sort(stale)
	if len(stale) > 0 {
		t.Errorf("stale entries in allowedTestSeams (remove them):\n  %s",
			strings.Join(stale, "\n  "))
	}
}

func isFuncVar(vs *ast.ValueSpec, idx int) bool {
	if _, ok := vs.Type.(*ast.FuncType); ok {
		return true
	}
	if idx < len(vs.Values) {
		switch v := vs.Values[idx].(type) {
		case *ast.FuncLit:
			return true
		case *ast.SelectorExpr:
			// e.g. var Clock = time.Now
			if id, ok := v.X.(*ast.Ident); ok && id.Name == "time" && v.Sel.Name == "Now" {
				return true
			}
		}
	}
	return false
}
