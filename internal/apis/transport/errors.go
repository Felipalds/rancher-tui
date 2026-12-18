package transport

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// APIError is a non-2xx response from a Rancher API. Status is always set; Code
// and Message come from Rancher's error body ({type:"error", status, code,
// message}) when present, otherwise Message holds the raw body. Callers classify
// with the Is* helpers rather than comparing Status directly.
type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("rancher api error %d (%s): %s", e.Status, e.Code, e.Message)
	}
	return fmt.Sprintf("rancher api error %d (%s)", e.Status, e.Code)
}

// parseAPIError builds an *APIError from a failed response, preferring Rancher's
// structured error body and falling back to the trimmed raw body.
func parseAPIError(status int, body []byte) error {
	e := &APIError{Status: status}
	var parsed struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &parsed); err == nil && (parsed.Message != "" || parsed.Code != "") {
		e.Code = parsed.Code
		e.Message = parsed.Message
	} else {
		e.Message = strings.TrimSpace(string(body))
	}
	return e
}

// IsNotFound reports whether err is a 404 from the API.
func IsNotFound(err error) bool { return statusIs(err, http.StatusNotFound) }

// IsUnauthorized reports whether err is a 401 (bad or missing token).
func IsUnauthorized(err error) bool { return statusIs(err, http.StatusUnauthorized) }

// IsForbidden reports whether err is a 403 (RBAC denial).
func IsForbidden(err error) bool { return statusIs(err, http.StatusForbidden) }

// IsConflict reports whether err is a 409 (optimistic-lock / already-exists).
func IsConflict(err error) bool { return statusIs(err, http.StatusConflict) }

func statusIs(err error, status int) bool {
	var e *APIError
	return errors.As(err, &e) && e.Status == status
}
