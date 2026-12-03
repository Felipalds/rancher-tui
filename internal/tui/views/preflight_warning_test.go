package views

import (
	"strings"
	"testing"

	"github.com/Felipalds/rancher-tui/internal/preflight"
	"github.com/stretchr/testify/assert"
)

func TestDashboardToolsWarning(t *testing.T) {
	t.Run("no warning when all tools present", func(t *testing.T) {
		m := NewDashboardModel()
		m.missingTools = nil
		assert.Empty(t, m.toolsWarning())
		assert.NotContains(t, m.View(), "Missing required tools")
	})

	t.Run("warns and names missing tools", func(t *testing.T) {
		m := NewDashboardModel()
		m.missingTools = []preflight.Tool{{Name: "tofu"}, {Name: "ansible-playbook"}}
		warning := m.toolsWarning()
		assert.Contains(t, warning, "tofu")
		assert.Contains(t, warning, "ansible-playbook")

		view := m.View()
		assert.Contains(t, view, "Missing required tools")
		assert.Contains(t, view, "tofu")
	})
}

func TestCreateFormBlocksCloudSubmitWhenToolsMissing(t *testing.T) {
	m := NewCreateFormModel()
	m.missingTools = []preflight.Tool{{Name: "tofu"}}

	got, cmd := m.handleLocalSubmit(false)

	assert.Nil(t, cmd, "deployment must not start when a required tool is missing")
	assert.Contains(t, got.statusMsg, "missing required tools")
	assert.Contains(t, got.statusMsg, "tofu")
}

func TestCreateFormViewShowsToolsWarning(t *testing.T) {
	m := NewCreateFormModel()

	m.missingTools = nil
	assert.NotContains(t, m.View(), "Missing required tools")

	m.missingTools = []preflight.Tool{{Name: "ansible-playbook"}}
	view := m.View()
	assert.Contains(t, view, "Missing required tools")
	assert.Contains(t, view, "ansible-playbook")
	assert.True(t, strings.Contains(view, "disabled"), "view should state creation is disabled")
}
