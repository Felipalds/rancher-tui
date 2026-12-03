package views

import (
	"os"
	"strings"
	"testing"

	"github.com/Felipalds/rancher-tui/internal/config"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	"github.com/stretchr/testify/assert"
)

// TestClusterList_CellsNotMangledByColor guards the ANSI-in-cells bug: cell
// values must be plain so the bubbles table (whose runewidth truncation counts
// escape bytes) aligns them instead of cutting them mid-value. With color forced
// on, a creating cluster must still show full "creating", a full region, and the
// node count separated from the provider (no "3aws" collision).
func TestClusterList_CellsNotMangledByColor(t *testing.T) {
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })

	m := NewClusterListModel()
	c := &config.ClusterConfig{Status: "creating"}
	c.Cluster.InstanceCount = 3
	c.Provider.Type = "aws"
	c.Provider.Config = map[string]interface{}{"region": "us-east-1"}
	m.clusters = map[string]*config.ClusterConfig{"k8s": c}
	m.clusterNames = []string{"k8s"}
	m.updateTable()
	m.SetSize(120, 20)

	plain := stripANSIForTest(m.View())
	assert.Contains(t, plain, "creating", "status must not be truncated")
	assert.Contains(t, plain, "us-east-1", "region must not be truncated")
	assert.NotContains(t, plain, "3aws", "node count must not collide with provider")
}

func stripANSIForTest(s string) string {
	var b strings.Builder
	inEsc := false
	for _, r := range s {
		if r == '\x1b' {
			inEsc = true
			continue
		}
		if inEsc {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
				inEsc = false
			}
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// TestClusterList_TableFitsWidth guards that the table reflows with the terminal:
// its rendered width must never exceed the width it was given, at any size.
func TestClusterList_TableFitsWidth(t *testing.T) {
	m := NewClusterListModel()
	m.clusters = map[string]*config.ClusterConfig{
		"production-cluster-with-a-long-name": {Status: "running"},
		"staging":                             {Status: "deploying"},
	}
	m.clusterNames = []string{"production-cluster-with-a-long-name", "staging"}
	m.updateTable()

	for _, width := range []int{200, 160, 120, 100, 80, 60, 50} {
		m.SetSize(width, 20)
		out := m.View()
		assert.LessOrEqualf(t, lipgloss.Width(out), width,
			"width=%d: cluster table wider than its area", width)
	}
}

func TestClusterList_AutoShowFailedLogs(t *testing.T) {
	m := NewClusterListModel()
	m.clusters = map[string]*config.ClusterConfig{
		"ok":     {Status: "running"},
		"broken": {Status: "failed"},
	}
	m.clusterNames = []string{"ok", "broken"}

	// A failed cluster auto-opens its logs.
	m.autoShowFailedLogs()
	assert.True(t, m.showLogs)
	assert.Equal(t, "broken", m.selectedCluster)
}

func TestClusterList_AutoShow_DoesNotReopenAfterHide(t *testing.T) {
	m := NewClusterListModel()
	m.clusters = map[string]*config.ClusterConfig{"broken": {Status: "failed"}}
	m.clusterNames = []string{"broken"}

	m.autoShowFailedLogs()
	assert.True(t, m.showLogs)

	// User hides the logs.
	m.showLogs = false
	m.selectedCluster = ""

	// Still failed on the next refresh -> must NOT re-open.
	m.autoShowFailedLogs()
	assert.False(t, m.showLogs, "should not reopen logs the user hid")
}

func TestClusterList_AutoShow_ReopensOnNewFailure(t *testing.T) {
	m := NewClusterListModel()
	m.clusters = map[string]*config.ClusterConfig{"c": {Status: "failed"}}
	m.clusterNames = []string{"c"}

	m.autoShowFailedLogs()
	m.showLogs = false // user hides

	// Cluster recovers...
	m.clusters["c"].Status = "running"
	m.autoShowFailedLogs()
	assert.False(t, m.showLogs)

	// ...then fails again -> reopens.
	m.clusters["c"].Status = "failed"
	m.autoShowFailedLogs()
	assert.True(t, m.showLogs)
	assert.Equal(t, "c", m.selectedCluster)
}

func TestCopyLogsCmd(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("logs", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("logs/demo.log", []byte("line1\nline2\nline3\n"), 0644); err != nil {
		t.Fatal(err)
	}

	msg := copyLogsCmd("demo")()
	copied, ok := msg.(logsCopiedMsg)
	assert.True(t, ok)
	assert.Contains(t, copied.notice, "copied 3 lines")
}

func TestCopyLogsCmd_NoFile(t *testing.T) {
	t.Chdir(t.TempDir())
	msg := copyLogsCmd("missing")()
	copied, ok := msg.(logsCopiedMsg)
	assert.True(t, ok)
	assert.Equal(t, "no logs to copy", copied.notice)
}

func TestClusterList_ShowLogsFor(t *testing.T) {
	m := NewClusterListModel()
	m.clusters = map[string]*config.ClusterConfig{"a": {}, "b": {}}
	m.clusterNames = []string{"a", "b"}

	m.ShowLogsFor("b")
	assert.True(t, m.showLogs)
	assert.Equal(t, "b", m.selectedCluster)
}
