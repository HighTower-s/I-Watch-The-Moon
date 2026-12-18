// Package archtest enforces Principle IX: core depends on interfaces, not on adapters.
package archtest

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func forbidden(path string) bool {
	return path == "net/http" || strings.HasPrefix(path, "net/http/") ||
		path == "modernc.org/sqlite" || strings.HasPrefix(path, "modernc.org/sqlite/") ||
		path == "moon/internal/adapters" || strings.HasPrefix(path, "moon/internal/adapters/")
}

// violations lists "file: import" for every forbidden import under root.
func violations(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			if path, _ := strconv.Unquote(imp.Path.Value); forbidden(path) {
				out = append(out, p+": "+path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestCoreImports(t *testing.T) {
	if v := violations(t, filepath.Join("..", "core")); len(v) > 0 {
		t.Fatalf("core must not import net/http, modernc.org/sqlite or adapters:\n%s", strings.Join(v, "\n"))
	}
}

// The check itself must catch each forbidden import.
func TestCoreImportsDetects(t *testing.T) {
	dir := t.TempDir()
	src := "package x\nimport (\n_ \"net/http\"\n_ \"modernc.org/sqlite\"\n_ \"moon/internal/adapters/bitkub\"\n_ \"fmt\"\n)\n"
	if err := os.WriteFile(filepath.Join(dir, "x.go"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := len(violations(t, dir)); got != 3 {
		t.Fatalf("want 3 violations, got %d", got)
	}
}
