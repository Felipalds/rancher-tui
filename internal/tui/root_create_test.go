package tui

import (
	"testing"

	"github.com/Felipalds/rancher-tui/internal/tui/views"
	"github.com/stretchr/testify/assert"
)

// The `rancher-tui create` subcommand launches the modern TUI straight on the
// create form (NewRootModelForCreate). These guard that entry point.

func TestNewRootModelForCreate_OpensCreateForm(t *testing.T) {
	m := NewRootModelForCreate()
	assert.Equal(t, views.StateCreateForm, m.state,
		"create launch must open directly on the create form")
}

func TestNewRootModelForCreate_InitSeedsForm(t *testing.T) {
	m := NewRootModelForCreate()
	assert.NotNil(t, m.Init(),
		"Init on the create path must return a command set so the form seeds credentials/profiles/AMIs")
}

func TestNewRootModel_DefaultsToDashboard(t *testing.T) {
	m := NewRootModel()
	assert.Equal(t, views.StateDashboard, m.state,
		"the plain launch must still open on the dashboard")
}
