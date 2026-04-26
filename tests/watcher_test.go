package tests

import (
	"path/filepath"
	"testing"
)

// matchesPattern mirrors the unexported watcher.matchesPattern so the logic
// can be unit-tested without exporting it.
func matchesPattern(name, pattern string) bool {
	if len(pattern) > 3 && pattern[:3] == "**/" {
		base := filepath.Base(name)
		ok, _ := filepath.Match(pattern[3:], base)
		return ok
	}
	ok, _ := filepath.Match(pattern, name)
	return ok
}

func TestMatchesPattern(t *testing.T) {
	cases := []struct {
		file    string
		pattern string
		want    bool
		label   string
	}{
		// ── **/ recursive glob ───────────────────────────────────────────────
		{"src/main.go", "**/*.go", true, "go file in subdir"},
		{"src/deep/pkg/file.go", "**/*.go", true, "go file deeply nested"},
		{"main.go", "**/*.go", true, "go file at root"},
		{"src/main.js", "**/*.go", false, "js file vs go pattern"},
		{"index.html", "**/*.go", false, "html file vs go pattern"},
		{"app.css", "**/*.css", true, "css file"},
		{"src/styles/app.css", "**/*.css", true, "css file in subdir"},

		// Test-file suffix pattern — common Go use case.
		{"foo_test.go", "**/*_test.go", true, "test file at root"},
		{"pkg/foo_test.go", "**/*_test.go", true, "test file in subdir"},
		{"pkg/foo.go", "**/*_test.go", false, "non-test file vs test pattern"},

		// Hidden files still match by extension.
		{".hidden.go", "**/*.go", true, "hidden go file"},
		{"src/.hidden.go", "**/*.go", true, "hidden go file in subdir"},

		// Exact filename via **/.
		{"Makefile", "**/Makefile", true, "Makefile at root"},
		{"scripts/Makefile", "**/Makefile", true, "Makefile in subdir"},
		{"scripts/GNUmakefile", "**/Makefile", false, "different filename vs Makefile"},

		// Catch-all recursive pattern.
		{"any/path/file.xyz", "**/*", true, "catch-all matches any file"},
		{"file.xyz", "**/*", true, "catch-all matches root file"},

		// ── Plain (non-recursive) glob ───────────────────────────────────────
		// * does not cross directory separators in filepath.Match.
		{"main.go", "*.go", true, "plain glob matches root file"},
		{"src/main.go", "*.go", false, "plain glob does not cross /"},

		// Single-level subdir glob.
		{"src/foo.go", "src/*.go", true, "single-level subdir glob matches"},
		{"src/sub/foo.go", "src/*.go", false, "single-level glob does not recurse"},
		{"other/foo.go", "src/*.go", false, "wrong subdir"},

		// Exact filename without wildcard.
		{"Makefile", "Makefile", true, "exact filename match"},
		{"src/Makefile", "Makefile", false, "exact filename in subdir does not match"},
	}

	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			got := matchesPattern(tc.file, tc.pattern)
			if got != tc.want {
				t.Errorf("matchesPattern(%q, %q) = %v, want %v",
					tc.file, tc.pattern, got, tc.want)
			}
		})
	}
}
