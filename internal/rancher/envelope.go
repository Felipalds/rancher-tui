package rancher

import (
	"encoding/json"
	"fmt"
)

// Envelope is the single JSON document rancher-cli prints per run under
// `-o json`, versioned by APIVersion. For a list command Data is a bare JSON
// array (never wrapped in `.items`); otherwise it is an object. For an error the
// Kind is "Error" and Data holds the error object (see parseAPIError).
type Envelope struct {
	APIVersion string          `json:"apiVersion"`
	Kind       string          `json:"kind"`
	Data       json.RawMessage `json:"data"`
	Warnings   []string        `json:"warnings"`
	Profile    *Profile        `json:"profile,omitempty"`
}

// Profile reports which profile/server a run used and where its credential came
// from, as the loaded config records it (no server round-trip).
type Profile struct {
	Name       string      `json:"name"`
	URL        string      `json:"url"`
	User       string      `json:"user"`
	ChosenBy   string      `json:"chosenBy"`
	Credential *Credential `json:"credential,omitempty"`
}

// Credential names where a run's credential came from (e.g. "stored").
type Credential struct {
	Source string `json:"source"`
}

// parseEnvelope decodes a rancher-cli JSON document into an Envelope.
func parseEnvelope(b []byte) (*Envelope, error) {
	var e Envelope
	if err := json.Unmarshal(b, &e); err != nil {
		return nil, fmt.Errorf("decoding rancher-cli envelope: %w", err)
	}
	return &e, nil
}
