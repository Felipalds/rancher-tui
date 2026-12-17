package rancher

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestExitErrorMessage(t *testing.T) {
	t.Run("uses the API error code and message when present", func(t *testing.T) {
		e := &ExitError{
			ExitCode: ExitValidation,
			API: &APIError{
				Code:    "NOT_LOGGED_IN",
				Message: "not logged in and no RANCHER_CLI_URL set",
				Hint:    "rancher auth login --url <url>",
			},
		}
		msg := e.Error()
		assert.Contains(t, msg, "NOT_LOGGED_IN")
		assert.Contains(t, msg, "not logged in")
	})

	t.Run("falls back to raw output when the envelope could not be parsed", func(t *testing.T) {
		e := &ExitError{ExitCode: 1, Raw: "panic: boom"}
		assert.Contains(t, e.Error(), "panic: boom")
		assert.Contains(t, e.Error(), "1")
	})
}

func TestClassifierHelpers(t *testing.T) {
	// In beta.2 NOT_LOGGED_IN and VALIDATION both exit 2, so auth detection must
	// key on the API code, not the exit code alone.
	notLoggedIn := &ExitError{ExitCode: ExitValidation, API: &APIError{Code: "NOT_LOGGED_IN"}}
	validation := &ExitError{ExitCode: ExitValidation, API: &APIError{Code: "VALIDATION"}}

	cases := []struct {
		name string
		err  error
		fn   func(error) bool
		want bool
	}{
		{"not-logged-in is auth", notLoggedIn, IsAuth, true},
		{"not-logged-in helper", notLoggedIn, IsNotLoggedIn, true},
		{"validation is not auth", validation, IsAuth, false},
		{"validation is validation", validation, IsValidation, true},
		{"auth by exit 3", &ExitError{ExitCode: ExitAuth}, IsAuth, true},
		{"not found by code", &ExitError{ExitCode: ExitNotFound, API: &APIError{Code: "NOT_FOUND"}}, IsNotFound, true},
		{"conflict by exit 5", &ExitError{ExitCode: ExitConflict}, IsConflict, true},
		{"rbac by exit 6", &ExitError{ExitCode: ExitRBAC}, IsRBAC, true},
		{"prime by exit 9", &ExitError{ExitCode: ExitPrimeRequired}, IsPrimeRequired, true},
		{"tls by exit 10", &ExitError{ExitCode: ExitTLSTrust}, IsTLSTrust, true},
		{"cred store by exit 14", &ExitError{ExitCode: ExitCredStoreUnavailable}, IsCredStoreUnavailable, true},
		{"nil error", nil, IsAuth, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.fn(tc.err))
		})
	}
}

func TestClassifiersUnwrapWrappedErrors(t *testing.T) {
	wrapped := fmt.Errorf("running command: %w", &ExitError{ExitCode: ExitTLSTrust})
	assert.True(t, IsTLSTrust(wrapped), "helpers must unwrap with errors.As")
}
