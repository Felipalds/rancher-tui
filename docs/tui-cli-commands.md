# rancher-tui — CLI commands

`rancher-tui` is primarily a fullscreen TUI, but it also exposes a few
non-interactive subcommands for scripting and quick inspection. This is the
reference for all of them.

```
rancher-tui [command]
```

Running `rancher-tui` with no command launches the fullscreen TUI on the
dashboard.

## Commands

### `rancher-tui`

Launch the fullscreen Bubbletea TUI on the **dashboard**. From there you navigate
to cluster creation, the cluster list, credentials, profiles, AMIs, etc.
(neovim-style keys; `?` for which-key help).

### `rancher-tui create`

Launch the TUI **directly on the cluster-creation form**. Equivalent to opening
`rancher-tui` and selecting "Create cluster", but one step shorter.

- Takes **no** positional cluster-name argument — the name is entered in the form.
- Backed by `NewRootModelForCreate` / `RunCreateApp` (modern TUI). The old
  `model.Config` form-TUI path was removed.

### `rancher-tui list`

Print all known clusters (from `config.yaml`) as a table: name, status, node
count, region, created-at, Rancher URL. Prints a hint to run `rancher-tui create`
when there are none.

### `rancher-tui delete <cluster-name>`

Tear down a cluster and remove it from `config.yaml`.

- `--force`, `-f` — skip the confirmation prompt.

### `rancher-tui list-providers`

List the registered cloud providers (currently: `aws`).

### `rancher-tui list-orchestrators`

List the registered Kubernetes orchestrators (currently: `rke2`, `k3s`,
`docker`).

### `rancher-tui completion [shell]`

Standard Cobra-generated shell completion script.

## Planned — non-interactive create from YAML

> Status: **planned, not yet implemented.** Captured here so the requirement is
> not lost.

`create` should also accept a cluster spec file, so clusters can be created
without the interactive form (CI, reproducible environments, GitOps):

```bash
# create one or more clusters from a YAML spec, no TUI
rancher-tui create -f cluster.yaml
rancher-tui create --file cluster.yaml
```

Intended behaviour:

- Parse the YAML into the modern `config.Config` (provider, orchestrator,
  provider/orchestrator config, SSH, etc.).
- Validate it against the registry **before** provisioning — this is exactly what
  `config.(*Config).ValidateWithRegistry` does, so that method is **kept** for
  this feature rather than deleted.
- Deploy via the standard `workflow.ModularRunner` pipeline (same path the TUI
  deploy uses), writing status back to `config.yaml`.
- Non-zero exit on validation or deploy failure, so it is script-friendly.

Implementation notes / open questions:

- A programmatic (non-TUI) create entry point is needed again — the previous
  `cluster.CreateClusterNew` was removed with the legacy CLI; a YAML-driven path
  would reinstate an equivalent that takes a parsed `config.Config`.
- Decide the YAML schema: reuse the on-disk `ClusterConfig`/`Config` shape, or a
  slimmer user-facing spec mapped onto it.
- Decide multi-document support (`---`) for creating several clusters in one file.
