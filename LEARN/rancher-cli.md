# rancher-cli — study notes (the AI-native CLI we will integrate)

> Study material, not code docs. Companion to `steve-api.md` (`/v1`) and
> `norman-api.md` (`/v3`). This file is about the **tool** we will drive from
> rancher-tui to talk to a running Rancher.

## 0. Which "rancher cli"? (read this first)

There are **two** different tools, both shipping a binary called `rancher`:

| | `github.com/rancher/cli` (classic) | `github.com/rancher/rancher-cli` (**this one**) |
|---|---|---|
| Nature | Original Go CLI, interactive | Greenfield **AI-native** rewrite |
| Output | Human tables, ad-hoc | **One structured JSON/YAML envelope per run** (`cli.rancher.io/v1`) |
| Errors | Text | **Machine-readable** `{code,message,hint,retryable}` + **distinct exit codes** |
| Safety | Mostly immediate | **Server-side dry-run before every change**, explicit `--apply`/`--yes` gates |
| Self-describe | `--help` only | **`rancher schema`** describes every command/flag/kind/gate at runtime |
| Compat | lockstep w/ Rancher | Rancher **2.14+** |
| Status | Supported, being superseded | **Experimental**, under heavy development |

Issue #32 links `rancher/rancher-cli` — **the AI-native one**, and it is by far
the better fit for a TUI: we can parse one JSON doc per call, branch on exit
codes, and discover the whole surface from `schema` instead of hardcoding it.
It is also **the primary, official CLI going forward** — the successor the classic
CLI's README points to.

**Authorship / ownership:** written essentially single-handedly by **Peter
Matseykanets** (`peter.matseykanets@suse.com`) — repo initialized Jul 2026, ~1420
of its commits are his (the rest is the renovate bot). CODEOWNERS: the
`@rancher/collie` team. Worth knowing for questions, context, and version skew.

### 0.1 Version pin: we target beta.2 (not main) — the surfaces differ

rancher-tui pins the **released `v0.1.0-beta.2`**. The clone's `COMMANDS.md`/
`REFERENCE.md` are from `main`, which is **ahead** of beta.2 and changed the
auth/connection model. Peter confirmed: lock beta.2 now; **beta.3 is coming with
login changes (likely `--profile`)** and we adapt then. The big difference:

| Concern | **beta.2 (pinned)** | main (future) |
|---|---|---|
| A configured Rancher | a **server entry** | a **profile** |
| Select which Rancher | **stateful "current server"**: `config use-server <name>` | `--profile <name>` per call (+ `RANCHER_CLI_PROFILE`) |
| List them | `config list-servers` | `auth list-profiles` |
| Remove one | `config delete-server <name>` | `auth delete-profile <name>` |
| Validate | `auth status` (current server) | `auth status [<name>]` |

Design consequence: rancher-tui **abstracts server selection in the runner** — on
beta.2 it serializes calls and sets the current server (`use-server`) only when the
target changes (race-free); on beta.3/main it swaps to `--profile`. Everything else
(the envelope, exit codes, `get`/`inspect`/mutation safety) is the same.

Both repos are cloned locally for reference:
- `~/SUSE/repos/rancher-cli` — the AI-native CLI (our target)
- `~/SUSE/repos/rancher-cli-classic` — the classic CLI (migration reference only)

## 1. Install

```bash
# Linux / macOS — installs `rancher` + `rancher-credential-vault` into ~/.local/bin
curl --proto '=https' --tlsv1.2 -fsSL \
  https://raw.githubusercontent.com/rancher/rancher-cli/main/install.sh | sh

# pick a specific release / the newest prerelease
curl ... install.sh | sh -s -- --version v0.1.0-beta.2
curl ... install.sh | sh -s -- --pre        # needs jq or python3 on PATH
curl ... install.sh | sh -s -- --dry-run    # show what it would do, write nothing
```

- No GitHub account/token needed. Checksums always verified against `SHA256SUMS`;
  build provenance verified when a logged-in `gh` ≥ 2.68 is present.
- Puts binaries in `~/.local/bin` (no root). Make sure that is on your `PATH`.
- **Name clash:** both this and the classic CLI are `rancher`; first on `PATH`
  wins. Our project's deployer is `rancher-tui`, so no clash with us — but if you
  have the classic CLI installed, rename one.
- Update = rerun the install command (atomic switch). Rollback = `--version <tag>`.

Build from source (Go 1.27) for inspection:
```bash
cd ~/SUSE/repos/rancher-cli && make build   # → bin/rancher
# NEVER run bin/rancher directly for manual testing; use the isolated wrapper:
scripts/dev auth status        # forces an isolated config dir + file cred store
```

## 2. The five design properties that matter to us

These are exactly what make it integration-friendly:

1. **Structured, versioned output** — nearly every command prints one JSON doc
   under `-o json` (YAML under `-o yaml`), stamped `apiVersion: cli.rancher.io/v1`.
2. **Self-describing** — `rancher schema` lists every command, flag, kind, gate.
   An integration can learn the CLI at runtime instead of hardcoding.
3. **Machine-readable errors** — same envelope shape as success, error under
   `data.error` with `code`/`message`/`hint`/`retryable`.
4. **Distinct exit codes** — act on the code without parsing output.
5. **Dry-run/apply safety** — a server-computed preview before every change, with
   explicit gates (`--apply`, `--yes`, `--allow-deprecated`) for destructive ops.

### The envelope (success)

```json
{
  "apiVersion": "cli.rancher.io/v1",
  "kind": "ClusterList",
  "data":  [ /* bare array for lists — NEVER .items */ ],
  "warnings": [],
  "profile": { "name": "prod", "credential": { "source": "stored" } }
}
```

- Read `data`; **surface `warnings`**. A list `data` is a **bare array**.
- `data[].metadata.name` is the **id**; `data[].spec.displayName` is the pretty
  name shown in tables (clusters, projects).
- `profile` reports which profile/credential the run used (from `config.yaml`, no
  network call).

### The envelope (error, on stderr)

```json
{ "apiVersion": "cli.rancher.io/v1", "kind": "Error",
  "data": { "error": { "code": "NOT_FOUND", "message": "...",
            "hint": "rancher get cluster 'c-m-abc'", "retryable": false } } }
```

**Check the exit code first**, then read `data` — on success `data` is an array,
on failure it is an object with `error`. A pipe that assumes the array shape
would read an error as one data item.

### Exit codes (the contract)

`0` ok · `2` usage/validation/confirmation · `3` auth · `4` not-found ·
`5` conflict/precondition · `6` RBAC · `8` lock-timeout · `9` Prime required ·
`10` TLS trust · `11` capability unsupported · `14` credential store unavailable ·
`15` config from another release · `130` interrupted · `1` generic.
(`access can/who-can/explain` also use `12` denied, `13` unknown.)

## 3. Configuration & state — where it keeps things (important for us)

- **Config file:** `${XDG_CONFIG_HOME:-~/.config}/rancher/config.yaml` (mode `0600`).
  Holds `version`, `profiles` (one user on one Rancher server each),
  `defaultProfile`, `pluginLogins` (kubectl exec-plugin logins), `credentialStore`,
  `completion`, `readOnly`, `telemetry`. **Credentials are NOT stored here.**
- **Credentials:** OS keychain or a `0600` file, or a pluggable credential helper
  (`CREDENTIAL_HELPERS.md`). Choose with
  `rancher auth login <name> --credential-store keychain|file|auto|exec:<name>`.
- **Directory precedence:** `--config <dir>` > `RANCHER_CLI_CONFIG_DIR` >
  `$XDG_CONFIG_HOME/rancher` > `~/.config/rancher`.
- **No SQLite, no cached cluster state.** The CLI does **not** keep a local
  mirror of Rancher resources. "Fetch state" = a **live** `rancher get <kind>
  -o json` each time. (This matters for our sub-issue wording — see the feats
  doc. Any caching/watch store is ours to build, on top of live reads.)
- **Isolation for scripted runs:** set `RANCHER_CLI_CONFIG_DIR=<tmp>` and
  `RANCHER_CLI_CREDENTIAL_STORE=file` so a run never touches the operator's real
  config or keychain. (We'll want this for tests.)

## 4. Full command catalog (by group)

Fixed commands below; **plus** generated `get`/`patch`/`delete` for **73 kinds**
(delete only where deletable) = 189 generated + fixed = **276 total**. The live,
version-correct list is always `rancher schema --all -o json`.

> **⚠️ The catalog below is from `main` (ahead of our pin).** rancher-tui pins the
> **released `v0.1.0-beta.2`**, whose auth/connection surface is DIFFERENT — see the
> "beta.2 vs main" box in §0.1. Always verify against the installed `rancher schema`.

### Authentication (`auth`) — *main*
`login [<name>] [--url] [--default]` · `logout [--all]` · `status [<name>]` ·
`list-profiles` · `set-default-profile [--clear]` · `delete-profile <name>` ·
`set-server-ca <name>` · `get-token` (kubectl exec plugin) · `list-tokens` ·
`delete-token`.

### Configuration (`config`) — *main*
`path` · `status` (config diagnostics — first stop when something's off) ·
`edit` (validated temp copy, never in place) · `set-completion` · `set-token-reuse`.

### Create
`create project` · `create namespace` · `create secret` · `create resource -f
<file|->` (any Kubernetes YAML) · `create token` · `create kubeconfig`
(server-side, embedded, revocable) · `create cluster` (imported/custom/node-driver)
· `create machine-config <kind>` · `create cloud-credential <driver>` ·
`create user` · `create password-change-request` · `create oidc-client` (Prime).

### Projects & access
`project add-namespace` · `project move-namespace` · `project remove-namespace` ·
`grant <subject>` · `revoke <subject>`.

### Cluster scaling & autoscaling (`cluster`)
`scale --pool --nodes` · `set-autoscaling`/`clear-autoscaling`/`pause-autoscaling`/
`resume-autoscaling` (Prime) · `upgrade --k8s-version` · `set-upgrade-strategy` ·
`save-etcd-snapshot` · `restore-etcd-snapshot --snapshot`.

### Nodes (`node`)
`drain <node> --cluster` · `stop-drain`. Read state with
`get management-node --cluster <c>`.

### Read & inspect
`get <kind> [name...]` (73 kinds) · `get cloud-credential` · `get
kubernetes-versions` · `inspect cluster|pod|deployment|project|user` (composite,
one-call reads) · `charts --cluster` · `images` · `usage`.

### Apps (Helm via Rancher)
`app install` · `app upgrade` · `app uninstall`. Rancher runs Helm in its own pod;
the CLI runs no local `helm`.

### Extensions (Rancher UI plugins)
`extension add-repository` · `extension list` · `extension install`/`upgrade`/
`uninstall`.

### Access (RBAC Q&A — the differentiator)
`access can <verb> [res]` · `access list` · `access who-can` · `access explain` ·
`access clusters` (which clusters you can reach) · `access projects`.

### Logs & support
`logs <target>` (server/agent/fleet-agent/webhook/…) · `support-bundle`.

### kubectl integration
`kubeconfig` (local exec-plugin kubeconfig) · `token` (legacy exec shim).

### Discovery & tooling
`schema [command|kind|group]` · `completion <bash|zsh|fish|pwsh>` ·
`skill install|uninstall|status`.

### Telemetry
`telemetry status|on|off|reset|show|upload` (recording on by default; **release
builds send nothing** — events stay local).

## 5. Quickstart — learn it by doing (beta.2 commands)

```bash
# 1. Add + log into each Rancher (login with --url adds the server entry too)
rancher auth login prod  --url https://rancher.example.com
rancher auth login dev   --url https://rancher-dev.example.com
#    (prompts for the token, or pipe it: ... --token-stdin)

# 2. List your Ranchers; switch the current one; confirm the session
rancher config list-servers
rancher config use-server dev
rancher auth status                    # against the current server

# 3. Read clusters of the current server (shows the cluster id you need next)
rancher get clusters
rancher get namespaces team-a ci --cluster c-m-abc123   # list, in the order typed

# 4. Make a change — ALWAYS preview, then apply
rancher create project web --cluster c-m-abc123 --dry-run
rancher create project web --cluster c-m-abc123 --apply
rancher delete project web --cluster c-m-abc123 --apply --yes   # destructive → --yes

# cleanup
rancher auth logout                    # current server
rancher config delete-server dev       # remove a server + its stored credential
```

> On **main** (future), steps 1–3 differ: `auth login <name> --url --default`,
> `auth list-profiles`, and `--profile <name>` per call instead of `use-server`.

### Safety loop (memorize)
- `--dry-run` previews (server-computed), changes nothing. Needs the **same RBAC
  verb** as the write — an `RBAC` error on dry-run means the write is denied too.
- No `--dry-run`/`--apply` on a mutating command → refused with
  `CONFIRMATION_REQUIRED`, and the message names the exact flags to add.
- `--apply` = "make the change". `--yes` = "I saw it's destructive" (every
  `delete`/`revoke`, sensitive kinds, one-shot secrets). `--allow-deprecated` for
  deprecated APIs.
- Updates/deletes carry a `resourceVersion` precondition from their own dry-run:
  if the object changed in between, the apply fails with exit `5` instead of
  clobbering. `delete` waits until the object is gone (`--timeout`, default 5m).

## 6. Cool features worth learning (and reusing in rancher-tui)

- **`rancher schema` as a live map.** `schema -o json` (overview), `schema get pod
  -o json` (one command's contract), `schema --search kubeconfig`, `schema --common`
  (error codes, global flags, env vars), `schema --all -o json` (~650 KB full
  manifest — for tools, write to file, don't print). This is how we can build
  menus/forms **dynamically** instead of hardcoding — mirrors our Steve
  schema-driven-tables idea.
- **`access who-can` / `access explain`.** Reverse-RBAC and a full explanation of
  *why* a decision was made (the binding, role, and the Rancher chain behind it).
  Maps straight to our planned "who-can" explorer (Milestone 5.4).
- **`inspect *` composites.** One call returns an object + its related objects
  (pod = describe + recent logs; cluster = identity, machine pools, members,
  registration commands). Great for detail panes.
- **`-o template=<go-template>`.** Filter inside one call without piping to jq —
  e.g. `rancher get kubeconfigs -o 'template={{range .}}{{.metadata.name}}
  {{"\n"}}{{end}}'`. Useful when a call budget is tight.
- **Waits.** `rancher get cluster c-abc --wait --for condition=Ready --timeout 10m`;
  `--for state=running` on pods; `delete ... --timeout` waits until gone. Exit code
  is authoritative when only the verdict matters.
- **`support-bundle`** — one tar.gz of everything Rancher's API can reach.
- **Read-only mode** — `--read-only` / `RANCHER_CLI_READONLY` refuses mutations
  before any network call (a courtesy gate; pair with a read-only RBAC token for
  real enforcement).
- **Agent skill** — `rancher skill install` drops a full Agent-Skills-standard
  skill (`skills/rancher/SKILL.md` + `references/`) teaching an agent to drive it.
  Worth reading even for human integrators; it's the clearest usage guide.

## 7. How we'll call it from rancher-tui (integration shape)

- **Invoke as a subprocess**, always with `-o json`, and **branch on the exit
  code** before parsing `data`. The `internal/` packages of rancher-cli are Go
  `internal/` (not importable), and the tool is *designed* to be shelled out to —
  this mirrors how the project already runs `tofu`/`ansible`.
- **Discover via `schema`** at connect-time to adapt to the server's version.
- **State is live:** `rancher get <kind> -o json` per read. Any cache/watch store
  is ours (Milestone 0), layered on top. There is no SQLite to tap.
- **Mutations** go through dry-run → show the Effect/diff → apply, surfacing the
  structured error (code + hint) on failure. This fits our "confirm destructive
  ops" UX spine.
- **Isolation in tests:** `RANCHER_CLI_CONFIG_DIR=<tmpdir>` +
  `RANCHER_CLI_CREDENTIAL_STORE=file`.

See `feats/7-rancher-cli-integration.md` for the proposed build order and
sub-features.

## 8. Local references (in the clone)

| File | What |
|---|---|
| `README.md` | Overview, install, safety model, output/exit codes, config |
| `COMMANDS.md` | Full command catalog by group |
| `REFERENCE.md` | ~400 KB operational reference (kinds/verbs, provisioning, composites, formats, TLS) |
| `SURFACE.md` | The 21 surface conventions every command/flag follows |
| `AGENTS.md` | Build/test rules + how agents are expected to use it |
| `skills/rancher/SKILL.md` + `references/*.md` | The agent skill — the best usage guide |
| `CREDENTIAL_HELPERS.md` | Credential-helper protocol |
| `MIGRATING.md` | Old (classic) command → new command mapping |
