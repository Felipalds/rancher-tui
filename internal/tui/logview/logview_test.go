package logview

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

// newWith builds a viewer over n lines ("l0".."l{n-1}") with the given visible
// height, starting at the bottom (tailing), as the TUI does when logs open.
func newWith(n, height int) Model {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = fmt.Sprintf("l%d", i)
	}
	m := New()
	m.SetHeight(height)
	m.SetLines(lines)
	return m
}

func TestOpensTailingAtBottom(t *testing.T) {
	m := newWith(100, 10)
	assert.Equal(t, 99, m.Cursor(), "cursor should start on the last line")
	assert.True(t, m.Following(), "should start tail-following")
	assert.Equal(t, ModeNormal, m.Mode())
}

func TestCursorMovementAndScroll(t *testing.T) {
	tests := []struct {
		name       string
		keys       []string
		wantCursor int
		wantFollow bool
	}{
		{"k moves up and detaches follow", []string{"k"}, 98, false},
		{"j at bottom stays", []string{"j"}, 99, true},
		{"up then down re-follows", []string{"k", "j"}, 99, true},
		{"gg goes to top", []string{"g", "g"}, 0, false},
		{"G goes to bottom", []string{"g", "g", "G"}, 99, true},
		{"ctrl+u half page up", []string{"ctrl+u"}, 94, false},
		{"ctrl+b full page up", []string{"ctrl+b"}, 89, false},
		{"single g does not jump", []string{"g"}, 99, true},
		{"g then k cancels pending g", []string{"g", "k"}, 98, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newWith(100, 10)
			for _, k := range tt.keys {
				m.HandleKey(k)
			}
			assert.Equal(t, tt.wantCursor, m.Cursor())
			assert.Equal(t, tt.wantFollow, m.Following())
		})
	}
}

func TestCursorNeverLeavesBounds(t *testing.T) {
	m := newWith(3, 10)
	for i := 0; i < 20; i++ {
		m.HandleKey("k")
	}
	assert.Equal(t, 0, m.Cursor())
	for i := 0; i < 20; i++ {
		m.HandleKey("j")
	}
	assert.Equal(t, 2, m.Cursor())
}

func TestVisualLineSelectionAndYank(t *testing.T) {
	m := newWith(100, 10)
	m.HandleKey("g")
	m.HandleKey("g") // top: cursor at l0
	assert.Equal(t, 0, m.Cursor())

	m.HandleKey("V") // enter visual-line, anchor = 0
	assert.Equal(t, ModeVisualLine, m.Mode())

	m.HandleKey("j") // extend to l1
	m.HandleKey("j") // extend to l2

	out := m.HandleKey("y") // yank
	assert.Equal(t, "l0\nl1\nl2", out.CopyText)
	assert.Equal(t, ModeNormal, m.Mode(), "yank returns to normal mode")
}

func TestVisualSelectionUpward(t *testing.T) {
	m := newWith(100, 10) // cursor at 99
	m.HandleKey("V")      // anchor 99
	m.HandleKey("k")      // cursor 98
	m.HandleKey("k")      // cursor 97
	out := m.HandleKey("enter")
	assert.Equal(t, "l97\nl98\nl99", out.CopyText, "selection works anchor-above and below")
}

func TestVisualEscCancels(t *testing.T) {
	m := newWith(10, 10)
	m.HandleKey("V")
	m.HandleKey("k")
	out := m.HandleKey("esc")
	assert.Equal(t, ModeNormal, m.Mode())
	assert.Empty(t, out.CopyText, "esc must not copy")
}

func TestVisibleLinesFlags(t *testing.T) {
	m := newWith(100, 5)
	m.HandleKey("g")
	m.HandleKey("g") // top
	m.HandleKey("V")
	m.HandleKey("j") // select l0..l1

	vis := m.VisibleLines()
	assert.Len(t, vis, 5)
	assert.True(t, vis[0].Selected)
	assert.True(t, vis[1].Selected)
	assert.False(t, vis[2].Selected)
	assert.True(t, vis[1].Cursor, "cursor is on the second line")
	assert.Equal(t, "l0", vis[0].Text)
}

func TestNormalYankCurrentAndAll(t *testing.T) {
	m := newWith(3, 10)
	m.HandleKey("g")
	m.HandleKey("g")
	assert.Equal(t, "l0", m.HandleKey("y").CopyText, "y copies current line")
	assert.Equal(t, "l0\nl1\nl2", m.HandleKey("Y").CopyText, "Y copies whole log")
}

func TestCloseKeys(t *testing.T) {
	for _, k := range []string{"esc", "q", "enter"} {
		m := newWith(10, 10)
		assert.True(t, m.HandleKey(k).Close, "%q should close in normal mode", k)
	}
}

func TestCycleSize(t *testing.T) {
	m := New()
	assert.Equal(t, SizeSmall, m.Size())
	m.HandleKey("z")
	assert.Equal(t, SizeHalf, m.Size())
	m.HandleKey("z")
	assert.Equal(t, SizeFull, m.Size())
	m.HandleKey("z")
	assert.Equal(t, SizeSmall, m.Size(), "size cycles back to small")
}

func TestSetLinesTailFollows(t *testing.T) {
	m := newWith(10, 5)
	// Tailing: appending lines keeps cursor pinned to the new bottom.
	lines := make([]string, 20)
	for i := range lines {
		lines[i] = fmt.Sprintf("l%d", i)
	}
	m.SetLines(lines)
	assert.Equal(t, 19, m.Cursor())
	assert.True(t, m.Following())

	// Scrolled up: new lines must NOT move the cursor.
	m.HandleKey("g")
	m.HandleKey("g")
	more := append(lines, "l20", "l21")
	m.SetLines(more)
	assert.Equal(t, 0, m.Cursor(), "scrolled-up cursor stays put when logs grow")
	assert.False(t, m.Following())
}

func TestEmptyLogsDoNotPanic(t *testing.T) {
	m := New()
	m.SetHeight(5)
	m.SetLines(nil)
	assert.NotPanics(t, func() {
		m.HandleKey("j")
		m.HandleKey("V")
		m.HandleKey("y")
		m.HandleKey("G")
		m.VisibleLines()
	})
	assert.Empty(t, m.HandleKey("Y").CopyText)
}
