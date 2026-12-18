// Package archtest enforces Principle IX: core depends on interfaces, not on adapters.
package archtest

import (
	"os/exec"
	"strings"
	"testing"
)

func forbidden(path string) bool {
	return path == "net/http" || strings.HasPrefix(path, "net/http/") ||
		path == "modernc.org/sqlite" || strings.HasPrefix(path, "modernc.org/sqlite/") ||
		path == "moon/internal/adapters" || strings.HasPrefix(path, "moon/internal/adapters/")
}

// violations lists every forbidden package among the direct and transitive dependencies (tests included)
// of the given go list patterns, which are relative to the backend module.
func violations(t *testing.T, patterns ...string) []string {
	t.Helper()
	cmd := exec.Command("go", append([]string{"list", "-deps", "-test", "-f", "{{.ImportPath}}"}, patterns...)...)
	cmd.Dir = "../.."
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list %v: %v", patterns, err)
	}
	var bad []string
	for _, p := range strings.Fields(string(out)) {
		if forbidden(p) {
			bad = append(bad, p)
		}
	}
	return bad
}

func TestCoreImports(t *testing.T) {
	if v := violations(t, "./internal/core/..."); len(v) > 0 {
		t.Fatalf("core must not depend on net/http, modernc.org/sqlite or adapters:\n%s", strings.Join(v, "\n"))
	}
}

// The check itself must catch a direct import and one that arrives through another package.
func TestCoreImportsDetects(t *testing.T) {
	if v := violations(t, "./internal/archtest/testdata/direct"); len(v) == 0 {
		t.Error("direct net/http import not detected")
	}
	if v := violations(t, "./internal/archtest/testdata/indirect"); len(v) == 0 {
		t.Error("transitive import not detected")
	}
}
