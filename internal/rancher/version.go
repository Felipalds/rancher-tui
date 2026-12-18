// Package rancher is a thin runner around the rancher-cli binary (executable
// named "rancher"). It invokes the CLI as a short-lived subprocess with
// `-o json`, decodes the `cli.rancher.io/v1` envelope into typed values, maps
// exit codes to typed errors, and abstracts "which Rancher a call targets" so
// the rest of rancher-tui never deals with the CLI's process model directly.
//
// It is the foundation for the auth/connection, live-view and management
// features; it performs no TUI work itself.
package rancher

// RancherCLIVersion is the rancher-cli release rancher-tui is pinned to, built
// and tested against. The installer passes it to `install.sh --version`, and the
// runtime compares `rancher --version` against it. Bump it in this one place.
//
// beta.2 selects the active Rancher with a stateful "current server"
// (`config use-server <name>`) and has no `--profile`. beta.3 is expected to
// change login (likely `--profile` per call); when it lands, bump this constant
// and swap the selection path in run.go — callers are unaffected.
const RancherCLIVersion = "v0.1.0-beta.2"

// EnvelopeAPIVersion is the rancher-cli output contract this package parses. It
// is the real compatibility gate: a run whose envelope apiVersion differs is
// rejected (see ErrIncompatibleAPIVersion), regardless of the binary's semver.
const EnvelopeAPIVersion = "cli.rancher.io/v1"
