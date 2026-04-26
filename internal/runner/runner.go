package runner

import (
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/yourname/watchrun/internal/config"
	"github.com/yourname/watchrun/internal/display"
)

type Runner struct {
	mu      sync.Mutex
	current *exec.Cmd
	stopped bool // set by Stop; prevents new processes from starting
	verbose bool
}

func New(verbose bool) *Runner {
	return &Runner{verbose: verbose}
}

// Run starts the command defined by rule, killing any previously running
// command first. It blocks until the new command exits, then prints the result.
//
// Concurrency model: each goroutine that calls Run owns the Wait for the
// command it starts. Killing a previous command only delivers the signal —
// the owning goroutine's Wait returns naturally on process exit. This avoids
// the double-Wait data race that occurs when two goroutines call Wait on the
// same *exec.Cmd.
func (r *Runner) Run(rule config.Rule) {
	cmd := buildCmd(rule)

	// Start the process before taking the lock so that cmd.Process is
	// guaranteed non-nil by the time any other goroutine reads r.current.
	display.PrintVerbose("running: "+rule.Run, r.verbose)
	start := time.Now()

	if err := cmd.Start(); err != nil {
		display.PrintResult(rule.Run, err, time.Since(start))
		return
	}

	// Atomically swap in the new command and retrieve the previous one.
	// If Stop was called before we got here, kill the process we just started
	// and return without registering it — a stopped runner accepts no new work.
	r.mu.Lock()
	if r.stopped {
		r.mu.Unlock()
		killGroup(cmd)
		_ = cmd.Wait()
		return
	}
	prev := r.current
	r.current = cmd
	r.mu.Unlock()

	// Signal the previous process group to stop. We must not call prev.Wait
	// here — the goroutine that started prev is already blocking on its own
	// Wait and will clean up when the signal is delivered.
	if prev != nil && prev.Process != nil {
		display.PrintVerbose("killing previous process", r.verbose)
		killGroup(prev)
	}

	err := cmd.Wait()
	elapsed := time.Since(start)

	// Only print the result if this command was not itself superseded by a
	// later Run or Stop call. If r.current has moved on, our process was killed
	// intentionally; printing ✗ FAIL would be misleading.
	r.mu.Lock()
	isCurrent := r.current == cmd
	if isCurrent {
		r.current = nil
	}
	r.mu.Unlock()

	if isCurrent {
		display.PrintResult(rule.Run, err, elapsed)
	}
}

// Stop kills the currently running subprocess and marks the runner as stopped
// so that any in-flight Run call (e.g. a debounce callback that fired just
// before shutdown) kills its own process immediately instead of running.
func (r *Runner) Stop() {
	r.mu.Lock()
	r.stopped = true
	prev := r.current
	r.current = nil
	r.mu.Unlock()

	if prev != nil && prev.Process != nil {
		killGroup(prev)
	}
}

// buildCmd constructs the exec.Cmd for rule. The process is placed in its own
// process group (Setpgid) so that killGroup can reach the entire child tree,
// not just the immediate shell process.
func buildCmd(rule config.Rule) *exec.Cmd {
	cmd := exec.Command("sh", "-c", rule.Run)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if rule.Cwd != "" {
		cmd.Dir = rule.Cwd
	}

	if len(rule.Env) > 0 {
		cmd.Env = os.Environ()
		for k, v := range rule.Env {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}

	return cmd
}

// killGroup sends SIGKILL to the process group that cmd belongs to, which
// terminates the shell and all of its child processes. Falls back to killing
// only the direct process if the group ID cannot be determined.
func killGroup(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	pgid, err := syscall.Getpgid(cmd.Process.Pid)
	if err == nil {
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
		return
	}
	_ = cmd.Process.Kill()
}
// test
