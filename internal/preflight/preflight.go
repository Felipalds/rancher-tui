// Package preflight checks that the external CLI tools the deployer shells out
// to are installed before the user starts a deployment that would fail halfway
// through. It is pure logic (only a PATH lookup) so it can be called cheaply
// from the TUI and unit-tested with a stubbed lookup.
package preflight

import "os/exec"

// lookPath wraps exec.LookPath so tests can stub PATH resolution.
var lookPath = exec.LookPath

// Tool describes an external binary the cloud deploy path requires.
type Tool struct {
	// Name is the executable looked up in PATH.
	Name string
	// Hint is a short human explanation of what the tool is for / how to get it.
	Hint string
}

// CloudTools are the binaries a cloud (AWS) cluster deployment shells out to:
// OpenTofu to provision infrastructure and ansible-playbook to configure nodes.
var CloudTools = []Tool{
	{Name: "tofu", Hint: "OpenTofu — provisions infrastructure (install: opentofu)"},
	{Name: "ansible-playbook", Hint: "Ansible — configures the nodes (install: ansible)"},
}

// MissingTools returns the CloudTools not found in PATH, preserving order. The
// result is nil when every tool is present, so callers can test with len() == 0.
func MissingTools() []Tool {
	return missingFrom(CloudTools)
}

// missingFrom returns the subset of tools not resolvable in PATH.
func missingFrom(tools []Tool) []Tool {
	var missing []Tool
	for _, t := range tools {
		if _, err := lookPath(t.Name); err != nil {
			missing = append(missing, t)
		}
	}
	return missing
}

// Names returns just the executable names of the given tools, for compact
// messages like "tofu, ansible-playbook".
func Names(tools []Tool) []string {
	names := make([]string, 0, len(tools))
	for _, t := range tools {
		names = append(names, t.Name)
	}
	return names
}
