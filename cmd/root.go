package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/spf13/cobra"
	"github.com/yourname/watchrun/internal/config"
	"github.com/yourname/watchrun/internal/display"
	"github.com/yourname/watchrun/internal/runner"
	"github.com/yourname/watchrun/internal/watcher"
)

var (
	cfgFile    string
	pattern    string
	runCmd     string
	debounceMs int
	once       bool
	verbose    bool
)

var rootCmd = &cobra.Command{
	Use:   "watchrun",
	Short: "Watch files and run commands on change",
	RunE:  run,
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCmd.Flags().StringVar(&cfgFile, "config", "", "config file (default: watchrun.yaml)")
	rootCmd.Flags().StringVar(&pattern, "pattern", "", "glob pattern to watch (e.g. **/*.go)")
	rootCmd.Flags().StringVar(&runCmd, "run", "", "command to run on match")
	rootCmd.Flags().IntVar(&debounceMs, "debounce", 0, "debounce delay in ms (overrides config)")
	rootCmd.Flags().BoolVar(&once, "once", false, "run each rule's command once then exit")
	rootCmd.Flags().BoolVar(&verbose, "verbose", false, "verbose output")
}

func run(cmd *cobra.Command, args []string) error {
	cfg, err := config.Load(cfgFile, config.CLIOverrides{
		Pattern:    pattern,
		Run:        runCmd,
		DebounceMs: debounceMs,
	})
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	if len(cfg.Rules) == 0 {
		return fmt.Errorf("no rules defined — provide --pattern/--run or a watchrun.yaml")
	}

	// --once: run every rule's command once sequentially and exit.
	if once {
		for _, rule := range cfg.Rules {
			runner.New(verbose).Run(rule)
		}
		return nil
	}

	// Watch mode: one goroutine per rule, block until Ctrl+C / SIGTERM.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	runners := make([]*runner.Runner, len(cfg.Rules))
	var wg sync.WaitGroup

	display.PrintInfo(fmt.Sprintf(
		"watchrun started — debounce %dms, %d rule(s). Press Ctrl+C to stop.",
		cfg.Debounce, len(cfg.Rules),
	))

	for i, rule := range cfg.Rules {
		rule := rule
		r := runner.New(verbose)
		runners[i] = r
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := watcher.Watch(rule, cfg.Debounce, r, verbose, ctx.Done()); err != nil {
				display.PrintWarn("watcher failed: " + err.Error())
			}
		}()
	}

	// Block until signal.
	<-ctx.Done()
	display.PrintInfo("shutting down…")

	// Kill every running subprocess. This must happen before wg.Wait so that
	// any in-flight r.Run goroutine (started by a debounce callback that fired
	// just before shutdown) also sees r.stopped and terminates quickly.
	for _, r := range runners {
		r.Stop()
	}

	// Wait for all watcher goroutines to return. They unblock as soon as
	// ctx.Done() closes, so this returns promptly.
	wg.Wait()
	return nil
}
