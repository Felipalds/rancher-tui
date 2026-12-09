package views

import (
	"testing"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// loginModel builds a ServerLoginModel with three inputs but no client (so
// submit stops at validation / "not available" without touching the network).
func loginModel() ServerLoginModel {
	name := textinput.New()
	url := textinput.New()
	token := textinput.New()
	token.EchoMode = textinput.EchoPassword
	return ServerLoginModel{inputs: []textinput.Model{name, url, token}}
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
