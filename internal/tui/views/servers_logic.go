package views

import (
	"fmt"
	"strings"

	"github.com/Felipalds/rancher-tui/internal/rancher"
)

// wrapNext / wrapPrev move a cursor over a list of length n with wrap-around.
// They are the pure navigation primitives behind the Ranchers view (unit-tested,
// no bubbletea), mirroring the dashboard menu's nav.
func wrapNext(i, n int) int {
	if n <= 0 {
		return 0
	}
	return (i + 1) % n
}

func wrapPrev(i, n int) int {
	if n <= 0 {
		return 0
	}
	return (i - 1 + n) % n
}

// validateServerTarget checks the fields common to every connect method.
func validateServerTarget(name, url string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("name is required")
	}
	if strings.TrimSpace(url) == "" {
		return fmt.Errorf("url is required")
	}
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return fmt.Errorf("url must start with http:// or https://")
	}
	return nil
}

// validateLogin checks the token-based add-Rancher form. The token value itself
// is only checked for presence here; it is never logged or inspected.
func validateLogin(name, url, token string) error {
	if err := validateServerTarget(name, url); err != nil {
		return err
	}
	if strings.TrimSpace(token) == "" {
		return fmt.Errorf("token is required")
	}
	return nil
}

// validatePasswordLogin checks the username/password (headless) add-Rancher form.
func validatePasswordLogin(name, url, username, password string) error {
	if err := validateServerTarget(name, url); err != nil {
		return err
	}
	if strings.TrimSpace(username) == "" {
		return fmt.Errorf("username is required")
	}
	if strings.TrimSpace(password) == "" {
		return fmt.Errorf("password is required")
	}
	return nil
}

// Row sections for the unified listing.
const (
	sectionDeployer = "Deployer clusters"
	sectionRanchers = "Ranchers"
)

// UnifiedRow is one line in the unified listing: a deployer-created cluster or a
// connected Rancher. Rendering and selection work off these pure rows.
type UnifiedRow struct {
	Section string
	Name    string
	Detail  string
}

// BuildUnifiedRows merges the deployer's own clusters and the connected Ranchers
// into one ordered row list for the unified view. selectedServer is the TUI's
// active Rancher (from the persisted Selection); its row is marked "(current)".
func BuildUnifiedRows(deployer []string, servers []rancher.Server, selectedServer string) []UnifiedRow {
	var rows []UnifiedRow
	for _, name := range deployer {
		rows = append(rows, UnifiedRow{Section: sectionDeployer, Name: name})
	}
	for _, s := range servers {
		detail := s.URL
		if s.Name == selectedServer {
			detail += "  (current)"
		}
		rows = append(rows, UnifiedRow{Section: sectionRanchers, Name: s.Name, Detail: detail})
	}
	return rows
}
