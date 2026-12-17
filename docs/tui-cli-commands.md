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

### `rancher-tui create [-f <file>.yaml]`

Without flags, launch the TUI **directly on the cluster-creation form**. Equivalent
to opening `rancher-tui` and selecting "Create cluster", but one step shorter.

- Takes **no** positional cluster-name argument — the name is entered in the form.
- Backed by `NewRootModelForCreate` / `RunCreateApp` (modern TUI). The old
  `model.Config` form-TUI path was removed.

With `-f`/`--file`, create a cluster **non-interactively from a YAML spec** (CI,
reproducible environments, GitOps):

```bash
rancher-tui create -f cluster.yaml
```

Behaviour:

- Parses the YAML into a `config.ClusterConfig` (see schema below).
- Validates it against the registry **before** provisioning via
  `config.(*Config).ValidateWithRegistry` (this is why that method is kept).
- Deploys through the standard `workflow.ModularRunner` pipeline — the same path
  the TUI deploy uses — and writes status/outputs back to `config.yaml`.
- Exits non-zero on parse, validation, or deploy failure, so it is script-friendly.

#### YAML schema

A spec is a top-level `name` plus the on-disk cluster sections. Auth lives in
`provider.config` (`access_key`/`secret_key`, or `profile`).

```yaml
name: demo                     # required — the cluster name
provider:
  type: aws
  config:
    region: us-east-1
    subnet_id: subnet-xxxx
    security_group_id: sg-xxxx
    instance_type: t3.xlarge
    distro: ubuntu
    # auth: an access key pair …
    access_key: AKIA...
    secret_key: ...
    # … or an AWS CLI profile instead:
    # profile: my-sso-profile
kubernetes:
  distribution: rke2           # rke2 | k3s
  config:
    rke2_version: v1.33.7+rke2r1
    cni: canal                 # canal | calico | cilium | flannel
ssh:
  key_name: my-key
  private_key_path: ~/.ssh/id_rsa
  user: ubuntu
cluster:
  node_prefix: demo-node
  instance_count: 1
rancher:
  deploy: true
  version: "2.11.7"
  bootstrap_password: admin
```

Open questions / future: multi-document (`---`) files to create several clusters
at once, and resolving a credential by name (from `cloud-credentials.yaml`)
instead of inlining auth.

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
