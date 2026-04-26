package tests

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yourname/watchrun/internal/config"
	"github.com/yourname/watchrun/internal/runner"
	"github.com/yourname/watchrun/internal/watcher"
)

// watcherSetupDelay is how long we wait after starting a Watch goroutine before
// writing trigger files. fsnotify on Linux (inotify) registers almost instantly,
// but this keeps the tests reliable on slower CI machines.
const watcherSetupDelay = 100 * time.Millisecond

// debounceMs is the debounce window used across all timing tests. Short enough
// for fast tests, long enough that time.Sleep intervals are distinguishable.
const debounceMs = 150

// setupWatcher creates a watched source directory, a counter file path outside
// that directory (so the counter writes don't re-trigger the watcher), starts
// Watch in a background goroutine, and returns:
//
//   - srcDir: write *.trigger files here to fire events
//   - counterFile: each command execution appends a line; count lines to get runs
//   - done: close to shut the watcher down
func setupWatcher(t *testing.T) (srcDir, counterFile string, done chan struct{}) {
	t.Helper()

	root := t.TempDir()
	srcDir = filepath.Join(root, "src")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// counterFile lives in root (parent of srcDir) so the watcher, which only
	// watches srcDir, never sees writes to it.
	counterFile = filepath.Join(root, "counter")

	rule := config.Rule{
		Pattern: "**/*.trigger",
		Run:     "echo x >> " + counterFile,
		Cwd:     srcDir,
	}

	done = make(chan struct{})
	r := runner.New(false)
	go func() {
		if err := watcher.Watch(rule, debounceMs, r, false, done); err != nil {
			// Watch returns an error only on setup failure; log but don't fatal
			// since the test goroutine can't call t.Fatal from here.
			fmt.Fprintf(os.Stderr, "watcher.Watch error: %v\n", err)
		}
	}()

	time.Sleep(watcherSetupDelay)
	return srcDir, counterFile, done
}

// countRuns returns the number of times the counter command has run by counting
// newlines in the counter file. Returns 0 if the file does not exist yet.
func countRuns(t *testing.T, counterFile string) int {
	t.Helper()
	data, err := os.ReadFile(counterFile)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatalf("reading counter file: %v", err)
	}
	return strings.Count(string(data), "\n")
}

// writeTrigger creates or overwrites a .trigger file in srcDir. fsnotify emits
// a Write or Create event which the watcher will match against **/*.trigger.
func writeTrigger(t *testing.T, srcDir, name string) {
	t.Helper()
	path := filepath.Join(srcDir, name)
	if err := os.WriteFile(path, []byte("change"), 0o644); err != nil {
		t.Fatalf("writing trigger file: %v", err)
	}
}

// ── Tests ────────────────────────────────────────────────────────────────────

// TestDebounce_CollapsesBurst verifies that several writes arriving within a
// single debounce window collapse into exactly one command execution.
func TestDebounce_CollapsesBurst(t *testing.T) {
	srcDir, counterFile, done := setupWatcher(t)
	defer close(done)

	// Write 5 trigger files at 30 ms intervals — all within the 150 ms window.
	for i := range 5 {
		writeTrigger(t, srcDir, fmt.Sprintf("file%d.trigger", i))
		time.Sleep(30 * time.Millisecond)
	}

	// Wait for the debounce to fire and the command to finish.
	time.Sleep(time.Duration(debounceMs)*time.Millisecond + 200*time.Millisecond)

	if got := countRuns(t, counterFile); got != 1 {
		t.Errorf("burst of writes: expected 1 run, got %d", got)
	}
}

// TestDebounce_ResetsTimerOnEachEvent verifies that every new event within the
// window restarts the countdown, so the command fires only after the last event
// plus the full debounce duration — not after the first event plus debounce.
func TestDebounce_ResetsTimerOnEachEvent(t *testing.T) {
	srcDir, counterFile, done := setupWatcher(t)
	defer close(done)

	// Events every 80 ms; debounce is 150 ms.
	// Timer resets on each event, so the command fires 150 ms after the LAST
	// write — not after the first. Total quiet comes at ~240 ms (3×80 ms).
	for i := range 3 {
		writeTrigger(t, srcDir, fmt.Sprintf("reset%d.trigger", i))
		time.Sleep(80 * time.Millisecond)
	}

	// 150 ms after the last write (at ~240 ms) plus 150 ms buffer = 300 ms wait.
	time.Sleep(time.Duration(debounceMs)*time.Millisecond + 150*time.Millisecond)

	if got := countRuns(t, counterFile); got != 1 {
		t.Errorf("timer-reset events: expected 1 run, got %d", got)
	}
}

// TestDebounce_FiresOncePerQuietPeriod verifies that two separate bursts, each
// followed by a quiet period longer than the debounce window, produce two
// independent command executions.
func TestDebounce_FiresOncePerQuietPeriod(t *testing.T) {
	srcDir, counterFile, done := setupWatcher(t)
	defer close(done)

	// First burst — three rapid writes.
	for i := range 3 {
		writeTrigger(t, srcDir, fmt.Sprintf("burst1_%d.trigger", i))
		time.Sleep(20 * time.Millisecond)
	}

	// Wait long enough for the first debounce to fire and the command to finish
	// before starting the second burst.
	time.Sleep(time.Duration(debounceMs)*time.Millisecond + 200*time.Millisecond)

	// Second burst.
	for i := range 3 {
		writeTrigger(t, srcDir, fmt.Sprintf("burst2_%d.trigger", i))
		time.Sleep(20 * time.Millisecond)
	}

	// Wait for the second debounce + command.
	time.Sleep(time.Duration(debounceMs)*time.Millisecond + 200*time.Millisecond)

	if got := countRuns(t, counterFile); got != 2 {
		t.Errorf("two bursts: expected 2 runs, got %d", got)
	}
}

// TestDebounce_NonMatchingFileDoesNotFire confirms that writes to files whose
// extension does not match the pattern are silently ignored.
func TestDebounce_NonMatchingFileDoesNotFire(t *testing.T) {
	srcDir, counterFile, done := setupWatcher(t)
	defer close(done)

	// Write a .log file — should not match **/*.trigger.
	writeTrigger(t, srcDir, "noise.log")
	// Rename the file so we also test that rename events on non-matching files
	// are ignored.
	os.Rename(
		filepath.Join(srcDir, "noise.log"),
		filepath.Join(srcDir, "noise2.log"),
	)

	time.Sleep(time.Duration(debounceMs)*time.Millisecond + 150*time.Millisecond)

	if got := countRuns(t, counterFile); got != 0 {
		t.Errorf("non-matching writes: expected 0 runs, got %d", got)
	}
}

// TestDebounce_WatcherStopsOnDone verifies that closing done stops the watcher
// and no further command executions happen after that point.
func TestDebounce_WatcherStopsOnDone(t *testing.T) {
	srcDir, counterFile, done := setupWatcher(t)

	// Trigger one run to confirm the watcher is live.
	writeTrigger(t, srcDir, "before.trigger")
	time.Sleep(time.Duration(debounceMs)*time.Millisecond + 150*time.Millisecond)

	runsBeforeStop := countRuns(t, counterFile)
	if runsBeforeStop != 1 {
		t.Fatalf("expected 1 run before Stop, got %d", runsBeforeStop)
	}

	// Shut the watcher down, then write more files.
	close(done)
	time.Sleep(50 * time.Millisecond) // let the goroutine exit

	writeTrigger(t, srcDir, "after.trigger")
	time.Sleep(time.Duration(debounceMs)*time.Millisecond + 150*time.Millisecond)

	if got := countRuns(t, counterFile); got != runsBeforeStop {
		t.Errorf("expected no new runs after watcher stopped, got %d total (was %d)",
			got, runsBeforeStop)
	}
}
