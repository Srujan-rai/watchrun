package tests

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/yourname/watchrun/internal/config"
)

// chdirTemp changes the working directory to a fresh temp dir for the duration
// of the test. Tests that use this must not call t.Parallel() because
// os.Chdir is process-wide.
func chdirTemp(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	orig, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(orig) })
}

// writeTempConfig writes content to a watchrun.yaml inside a fresh temp dir
// and returns the full path to that file.
func writeTempConfig(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "watchrun.yaml")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func noCLI() config.CLIOverrides { return config.CLIOverrides{} }

// ── YAML loading ────────────────────────────────────────────────────────────

func TestLoad_DefaultDebounce(t *testing.T) {
	p := writeTempConfig(t, "rules:\n  - pattern: \"**/*.go\"\n    run: echo ok\n")
	cfg, err := config.Load(p, noCLI())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Debounce != 500 {
		t.Errorf("expected default debounce 500, got %d", cfg.Debounce)
	}
}

func TestLoad_CustomDebounce(t *testing.T) {
	p := writeTempConfig(t, "debounce: 250\nrules:\n  - pattern: \"**/*.go\"\n    run: echo ok\n")
	cfg, err := config.Load(p, noCLI())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Debounce != 250 {
		t.Errorf("expected debounce 250, got %d", cfg.Debounce)
	}
}

func TestLoad_AllRuleFields(t *testing.T) {
	p := writeTempConfig(t, `
debounce: 100
rules:
  - pattern: "**/*.go"
    run: go test ./...
    cwd: ./src
    env:
      GO_ENV: test
      CGO_ENABLED: "0"
`)
	cfg, err := config.Load(p, noCLI())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cfg.Rules) != 1 {
		t.Fatalf("expected 1 rule, got %d", len(cfg.Rules))
	}
	r := cfg.Rules[0]
	if r.Pattern != "**/*.go" {
		t.Errorf("pattern: got %q", r.Pattern)
	}
	if r.Run != "go test ./..." {
		t.Errorf("run: got %q", r.Run)
	}
	if r.Cwd != "./src" {
		t.Errorf("cwd: got %q", r.Cwd)
	}
	// viper lowercases map keys; restoreEnvCase re-reads from raw YAML to fix that.
	if r.Env["GO_ENV"] != "test" {
		t.Errorf("GO_ENV not preserved; map = %v", r.Env)
	}
	if r.Env["CGO_ENABLED"] != "0" {
		t.Errorf("CGO_ENABLED not preserved; map = %v", r.Env)
	}
}

func TestLoad_RuleOptionalFieldsDefaultToZero(t *testing.T) {
	p := writeTempConfig(t, "rules:\n  - pattern: \"**/*.go\"\n    run: echo ok\n")
	cfg, err := config.Load(p, noCLI())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	r := cfg.Rules[0]
	if r.Cwd != "" {
		t.Errorf("expected empty cwd, got %q", r.Cwd)
	}
	if r.Env != nil {
		t.Errorf("expected nil env map, got %v", r.Env)
	}
}

func TestLoad_MultipleRules(t *testing.T) {
	p := writeTempConfig(t, `
rules:
  - pattern: "**/*.go"
    run: go test ./...
  - pattern: "**/*.js"
    run: node build.js
  - pattern: "**/*.css"
    run: npm run css
`)
	cfg, err := config.Load(p, noCLI())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cfg.Rules) != 3 {
		t.Fatalf("expected 3 rules, got %d", len(cfg.Rules))
	}
	want := []struct{ pattern, run string }{
		{"**/*.go", "go test ./..."},
		{"**/*.js", "node build.js"},
		{"**/*.css", "npm run css"},
	}
	for i, w := range want {
		if cfg.Rules[i].Pattern != w.pattern {
			t.Errorf("rules[%d].Pattern = %q, want %q", i, cfg.Rules[i].Pattern, w.pattern)
		}
		if cfg.Rules[i].Run != w.run {
			t.Errorf("rules[%d].Run = %q, want %q", i, cfg.Rules[i].Run, w.run)
		}
	}
}

func TestLoad_MissingExplicitFile_ReturnsError(t *testing.T) {
	_, err := config.Load("/nonexistent/path/watchrun.yaml", noCLI())
	if err == nil {
		t.Error("expected error for missing explicit config file, got nil")
	}
}

func TestLoad_NoFileNoCLI_ReturnsEmptyRules(t *testing.T) {
	// Change to a temp dir that has no watchrun.yaml so viper finds nothing.
	chdirTemp(t)

	cfg, err := config.Load("", noCLI())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cfg.Rules) != 0 {
		t.Errorf("expected empty rules, got %d", len(cfg.Rules))
	}
	if cfg.Debounce != 500 {
		t.Errorf("expected default debounce 500, got %d", cfg.Debounce)
	}
}

// ── CLI flag merging ─────────────────────────────────────────────────────────

func TestLoad_CLIPatternRunOverridesYAML(t *testing.T) {
	p := writeTempConfig(t, `
rules:
  - pattern: "**/*.go"
    run: go test ./...
  - pattern: "**/*.js"
    run: node build.js
`)
	cfg, err := config.Load(p, config.CLIOverrides{Pattern: "**/*.ts", Run: "tsc"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// CLI pattern+run replaces ALL yaml rules with a single ad-hoc rule.
	if len(cfg.Rules) != 1 {
		t.Fatalf("expected 1 rule after CLI override, got %d", len(cfg.Rules))
	}
	if cfg.Rules[0].Pattern != "**/*.ts" {
		t.Errorf("pattern: got %q, want **/*.ts", cfg.Rules[0].Pattern)
	}
	if cfg.Rules[0].Run != "tsc" {
		t.Errorf("run: got %q, want tsc", cfg.Rules[0].Run)
	}
}

func TestLoad_CLIOnlyNoFile_CreatesRule(t *testing.T) {
	chdirTemp(t)

	cfg, err := config.Load("", config.CLIOverrides{Pattern: "**/*.go", Run: "go build ./..."})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cfg.Rules) != 1 {
		t.Fatalf("expected 1 rule, got %d", len(cfg.Rules))
	}
	if cfg.Rules[0].Pattern != "**/*.go" || cfg.Rules[0].Run != "go build ./..." {
		t.Errorf("unexpected rule: %+v", cfg.Rules[0])
	}
}

func TestLoad_CLIPatternWithoutRun_ReturnsError(t *testing.T) {
	_, err := config.Load("", config.CLIOverrides{Pattern: "**/*.go"})
	if err == nil {
		t.Error("expected error when --pattern provided without --run")
	}
}

func TestLoad_CLIRunWithoutPattern_ReturnsError(t *testing.T) {
	_, err := config.Load("", config.CLIOverrides{Run: "go test ./..."})
	if err == nil {
		t.Error("expected error when --run provided without --pattern")
	}
}

func TestLoad_CLIDebounceOverridesYAML(t *testing.T) {
	p := writeTempConfig(t, "debounce: 200\nrules:\n  - pattern: \"**/*.go\"\n    run: echo ok\n")
	cfg, err := config.Load(p, config.CLIOverrides{DebounceMs: 999})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Debounce != 999 {
		t.Errorf("expected CLI debounce 999, got %d", cfg.Debounce)
	}
}

func TestLoad_CLIDebounceZero_DoesNotOverrideYAML(t *testing.T) {
	// DebounceMs == 0 means "not provided"; yaml value must survive.
	p := writeTempConfig(t, "debounce: 300\nrules:\n  - pattern: \"**/*.go\"\n    run: echo ok\n")
	cfg, err := config.Load(p, config.CLIOverrides{DebounceMs: 0})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Debounce != 300 {
		t.Errorf("expected yaml debounce 300, got %d", cfg.Debounce)
	}
}
