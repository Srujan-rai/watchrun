# watchrun

A file-watcher that runs commands when files change. Define rules in
`watchrun.yaml` or pass flags directly — each rule maps a glob pattern to a
shell command. Events are debounced so rapid saves trigger only one run.

```
~ changed: internal/runner/runner.go
✓ PASS  go test ./...  1.24s
```

---

## Install

**Requires Go 1.23+.**

```bash
go install github.com/srujan-rai/watchrun@latest
```

Or build from source:

```bash
git clone https://github.com/srujan-rai/watchrun
cd watchrun
go build -o watchrun .
```

---

## Usage

### Config file (recommended)

Place `watchrun.yaml` in your project root and run:

```bash
watchrun
```

### Inline flags

```bash
# Watch all Go files and run tests on change
watchrun --pattern "**/*.go" --run "go test ./..."

# Custom debounce (ms) and config file
watchrun --config ./configs/watchrun.yaml --debounce 300

# Run each rule's command once, then exit
watchrun --once

# Show matched file events and debounce resets
watchrun --verbose
```

### All flags

| Flag | Default | Description |
|---|---|---|
| `--config` | `watchrun.yaml` | Path to config file |
| `--pattern` | — | Glob pattern to watch (requires `--run`) |
| `--run` | — | Shell command to run on match (requires `--pattern`) |
| `--debounce` | `500` | Quiet period in ms before running; overrides yaml |
| `--once` | `false` | Run each rule once immediately, then exit |
| `--verbose` | `false` | Log every matched event and debounce reset |

`--pattern` and `--run` must be used together. When both are provided they
replace all rules in the config file with a single ad-hoc rule.

---

## watchrun.yaml reference

```yaml
# Milliseconds of silence required after the last matching event before the
# command is run. Resets on every new matching event within the window.
# Default: 500
debounce: 500

rules:
  - pattern: "**/*.go"       # Glob pattern (required)
    run: "go test ./..."     # Shell command (required, run via sh -c)
    cwd: "."                 # Working directory for the command (optional)
    env:                     # Extra environment variables (optional)
      GO_ENV: dev            # Merged with the parent process environment;
      CGO_ENABLED: "0"       # rule vars take precedence over inherited ones.
```

### `pattern`

Glob patterns follow `filepath.Match` rules with one extension: patterns
beginning with `**/` match the file's **base name** at any depth.

| Pattern | Matches | Does not match |
|---|---|---|
| `**/*.go` | `main.go`, `pkg/util.go`, `a/b/c.go` | `main.js` |
| `**/*_test.go` | `foo_test.go`, `pkg/foo_test.go` | `foo.go` |
| `**/Makefile` | `Makefile`, `scripts/Makefile` | `GNUmakefile` |
| `**/*` | every file at any depth | — |
| `*.go` | `main.go` (root only) | `pkg/main.go` |
| `src/*.go` | `src/main.go` | `src/pkg/main.go` |

Hidden files (`.hidden.go`) match extension patterns normally.

### `run`

Executed as `sh -c "<run>"`. The entire child process tree is placed in its
own process group, so a new event during a long-running command kills the
previous `sh` **and** all of its descendants before starting afresh.

### `cwd`

Relative paths are resolved from the directory where `watchrun` was invoked.
Defaults to `.` (the invocation directory) when omitted.

### `env`

Key-value pairs are appended to the inherited environment. Upper-case key
names are preserved (`GO_ENV`, `CGO_ENABLED`, etc.).

---

## How it works

```
watchrun.yaml
  └── one goroutine per rule
        └── fsnotify watches rule.cwd recursively (skips hidden dirs)
              └── on matching event
                    ├── PrintChange  →  ~ changed: <file>
                    ├── debounce timer reset (time.AfterFunc)
                    └── on quiet period expiry
                          ├── kill previous sh process group (SIGKILL)
                          └── exec sh -c <run>  →  stream stdout/stderr
                                └── PrintResult  →  ✓ PASS / ✗ FAIL  <elapsed>s
```

Press **Ctrl+C** to stop. watchrun sends SIGKILL to any running subprocess
before exiting.

---

## Examples

### Go project

```yaml
debounce: 500
rules:
  - pattern: "**/*.go"
    run: "go test ./..."
    env:
      GOFLAGS: "-count=1"

  - pattern: "**/*.go"
    run: "go build ./cmd/..."
    cwd: "."
```

### Full-stack web project

```yaml
debounce: 300

rules:
  - pattern: "**/*.go"
    run: "go run ./cmd/server"

  - pattern: "**/*.ts"
    run: "npx tsc --noEmit"
    cwd: "frontend"

  - pattern: "**/*.css"
    run: "npm run build:css"
    cwd: "frontend"
    env:
      NODE_ENV: development
```

### Run tests once in CI

```bash
watchrun --once --pattern "**/*.go" --run "go test -race ./..."
```

---

## Running tests

```bash
go test ./tests/... -race
```

The test suite covers config merging, glob pattern matching, debounce timing
(using real fsnotify events against a temp filesystem), and runner lifecycle
(kill-on-restart, stop-on-shutdown).
