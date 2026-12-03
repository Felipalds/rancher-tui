// Package logview implements the pure-logic state machine behind the cluster
// log viewer: a modal, tmux/neovim-style copy-mode pager.
//
// It is intentionally free of any bubbletea or lipgloss dependency so the entire
// interaction model — cursor movement, scrolling, modal selection and yanking —
// can be unit-tested in isolation, mirroring the approach used by
// internal/tui/keymap. The TUI layer feeds it key names via HandleKey, reads the
// resulting window via VisibleLines, and applies styling.
package logview

import "strings"

// Mode is the editor-style modal state of the viewer.
type Mode int

const (
	// ModeNormal moves a cursor and scrolls, like neovim's normal mode.
	ModeNormal Mode = iota
	// ModeVisualLine selects whole lines and extends the selection with motion,
	// like neovim's visual-line (V) mode / tmux copy-mode selection.
	ModeVisualLine
)

// Size is how much of the screen the log panel occupies. The concrete line count
// is resolved by the view layer; the core only tracks the chosen step.
type Size int

const (
	// SizeSmall is the default compact panel (~1/3 screen).
	SizeSmall Size = iota
	// SizeHalf is a half-screen panel.
	SizeHalf
	// SizeFull is a near-fullscreen panel.
	SizeFull
)

// Outcome is what the TUI layer should do after a key was handled. The zero
// value means "stay open, nothing to copy".
type Outcome struct {
	// Close requests the viewer be dismissed.
	Close bool
	// CopyText, when non-empty, should be placed on the system clipboard.
	CopyText string
}

// Line is one rendered row with the flags the view layer needs to style it.
type Line struct {
	Text     string
	Cursor   bool // this is the current cursor line
	Selected bool // this line is within the visual-line selection
}

// Model is the pure state of the log viewer.
type Model struct {
	lines    []string
	cursor   int // index into lines of the current line
	top      int // index of the first visible line (scroll offset)
	height   int // number of visible content lines
	mode     Mode
	anchor   int  // selection anchor line (valid only in ModeVisualLine)
	follow   bool // tail-follow: keep cursor pinned to the last line
	size     Size
	pendingG bool // first 'g' of a 'gg' sequence has been seen
}

// New returns a viewer that starts tailing, in normal mode, at the small size.
func New() Model {
	return Model{
		height: 10,
		follow: true,
		size:   SizeSmall,
	}
}

// SetLines replaces the log contents. When tail-following, the cursor stays on
// the last line so new output scrolls into view; otherwise the cursor position
// is preserved (clamped to the new bounds).
func (m *Model) SetLines(lines []string) {
	m.lines = lines
	if m.follow {
		m.cursor = m.lastIndex()
	}
	m.cursor = clamp(m.cursor, 0, m.lastIndex())
	m.anchor = clamp(m.anchor, 0, m.lastIndex())
	m.ensureVisible()
}

// SetHeight sets the number of visible content lines.
func (m *Model) SetHeight(h int) {
	if h < 1 {
		h = 1
	}
	m.height = h
	m.ensureVisible()
}

// Mode reports the current modal state.
func (m Model) Mode() Mode { return m.mode }

// Size reports the current panel size step.
func (m Model) Size() Size { return m.size }

// Cursor reports the current cursor line index.
func (m Model) Cursor() int { return m.cursor }

// Top reports the first visible line index (scroll offset).
func (m Model) Top() int { return m.top }

// Following reports whether the viewer is pinned to the last line.
func (m Model) Following() bool { return m.follow }

// Len reports the number of log lines.
func (m Model) Len() int { return len(m.lines) }

// CycleSize advances Small -> Half -> Full -> Small.
func (m *Model) CycleSize() {
	m.size = (m.size + 1) % 3
}

// HandleKey applies one key press and returns the resulting Outcome.
func (m *Model) HandleKey(key string) Outcome {
	switch m.mode {
	case ModeVisualLine:
		return m.handleVisual(key)
	default:
		return m.handleNormal(key)
	}
}

// handleNormal implements the normal-mode transitions.
func (m *Model) handleNormal(key string) Outcome {
	// The 'gg' sequence: a pending 'g' is consumed here; any other key clears it.
	if m.pendingG && key != "g" {
		m.pendingG = false
	}

	switch key {
	case "j", "down":
		m.moveCursor(1)
	case "k", "up":
		m.moveCursor(-1)
	case "ctrl+d":
		m.moveCursor(m.height / 2)
	case "ctrl+u":
		m.moveCursor(-m.height / 2)
	case "ctrl+f", "pgdown":
		m.moveCursor(m.height)
	case "ctrl+b", "pgup":
		m.moveCursor(-m.height)
	case "g":
		if m.pendingG {
			m.pendingG = false
			m.toTop()
		} else {
			m.pendingG = true
		}
	case "G":
		m.toBottom()
	case "V":
		m.mode = ModeVisualLine
		m.anchor = m.cursor
	case "y":
		if line := m.currentLine(); line != "" || len(m.lines) > 0 {
			return Outcome{CopyText: line}
		}
	case "Y":
		return Outcome{CopyText: strings.Join(m.lines, "\n")}
	case "z":
		m.CycleSize()
	case "esc", "q", "enter":
		return Outcome{Close: true}
	}
	return Outcome{}
}

// handleVisual implements the visual-line-mode transitions.
func (m *Model) handleVisual(key string) Outcome {
	switch key {
	case "j", "down":
		m.moveCursor(1)
	case "k", "up":
		m.moveCursor(-1)
	case "ctrl+d":
		m.moveCursor(m.height / 2)
	case "ctrl+u":
		m.moveCursor(-m.height / 2)
	case "ctrl+f", "pgdown":
		m.moveCursor(m.height)
	case "ctrl+b", "pgup":
		m.moveCursor(-m.height)
	case "g":
		// In visual mode we treat a single 'g' as go-to-top to keep selection
		// extension responsive; 'gg' also works since the second 'g' repeats it.
		m.toTop()
	case "G":
		m.toBottom()
	case "y", "enter":
		text := m.selectedText()
		m.mode = ModeNormal
		return Outcome{CopyText: text}
	case "V", "esc":
		m.mode = ModeNormal
	case "z":
		m.CycleSize()
	}
	return Outcome{}
}

// selectedText returns the newline-joined lines covered by the current
// visual-line selection (anchor..cursor, inclusive, in either direction).
func (m Model) selectedText() string {
	if len(m.lines) == 0 {
		return ""
	}
	lo, hi := m.selectionBounds()
	return strings.Join(m.lines[lo:hi+1], "\n")
}

// selectionBounds returns the inclusive [lo, hi] line range of the selection.
func (m Model) selectionBounds() (int, int) {
	lo, hi := m.anchor, m.cursor
	if lo > hi {
		lo, hi = hi, lo
	}
	return clamp(lo, 0, m.lastIndex()), clamp(hi, 0, m.lastIndex())
}

// VisibleLines returns the window of lines currently on screen, each flagged
// with whether it is the cursor line and/or within the selection.
func (m Model) VisibleLines() []Line {
	out := make([]Line, 0, m.height)
	var selLo, selHi int
	if m.mode == ModeVisualLine {
		selLo, selHi = m.selectionBounds()
	}
	for i := m.top; i < m.top+m.height && i < len(m.lines); i++ {
		out = append(out, Line{
			Text:     m.lines[i],
			Cursor:   i == m.cursor,
			Selected: m.mode == ModeVisualLine && i >= selLo && i <= selHi,
		})
	}
	return out
}

// moveCursor shifts the cursor by delta lines, clamps it, updates tail-follow,
// and scrolls so the cursor stays visible.
func (m *Model) moveCursor(delta int) {
	m.cursor = clamp(m.cursor+delta, 0, m.lastIndex())
	m.follow = m.cursor == m.lastIndex()
	m.ensureVisible()
}

// toTop jumps to the first line and detaches tail-follow.
func (m *Model) toTop() {
	m.cursor = 0
	m.follow = false
	m.ensureVisible()
}

// toBottom jumps to the last line and re-attaches tail-follow.
func (m *Model) toBottom() {
	m.cursor = m.lastIndex()
	m.follow = true
	m.ensureVisible()
}

// currentLine returns the text of the cursor line, or "" when empty.
func (m Model) currentLine() string {
	if len(m.lines) == 0 {
		return ""
	}
	return m.lines[clamp(m.cursor, 0, m.lastIndex())]
}

// ensureVisible scrolls top so the cursor is within the visible window.
func (m *Model) ensureVisible() {
	if m.cursor < m.top {
		m.top = m.cursor
	}
	if m.cursor >= m.top+m.height {
		m.top = m.cursor - m.height + 1
	}
	if m.top < 0 {
		m.top = 0
	}
}

// lastIndex is the index of the last line, or 0 when there are no lines.
func (m Model) lastIndex() int {
	if len(m.lines) == 0 {
		return 0
	}
	return len(m.lines) - 1
}

// clamp constrains v to [lo, hi].
func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
