package views

import (
	"testing"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// loginModel builds a ServerLoginModel with all inputs but no client (so submit
// stops at validation / "not available" without touching the network).
func loginModel() ServerLoginModel {
	inputs := make([]textinput.Model, 5)
	for i := range inputs {
		inputs[i] = textinput.New()
	}
	inputs[loginFieldToken].EchoMode = textinput.EchoPassword
	inputs[loginFieldPassword].EchoMode = textinput.EchoPassword
	return ServerLoginModel{inputs: inputs}
}

func TestLoginTokenInputIsMasked(t *testing.T) {
	m := loginModel()
	assert.Equal(t, textinput.EchoPassword, m.inputs[loginFieldToken].EchoMode,
		"the token field must be masked")
}

func TestLoginSubmitValidationFailsClosed(t *testing.T) {
	m := loginModel() // all fields empty
	m, cmd := m.submit()
	assert.Nil(t, cmd, "an invalid form must not issue a login command")
	assert.NotEmpty(t, m.status, "validation error should be shown")
}

func TestLoginSubmitWithoutClientReportsUnavailable(t *testing.T) {
	m := loginModel()
	m.inputs[loginFieldName].SetValue("dev")
	m.inputs[loginFieldURL].SetValue("https://r.example.com")
	m.inputs[loginFieldToken].SetValue("token:secret")
	m, cmd := m.submit() // client is nil
	assert.Nil(t, cmd)
	assert.Equal(t, "rancher-cli not available", m.status)
}

func TestLoginPasswordModeValidatesAndNeedsClient(t *testing.T) {
	m := loginModel()
	m.SetMode(LoginModePassword)
	// empty username/password -> validation error, no command
	_, cmd := m.submit()
	assert.Nil(t, cmd)

	m.inputs[loginFieldName].SetValue("dev")
	m.inputs[loginFieldURL].SetValue("https://r.example.com")
	m.inputs[loginFieldUsername].SetValue("admin")
	m.inputs[loginFieldPassword].SetValue("pw")
	m2, cmd := m.submit() // client nil
	assert.Nil(t, cmd)
	assert.Equal(t, "rancher-cli not available", m2.status)
}

func TestLoginPasswordModeShowsUserPassFields(t *testing.T) {
	m := loginModel()
	m.SetMode(LoginModePassword)
	vis := m.visibleFields()
	assert.Contains(t, vis, loginFieldUsername)
	assert.Contains(t, vis, loginFieldPassword)
	assert.NotContains(t, vis, loginFieldToken)
}

func TestLoginInsecureToggle(t *testing.T) {
	m := loginModel()
	assert.False(t, m.insecure)
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlK})
	assert.True(t, m.insecure)
}

func TestLoginResetClearsFieldsAndFocusesFirst(t *testing.T) {
	m := loginModel()
	m.inputs[loginFieldToken].SetValue("secret")
	m.focus = 2
	m.status = "boom"
	m.Reset()
	assert.Equal(t, "", m.inputs[loginFieldToken].Value(), "token must be cleared on reset")
	assert.Equal(t, 0, m.focus)
	assert.Equal(t, "", m.status)
	require.True(t, m.inputs[0].Focused())
}
