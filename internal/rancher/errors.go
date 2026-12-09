package rancher

import (
	"encoding/json"
	"errors"
	"fmt"
)

// rancher-cli exit codes (see REFERENCE.md "error codes"). Note: in beta.2
// several auth errors (including NOT_LOGGED_IN) still exit 2, so classifiers key
// on the API error code first and fall back to the exit code.
const (
	ExitOK                    = 0
	ExitGeneric               = 1
	ExitValidation            = 2 // usage/validation/confirmation
	ExitAuth                  = 3
	ExitNotFound              = 4
	ExitConflict              = 5 // conflict/precondition
	ExitRBAC                  = 6
	ExitLockTimeout           = 8
	ExitPrimeRequired         = 9
	ExitTLSTrust              = 10
	ExitCapabilityUnsupported = 11
	ExitCredStoreUnavailable  = 14
	ExitConfigVersion         = 15
	ExitInterrupted           = 130
)

// ErrIncompatibleAPIVersion is returned when a run succeeds but its envelope
// apiVersion is not the one this package understands (EnvelopeAPIVersion).
var ErrIncompatibleAPIVersion = errors.New("rancher-cli: incompatible envelope apiVersion")

// APIError is the structured error rancher-cli returns under data.error.
type APIError struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Hint      string `json:"hint"`
	Retryable bool   `json:"retryable"`
}

// ExitError is a failed rancher-cli run. API is set when the error envelope was
// parsed; otherwise Raw holds the raw stderr/stdout so nothing is lost.
type ExitError struct {
	ExitCode int
	API      *APIError
	Raw      string
}

func (e *ExitError) Error() string {
	if e.API != nil {
		if e.API.Hint != "" {
			return fmt.Sprintf("rancher-cli (%s, exit %d): %s\n  hint: %s",
				e.API.Code, e.ExitCode, e.API.Message, e.API.Hint)
		}
		return fmt.Sprintf("rancher-cli (%s, exit %d): %s", e.API.Code, e.ExitCode, e.API.Message)
	}
	return fmt.Sprintf("rancher-cli exited %d: %s", e.ExitCode, e.Raw)
}

// parseAPIError extracts the APIError from an error envelope's Data
// (shape: {"error": {...}}). It returns nil if Data has no error object.
func parseAPIError(data json.RawMessage) *APIError {
	var wrap struct {
		Error *APIError `json:"error"`
	}
	if err := json.Unmarshal(data, &wrap); err != nil {
		return nil
	}
	return wrap.Error
}

// asExitError unwraps err to an *ExitError, if any.
func asExitError(err error) (*ExitError, bool) {
	var e *ExitError
	if errors.As(err, &e) {
		return e, true
	}
	return nil, false
}

// hasCode reports whether err is an ExitError whose API code equals code.
func hasCode(err error, code string) bool {
	e, ok := asExitError(err)
	return ok && e.API != nil && e.API.Code == code
}

// hasExit reports whether err is an ExitError with the given exit code.
func hasExit(err error, exit int) bool {
	e, ok := asExitError(err)
	return ok && e.ExitCode == exit
}

// IsNotLoggedIn reports a missing session (API code NOT_LOGGED_IN).
func IsNotLoggedIn(err error) bool { return hasCode(err, "NOT_LOGGED_IN") }

// IsValidation reports a usage/validation error.
func IsValidation(err error) bool { return hasCode(err, "VALIDATION") || hasExit(err, ExitValidation) }

// IsAuth reports an authentication problem (NOT_LOGGED_IN/AUTH, or exit 3).
func IsAuth(err error) bool {
	return hasCode(err, "NOT_LOGGED_IN") || hasCode(err, "AUTH") || hasExit(err, ExitAuth)
}

// IsNotFound reports a missing resource.
func IsNotFound(err error) bool { return hasCode(err, "NOT_FOUND") || hasExit(err, ExitNotFound) }

// IsConflict reports a conflict/precondition failure (resource changed).
func IsConflict(err error) bool { return hasCode(err, "CONFLICT") || hasExit(err, ExitConflict) }

// IsRBAC reports a permission denial from the server.
func IsRBAC(err error) bool { return hasCode(err, "RBAC") || hasExit(err, ExitRBAC) }

// IsPrimeRequired reports a capability that needs Rancher Prime.
func IsPrimeRequired(err error) bool {
	return hasCode(err, "PRIME_REQUIRED") || hasExit(err, ExitPrimeRequired)
}

// IsTLSTrust reports a TLS trust problem with the server certificate.
func IsTLSTrust(err error) bool { return hasCode(err, "TLS_TRUST") || hasExit(err, ExitTLSTrust) }

// IsCredStoreUnavailable reports that the credential store could not be reached
// (e.g. a headless box with no D-Bus session bus); callers should offer the file
// store. See LEARN/os-keychains-and-secret-service.md.
func IsCredStoreUnavailable(err error) bool {
	return hasCode(err, "CREDENTIAL_STORE_UNAVAILABLE") || hasExit(err, ExitCredStoreUnavailable)
}
