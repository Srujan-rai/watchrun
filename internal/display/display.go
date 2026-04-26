package display

import (
	"fmt"
	"time"

	"github.com/charmbracelet/lipgloss"
)

var (
	// Badges — bold, saturated colours so pass/fail is immediately obvious.
	successBadge = lipgloss.NewStyle().Foreground(lipgloss.Color("#00FF87")).Bold(true)
	failBadge    = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF5F57")).Bold(true)

	// Command name — medium grey, readable but not competing with the badge.
	cmdStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#AAAAAA"))

	// Elapsed time — darker grey, secondary information after the command name.
	timeStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#666666"))

	// File-change line — dim grey with the Faint attribute so it sits clearly
	// below the result lines in the visual hierarchy.
	changeStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#777777")).Faint(true)

	// Startup / status messages — same medium grey as cmdStyle.
	infoStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#AAAAAA"))

	// Warnings — amber, distinct from both success and failure.
	warnStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFAF00"))
)

// PrintResult writes a styled pass/fail line:
//
//	✓ PASS  go test ./...  0.42s
//	✗ FAIL  go test ./...  0.42s
func PrintResult(cmd string, err error, elapsed time.Duration) {
	badge := successBadge.Render("✓ PASS")
	if err != nil {
		badge = failBadge.Render("✗ FAIL")
	}
	fmt.Println(badge +
		cmdStyle.Render("  "+cmd) +
		timeStyle.Render(fmt.Sprintf("  %.2fs", elapsed.Seconds())))
}

// PrintChange writes a dim grey line whenever a file change triggers a rule:
//
//	~ changed: internal/watcher/watcher.go
func PrintChange(filename string) {
	fmt.Println(changeStyle.Render("~ changed: " + filename))
}

// PrintInfo writes a medium-grey status line (startup messages, rule counts).
func PrintInfo(msg string) {
	fmt.Println(infoStyle.Render(msg))
}

// PrintWarn writes an amber warning line (non-fatal watcher or runner errors).
func PrintWarn(msg string) {
	fmt.Println(warnStyle.Render(msg))
}

// PrintVerbose writes a dim grey line only when verbose mode is active.
// Uses changeStyle so verbose chatter is visually below normal output.
func PrintVerbose(msg string, verbose bool) {
	if verbose {
		fmt.Println(changeStyle.Render(msg))
	}
}
