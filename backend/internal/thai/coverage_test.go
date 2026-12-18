package thai

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"moon/internal/domain"
)

// Every error code the Go code can send to the UI has Thai text: literal codes passed to writeError, thai.Must or
// thai.Text anywhere in the backend, every mismatch kind, and every check.
func TestEveryCodeInTheCodeHasThai(t *testing.T) {
	lit := regexp.MustCompile(`(?:writeError\([^,]+,[^,]+,|thai\.Must\(|thai\.Text\()\s*"([^"]+)"\s*\)`) // whole-literal codes only
	codes := map[string]string{}
	err := filepath.WalkDir("..", func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, m := range lit.FindAllStringSubmatch(string(b), -1) {
			codes[m[1]] = p
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) < 10 {
		t.Fatalf("scan found only %d codes; the pattern no longer matches the code", len(codes))
	}
	for _, k := range []domain.MismatchKind{domain.MismatchStatusDiffers, domain.MismatchUnknownOnBitkub, domain.MismatchMissingOnBitkub, domain.MismatchAppearedAfterAbandon} {
		codes["mismatch_"+string(k)] = "domain"
	}
	for _, c := range []string{"user_abandoned", "not_abandonable"} {
		codes[c] = "execution, httpapi"
	}
	for c, where := range codes {
		if s, ok := Text(c); !ok || !hasThai(s) {
			t.Errorf("code %q (%s) has no Thai text", c, where)
		}
	}
}

func TestUnmappedBitkubCodeKeepsTheRawCode(t *testing.T) {
	if s := Must("bitkub_Z9999-CW"); !hasThai(s) || !strings.Contains(s, "Z9999-CW") {
		t.Fatalf("fallback = %q", s)
	}
}

// UI text in web/app is Thai: every JSX text node with Latin letters must be in the allow list of names and units.
func TestWebTextIsThai(t *testing.T) {
	allowed := regexp.MustCompile(`\b(?:THB|Bitkub|Limit|I Watch The Moon|API|key|secret|IP|whitelist)\b`)
	text := regexp.MustCompile(`>([^<>{}();=]*[A-Za-z][^<>{}();=]*)<`) // JSX text, not TypeScript generics
	root := filepath.Join("..", "..", "..", "web", "app")
	files := 0
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".tsx") {
			return err
		}
		files++
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, m := range text.FindAllStringSubmatch(string(b), -1) {
			s := strings.TrimSpace(allowed.ReplaceAllString(m[1], ""))
			if regexp.MustCompile(`[A-Za-z]`).MatchString(s) && !hasThai(m[1]) {
				t.Errorf("%s: English UI text %q", p, strings.TrimSpace(m[1]))
			}
		}
		return nil
	})
	if err != nil || files == 0 {
		t.Fatalf("scanned %d files: %v", files, err)
	}
}
