package tests

import (
	"bytes"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/yourname/watchrun/internal/config"
	"github.com/yourname/watchrun/internal/runner"
)

func captureOutput(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	origOut, origErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = w, w
	defer func() { os.Stdout, os.Stderr = origOut, origErr }()

	fn()
	w.Close()

	var buf bytes.Buffer
	buf.ReadFrom(r)
	return buf.String()
}

func TestRunner_SuccessfulCommand(t *testing.T) {
	r := runner.New(false)
	rule := config.Rule{Run: "echo hello"}
	r.Run(rule)
}

func TestRunner_FailingCommand(t *testing.T) {
	r := runner.New(false)
	rule := config.Rule{Run: "false"}
	r.Run(rule) // should not panic; result is logged via display
}

func TestRunner_EnvInjection(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not available")
	}
	r := runner.New(false)
	rule := config.Rule{
		Run: "echo $WATCHRUN_TEST_VAR",
		Env: map[string]string{"WATCHRUN_TEST_VAR": "hello123"},
	}
	r.Run(rule)
}

func TestRunner_StopKillsProcess(t *testing.T) {
	r := runner.New(false)

	done := make(chan struct{})
	go func() {
		r.Run(config.Rule{Run: "sleep 10"})
		close(done)
	}()

	time.Sleep(100 * time.Millisecond)
	r.Stop()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Error("Stop() did not kill the process within timeout")
	}
}

func TestRunner_StopPreventsNewRuns(t *testing.T) {
	r := runner.New(false)
	r.Stop()

	done := make(chan struct{})
	go func() {
		// Run called after Stop must not leave a lingering subprocess.
		r.Run(config.Rule{Run: "sleep 10"})
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Error("Run() on a stopped Runner did not return within timeout")
	}
}

func TestRunner_KillsPreviousProcess(t *testing.T) {
	r := runner.New(false)

	done := make(chan struct{})
	go func() {
		r.Run(config.Rule{Run: "sleep 10"})
		close(done)
	}()

	time.Sleep(100 * time.Millisecond)
	r.Run(config.Rule{Run: "echo replaced"})

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Error("previous process was not killed within timeout")
	}
}
