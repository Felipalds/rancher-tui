package cmd

import (
	"fmt"
	"os"

	"github.com/Felipalds/rancher-tui/internal/tui"
	tea "github.com/charmbracelet/bubbletea"
)

// RunApp launches the fullscreen TUI application on the dashboard.
func RunApp() error {
	return runModel(tui.NewRootModel())
}

// RunCreateApp launches the fullscreen TUI application directly on the create form.
func RunCreateApp() error {
	return runModel(tui.NewRootModelForCreate())
}

// runModel runs the given root model as a fullscreen Bubbletea program.
func runModel(m tui.RootModel) error {
	// Create the program with alt screen. We deliberately do NOT enable mouse
	// capture (tea.WithMouseCellMotion): capturing the mouse hands click/drag
	// events to the app and prevents the terminal's own text selection, so
	// users couldn't select/copy the log panel with the mouse. With capture
	// off, native click-drag selection works like in Neovim/Claude TUIs (the
	// 'y' key still copies the full log via OSC52 for streaming logs).
	p := tea.NewProgram(
		m,
		tea.WithAltScreen(),
	)

	// Run the program
	if _, err := p.Run(); err != nil {
		return fmt.Errorf("error running TUI: %w", err)
	}

	return nil
}

// LaunchTUI runs the fullscreen TUI on the dashboard, exiting on error.
func LaunchTUI() {
	if err := RunApp(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

// LaunchCreateTUI runs the fullscreen TUI straight on the create form, exiting on
// error. Backs the `rancher-tui create` subcommand.
func LaunchCreateTUI() {
	if err := RunCreateApp(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
