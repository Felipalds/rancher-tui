package views

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Felipalds/rancher-tui/internal/tui/logview"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
)

// writeLog creates logs/<name>.log under the current (temp) dir with the lines.
func writeLog(t *testing.T, name string, lines ...string) {
	t.Helper()
	assert.NoError(t, os.MkdirAll("logs", 0755))
	content := ""
	for _, l := range lines {
		content += l + "\n"
	}
	assert.NoError(t, os.WriteFile(filepath.Join("logs", name+".log"), []byte(content), 0600))
}

func rune1(r rune) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}} }

func TestClusterList_OpenLogsLoadsPager(t *testing.T) {
	t.Chdir(t.TempDir())
	writeLog(t, "c", "line one", "line two", "line three")

	m := NewClusterListModel()
	m.SetLogHeight(10)
	m.openLogs("c")

	assert.True(t, m.showLogs)
	assert.Equal(t, "c", m.selectedCluster)
	assert.Equal(t, 3, m.logView.Len(), "pager loaded the log lines")
}

func TestClusterList_LogPagerNavigation(t *testing.T) {
	t.Chdir(t.TempDir())
	writeLog(t, "c", "l0", "l1", "l2", "l3", "l4")

	m := NewClusterListModel()
	m.SetLogHeight(3)
	m.openLogs("c")
	// Starts tail-following at the last line.
	assert.Equal(t, 4, m.logView.Cursor())

	m, _ = m.Update(rune1('g'))
	m, _ = m.Update(rune1('g'))
	assert.Equal(t, 0, m.logView.Cursor(), "gg jumps to top")

	m, _ = m.Update(rune1('j'))
	assert.Equal(t, 1, m.logView.Cursor(), "j moves down")

	m, _ = m.Update(rune1('G'))
	assert.Equal(t, 4, m.logView.Cursor(), "G jumps to bottom")
}

func TestClusterList_LogPagerVisualYank(t *testing.T) {
	t.Chdir(t.TempDir())
	writeLog(t, "c", "a", "b", "c", "d")

	m := NewClusterListModel()
	m.SetLogHeight(10)
	m.openLogs("c")
	m, _ = m.Update(rune1('g'))
	m, _ = m.Update(rune1('g')) // cursor at top (line "a")

	m, _ = m.Update(rune1('V')) // enter visual-line
	assert.Equal(t, logview.ModeVisualLine, m.logView.Mode())

	m, _ = m.Update(rune1('j')) // extend selection to "b"
	m, cmd := m.Update(rune1('y'))

	assert.Equal(t, logview.ModeNormal, m.logView.Mode(), "yank exits visual mode")
	assert.Contains(t, m.copyNotice, "copied")
	assert.NotNil(t, cmd, "yank returns a clipboard command")
}

func TestClusterList_LogPagerEscCloses(t *testing.T) {
	t.Chdir(t.TempDir())
	writeLog(t, "c", "x")

	m := NewClusterListModel()
	m.openLogs("c")
	assert.True(t, m.showLogs)

	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	assert.False(t, m.showLogs, "esc closes the pager")
	assert.Equal(t, "", m.selectedCluster)
}

func TestSanitizeLogLine(t *testing.T) {
	cases := map[string]string{
		"\x1b[32mApply complete!\x1b[0m": "Apply complete!",
		"plain text":                     "plain text",
		"tab\there":                      "tab    here",
		"carriage\rreturn":               "carriagereturn",
		"\x1b[1;31mFAILED\x1b[0m":         "FAILED",
	}
	for in, want := range cases {
		assert.Equal(t, want, sanitizeLogLine(in))
	}
}
