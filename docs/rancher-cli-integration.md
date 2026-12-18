# rancher-cli integration

How rancher-tui talks to a running Rancher to manage clusters live. This is the
day-1+ "control plane" path; the OpenTofu/Ansible deployer remains the day-0
bootstrap path.

- **Study material:** `../LEARN/rancher-cli.md` (the tool, its commands, its
  contract) and `../LEARN/os-keychains-and-secret-service.md` (credential storage).
- **Plan & sub-features:** `../feats/7-rancher-cli-integration.md`.
- **Epic:** GitHub #32; this runner is #38 (SF-1).

## Why rancher-cli, and why a subprocess

Instead of hand-writing an HTTP client for Steve (`/v1`) and Norman (`/v3`),
rancher-tui drives [`rancher-cli`](https://github.com/rancher/rancher-cli) — the
AI-native Rancher CLI, which already speaks every Rancher API behind one façade
and emits **one structured JSON envelope per run** (`cli.rancher.io/v1`), with
machine-readable errors and distinct exit codes.

The CLI's Go packages are `internal/` (not importable) and it is designed to be
driven as a subprocess, so rancher-tui invokes the `rancher` binary with
`-o json` and parses the envelope — the same pattern the deployer already uses for
`tofu`/`ansible`. This is implemented in **`internal/rancher/`** (the runner).

## Pinned version

rancher-cli is experimental and changes between releases, so rancher-tui pins a
version in one place:

```go
// internal/rancher/version.go
const RancherCLIVersion  = "v0.1.0-beta.2"   // the release we install and test against
const EnvelopeAPIVersion = "cli.rancher.io/v1" // the output contract we parse
```

- The installer passes `RancherCLIVersion` to the official `install.sh --version`
  (see #42 / packaging). At runtime the runner compares `rancher --version` to it
  and **warns** (does not fail) on a mismatch.
- The **real compatibility gate is the envelope `apiVersion`**: a run whose
  envelope is not `cli.rancher.io/v1` is rejected with `ErrIncompatibleAPIVersion`.
- **beta.2 vs later:** beta.2 selects the active Rancher with a stateful
  "current server" (`config use-server <name>`) and has **no `--profile`**. beta.3
  is expected to change login (likely `--profile` per call). Server selection is
  abstracted in the runner (see below), so adopting beta.3 means bumping the
  constant and swapping one internal path — callers are unaffected.

## The runner (`internal/rancher/`)

A thin, TUI-free library (so a future daemon or second UI could reuse it).

| File | Role |
|---|---|
| `version.go` | the pinned version + envelope-contract constants |
| `envelope.go` | `Envelope` / `Profile` decoding of the `cli.rancher.io/v1` document |
| `errors.go` | exit-code constants, `APIError`, `ExitError`, and `Is*` classifiers |
| `exec.go` | `commandRunner` seam + the `os/exec`-backed production runner |
| `client.go` | `Client`, `New`, version check, and the directory helpers |
| `run.go` | `Target`, `CommandSpec`, `Run`, and server selection |

Key behaviours:

- **One envelope per call.** `Run` appends `-o json`, decodes the envelope, and
  surfaces `warnings`. A list's `data` is a bare JSON array (never `.items`).
- **Typed errors.** A non-zero exit becomes an `*ExitError{ExitCode, API, Raw}`.
  Because beta.2 returns several auth errors (e.g. `NOT_LOGGED_IN`) with exit `2`,
  the classifiers (`IsAuth`, `IsNotFound`, `IsConflict`, `IsRBAC`,
  `IsPrimeRequired`, `IsTLSTrust`, `IsCredStoreUnavailable`, …) key on the API
  error **code** first and fall back to the exit code.
- **Server selection is abstracted and serialized.** Callers pass a logical
  `Target{Server, Cluster, Namespace}`. All calls run under one mutex; the runner
  issues `config use-server <server>` only when the target server changes, so
  background refetches against different Ranchers never race on the shared
  current-server state. (beta.3/main: this becomes `--profile` per call.)
- **Secrets never touch argv or logs.** Tokens are passed through `CommandSpec.Stdin`
  (for `--token-stdin`), never as arguments; the logger redacts and never logs stdin.

Usage sketch (consumed by SF-2 and later):

```go
c, err := rancher.New(rancher.Options{})          // defaults to the pinned binary + dirs
env, err := c.Run(ctx, rancher.CommandSpec{
    Args:   []string{"get", "clusters"},
    Target: rancher.Target{Server: "dev"},
})
// env.Data is a bare array; env.Warnings is surfaced to the user.
```

## On-disk layout (rancher-tui-owned)

rancher-tui keeps the binary and rancher-cli's config **isolated from the user's
own `~/.config/rancher`**, under its data directory
(`$XDG_DATA_HOME/rancher-tui`, or `~/.local/share/rancher-tui`):

| Path | Contents |
|---|---|
| `~/.local/share/rancher-tui/bin/rancher` | the pinned rancher-cli binary (invoked by absolute path, avoiding the name clash with the classic `rancher` CLI) |
| `~/.local/share/rancher-tui/rancher-cli/` | `RANCHER_CLI_CONFIG_DIR` — rancher-cli's `config.yaml` (server entries; **no tokens**) and its state |

Resolved by `rancher.DataDir()`, `rancher.DefaultBinary()`,
`rancher.DefaultConfigDir()`.

**Binary resolution** (precedence): an explicit `Options.Binary` → the
`RANCHER_TUI_RANCHER_BIN` env var → `DefaultBinary()` when it exists → a `rancher`
found on `PATH` (dev convenience — may be the classic CLI, so prefer the first
three) → otherwise `DefaultBinary()` so the error names the expected install path.
For local development you can therefore point the TUI at your installed CLI with
`RANCHER_TUI_RANCHER_BIN=$(command -v rancher)`; the packaged install (#42) puts
the pinned binary at `DefaultBinary()`.

**Credentials (API tokens) are never written here**:
rancher-cli stores them in the OS keychain (or a `0600` file where no keychain is
available — see `../LEARN/os-keychains-and-secret-service.md`). rancher-tui never
writes a Rancher token to disk itself.

## What this runner does not do (other sub-features)

Auth modal + server switcher (SF-2, #39), live resource views + in-memory store
per server (SF-4, #41), downstream cluster lifecycle (SF-5, #40), the reusable
dry-run/apply loop (SF-6), and binary installation/packaging (#42) build on this
runner. See `../feats/7-rancher-cli-integration.md`.
