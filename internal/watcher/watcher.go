package watcher

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/yourname/watchrun/internal/config"
	"github.com/yourname/watchrun/internal/display"
	"github.com/yourname/watchrun/internal/runner"
)

// watchOps are the only fsnotify operations that indicate a file's content or
// presence changed. Chmod is excluded — it fires on metadata-only changes that
// do not affect file content and would cause spurious re-runs.
const watchOps = fsnotify.Write | fsnotify.Create | fsnotify.Rename | fsnotify.Remove

// Watch starts an fsnotify watcher for rule. It recursively watches all
// non-hidden subdirectories under rule.Cwd (or "."), matches events against
// rule.Pattern, and debounces matched events before calling r.Run.
// It blocks until done is closed.
func Watch(rule config.Rule, debounceMs int, r *runner.Runner, verbose bool, done <-chan struct{}) error {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer w.Close()

	root := "."
	if rule.Cwd != "" {
		root = rule.Cwd
	}

	if err := addDirs(w, root); err != nil {
		return err
	}

	display.PrintInfo("watching: " + root + " [" + rule.Pattern + "]")

	var timer *time.Timer
	debounce := time.Duration(debounceMs) * time.Millisecond

	for {
		select {
		case <-done:
			if timer != nil {
				timer.Stop()
			}
			return nil

		case event, ok := <-w.Events:
			if !ok {
				return nil
			}

			// Ignore operations that don't affect file content.
			if event.Op&watchOps == 0 {
				continue
			}

			name := filepath.Clean(event.Name)

			// If a new directory was created, start watching it so that files
			// added inside it are also tracked.
			if event.Op&fsnotify.Create != 0 {
				if fi, err := os.Stat(name); err == nil && fi.IsDir() {
					_ = w.Add(name)
					continue // directories themselves never match file patterns
				}
			}

			if !matchesPattern(name, rule.Pattern) {
				continue
			}

			display.PrintChange(name)
			display.PrintVerbose("debounce reset: "+name, verbose)

			// Reset the debounce window: cancel the pending timer and start a
			// fresh one. time.AfterFunc is used so the callback runs in its own
			// goroutine and does not block the event loop.
			if timer != nil {
				timer.Stop()
			}
			timer = time.AfterFunc(debounce, func() { r.Run(rule) })

		case err, ok := <-w.Errors:
			if !ok {
				return nil
			}
			display.PrintWarn("watcher error: " + err.Error())
		}
	}
}

// addDirs walks root and registers every non-hidden directory with w.
// Unreadable paths are skipped silently so a single bad entry does not abort
// the entire watch.
func addDirs(w *fsnotify.Watcher, root string) error {
	return filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		// Skip hidden dirs like .git, but never skip the root itself —
		// when root is ".", d.Name() is also "." which starts with ".".
		if path != root && strings.HasPrefix(d.Name(), ".") {
			return filepath.SkipDir
		}
		return w.Add(path)
	})
}

// matchesPattern reports whether name matches pattern.
//
// Patterns starting with "**/" strip that prefix and compare against the file's
// base name, enabling recursive matching regardless of depth ("**/*.go" matches
// any .go file in any subdirectory).
//
// Plain patterns are matched against the cleaned relative path using
// filepath.Match, so "*.go" matches only files directly in the watched root and
// "src/*.go" matches files one level deep.
func matchesPattern(name, pattern string) bool {
	if strings.HasPrefix(pattern, "**/") {
		ok, _ := filepath.Match(pattern[3:], filepath.Base(name))
		return ok
	}
	ok, _ := filepath.Match(pattern, name)
	return ok
}
