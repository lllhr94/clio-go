package main

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func under(path, root string) bool { return path == root || strings.HasPrefix(path, root+"/") }

func TestNodeImportBoundaries(t *testing.T) {
	const upstream = "github.com/sky-valley/pi"
	const ui = "github.com/egoist/mygo"
	const adapter = "internal/agent/pi"
	// Parse platform-specific source too. Independent probe modules are not
	// linked into the node. The root is the reading probe; cmd/clio is the client.
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != "." {
				if strings.HasPrefix(d.Name(), ".") || d.Name() == "vendor" {
					return filepath.SkipDir
				}
				if _, e := os.Stat(filepath.Join(path, "go.mod")); e == nil {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		dir := filepath.ToSlash(filepath.Dir(path))
		for _, spec := range f.Imports {
			name, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			if under(name, upstream) && dir != adapter {
				t.Errorf("%s imports %s outside the engine adapter", path, name)
			}
			if under(name, ui) && dir != "." && !under(dir, "cmd/clio") {
				t.Errorf("%s imports UI package %s", path, name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// A helper dependency must not pull MyGo into the node transitively.
	out, err := exec.Command("go", "list", "-deps", "./internal/...", "./cmd/clio-session").CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %s: %v", out, err)
	}
	for _, name := range strings.Fields(string(out)) {
		if under(name, ui) {
			t.Errorf("node links %s", name)
		}
	}
}
