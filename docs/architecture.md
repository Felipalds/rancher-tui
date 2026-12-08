# Architecture

## Overview

rancher-tui follows a **Provider/Orchestrator** pattern. Cloud providers (AWS) handle infrastructure provisioning via OpenTofu templates. Orchestrators (RKE2, K3s) handle Kubernetes deployment via Ansible playbooks. A thread-safe registry connects them at runtime.

```
+-------------------------------------+
|         User Interface              |
|    (Fullscreen TUI / CLI)           |
+-----------------+-------------------+
                  |
                  v
+-------------------------------------+
|      Configuration Layer            |
|  config.yaml      (clusters)        |
|  cloud-credentials.yaml (secrets)   |
|  profiles.yaml    (infra presets)   |
|  amis.yaml        (AMI catalog)     |
+-----------------+-------------------+
                  |
                  v
+-------------------------------------+
|         Core Registry               |
|  Providers (AWS)                    |
|  Orchestrators (RKE2, K3s)         |
+-----------------+-------------------+
                  |
            +-----+-----+
            v           v
      +---------+  +-----------+
      |Provider |  |Orchestr.  |
      | (AWS)   |  |(RKE2/K3s) |
      +----+----+  +-----+-----+
           |              |
           v              v
      +---------+  +-----------+
      |OpenTofu |  |  Ansible  |
      |Templates|  | Playbooks |
      +---------+  +-----------+
```

## Target Architecture (live Rancher client)

The current architecture (above) is the **day-0 deployer**. The project is adding its primary
mode: a **live client for a running Rancher** (k9s/neovim-class). Rancher is the backend; the
TUI reads and controls what it manages, and the deployer is demoted to the bootstrap path.
(Vision: `feats/6-rancher-control-plane-tui.md`; build order: `feats/rancher-features-todo.md`;
API background: `LEARN/`.)

**Shape: one process, no daemon.** Like k9s, rancher-tui is a single binary. It keeps an
in-memory cache fed by a watch websocket; the *authoritative* state lives in Rancher (which is
itself the stateful server), so we don't run a resident daemon. Long-running **create** jobs
(tofu/ansible/ISO) get **durable on-disk job state + detached workers** so they survive the UI
closing — the one place persistence is needed. (See ADRs below.)

### Component diagram

```
╔══════════════════════════════════════════════════════════════════════════════╗
║                         TERMINAL  —  keyboard-first user                        ║
╚══════════════════════════════════════════════════════════════════════════════╝
                      │ keypresses                       ▲ rendered frames
                      ▼                                  │
┌────────────────────────────────────────────────────────────────────────────────┐
│  TUI LAYER   (internal/tui)                                                       │
│                                                                                  │
│  ┌───────────────┐  ┌────────────────────┐  ┌────────────────────────────────┐  │
│  │ Root model /  │  │ Keymap engine      │  │ Layout                         │  │
│  │ state machine │  │ (tui/keymap)       │  │ header · content · footer ·    │  │
│  │ (root.go)     │  │ nvim resolver,     │  │ log panel  (layout.go)         │  │
│  │ routes states │  │ which-key, palette │  └────────────────────────────────┘  │
│  └───────────────┘  │ `:` `/` leader     │  ┌────────────────────────────────┐  │
│  ┌───────────────┐  └────────────────────┘  │ YAML edit bridge               │  │
│  │ Views         │  ┌────────────────────┐  │ spawn $EDITOR/neovim → diff →   │  │
│  │ dashboard,    │  │ Live table widget  │  │ PUT/PATCH back                 │  │
│  │ forms, modals,│  │ sort/filter/page,  │  └────────────────────────────────┘  │
│  │ detail/logs   │  │ renders FROM store,│  ┌────────────────────────────────┐  │
│  │ (views/*)     │  │ actions from links │  │ Theme / status line            │  │
│  └───────────────┘  └────────────────────┘  └────────────────────────────────┘  │
└────────────────────────────────────────────────────────────────────────────────┘
        │ typed commands (jump/list/edit/act/create)        ▲ tea.Msg (deltas, results)
        ▼                                                   │
┌────────────────────────────────────────────────────────────────────────────────┐
│  RANCHER CLIENT LAYER   (internal/rancher)                                        │
│                                                                                  │
│  ┌──────────────────────────────┐     ┌────────────────────────────────────┐    │
│  │ Client façade                 │     │ Watch engine (rancher/watch)       │    │
│  │ • Steve client   (/v1)        │     │ • subscribe mgr (/v1/subscribe ws) │    │
│  │ • Norman client  (/v3)        │◄───▶│ • resource store (in-mem cache,    │    │
│  │ • cluster-proxy router        │     │   keyed by id, tracks revision)    │    │
│  │   (/k8s/clusters/<id>/v1)     │     │ • delta → tea.Msg bridge           │    │
│  │ • Target (Rancher | Harvester)│     │ • reconnect: backoff + resume      │    │
│  └──────────────────────────────┘     └────────────────────────────────────┘    │
│  ┌──────────────────────────────┐     ┌────────────────────────────────────┐    │
│  │ Schema registry               │     │ Transport                          │    │
│  │ /v1 & /v3 schemas → columns,  │     │ net/http, TLS verify, retry/       │    │
│  │ verbs, links, actions         │     │ backoff, rate-limit, auth injector │    │
│  └──────────────────────────────┘     └────────────────────────────────────┘    │
│                        ┌──────────────────────────────┐                          │
│                        │ Auth provider  (⏸ deferred)  │ token/kubeconfig from    │
│                        │                               │ env or config for now    │
│                        └──────────────────────────────┘                          │
└────────────────────────────────────────────────────────────────────────────────┘
   │ /v3 manage        │ /v1 + proxy  live k8s           │ create (day-0)
   ▼                   ▼                                 ▼
┌───────────────────────────────────────┐   ┌──────────────────────────────────────┐
│  DOMAIN  (thin, schema-driven)         │   │  DAY-0 BOOTSTRAP  (existing deployer)  │
│  • Rancher mgmt: clusters, projects,   │   │  • providers: aws, libvirt             │
│    users/RBAC, settings, import tokens │   │  • orchestrators: rke2, k3s, docker,   │
│    (via Norman)                        │   │    harvester                           │
│  • K8s resources: generic, any CRD     │   │  • generator: text/template renderer   │
│    (via Steve)                         │   │  • workflow runner (ModularRunner)     │
│  • internal/harvester: CREATE-only     │   │  • durable JOB STATE + detached        │
│    (isolated; mgmt later via Steve)    │   │    workers + per-cluster logs          │
└───────────────────────────────────────┘   └──────────────────────────────────────┘
   │                   │                                 │ tofu · ansible · virsh/qemu
   ▼                   ▼                                 ▼
┌────────────────────────────────────────────────────────────────────────────────┐
│  PERSISTENCE  (local disk, 0600)                                                  │
│  config.yaml · cloud-credentials.yaml · profiles.yaml · amis.yaml ·              │
│  job-state records · logs/<name>.log · ~/.config/rancher-tui (keymaps/theme, later)│
└────────────────────────────────────────────────────────────────────────────────┘
                      │ HTTPS (/v1 /v3 /k8s), websocket (/v1/subscribe), SSH, libvirt
                      ▼
╔══════════════════════════════════════════════════════════════════════════════╗
║  EXTERNAL SYSTEMS                                                               ║
║  • Rancher server   — Steve /v1 · Norman /v3 · cluster proxy  (the backend)     ║
║  • Downstream clusters — reached via /k8s/clusters/<id>/v1                       ║
║  • Harvester        — created via libvirt/KVM ISO; (later) its own Steve /v1     ║
║  • Cloud / infra    — AWS EC2 (OpenTofu), libvirt/KVM (virsh/qemu)              ║
║  • Local tools      — $EDITOR/neovim (YAML), OS keyring (later)                  ║
╚══════════════════════════════════════════════════════════════════════════════╝
```

### What each component does

**TUI layer (`internal/tui`)** — pure presentation + input; owns no backend state.

| Component | Responsibility |
|---|---|
| Root model / state machine (`root.go`) | The Bubbletea `Model`. Holds current state, routes `tea.Msg`s to the active view, owns the layout. Initial state `StateDashboard`. |
| Keymap engine (`tui/keymap`) | Pure-logic nvim resolver: key sequences → stable `CommandID`s; leader/which-key; `:` command + `/` search modes. No bubbletea dep (unit-testable). Becomes the command router for every action. |
| Layout (`layout.go`) | Splits the screen: header / content / footer / optional log panel. Dynamic sizing. |
| Views (`tui/views/*`) | Screens: dashboard, forms, modals, resource detail, logs. Render from data handed to them; emit commands. |
| **Live table widget** (new) | The k9s core: renders a resource list **from the watch store**, applies sort/filter/pagination (asks the client to do it server-side), builds the context menu from each object's `links`/`actions`. ⭐ |
| **YAML edit bridge** (new) | `e` on a resource: fetch object → write temp file → spawn `$EDITOR`/neovim → diff → `PUT`/`PATCH` back. ⭐ |
| Theme / status line (later) | Colors; context bar (server/cluster/ns, connection health, pending ops). |

**Rancher client layer (`internal/rancher`)** — the only code that talks to Rancher. A library (so a future daemon/second-UI could reuse it).

| Component | Responsibility |
|---|---|
| Client façade | One entry point exposing Steve `/v1`, Norman `/v3`, and cluster-proxy calls. Hides URL construction. |
| Steve client | Generic Kubernetes access: list/get/create/update/delete any type; passes `filter`/`sort`/`page`/`projectsornamespaces`; triggers `?link=`/`?action=`. |
| Norman client | Rancher **management** objects: clusters, projects, users, roles, settings, registration tokens; actions like `generateKubeconfig`. |
| Cluster-proxy router | Rewrites requests to `/k8s/clusters/<id>/v1` so the same Steve code works against any downstream cluster. |
| Target abstraction | A connection = endpoint + token + kind (`Rancher` or `Harvester`). Makes "manage Harvester later" just another target. |
| **Watch engine (`rancher/watch`)** | Opens `/v1/subscribe`, maintains the in-memory **resource store** (keyed by id, tracks `revision`), turns deltas into `tea.Msg`, reconnects with backoff and resumes from `revision`. The thing that makes views *live*. ⭐ |
| Schema registry | Fetches `/v1/schemas` & `/v3/schemas`; derives table columns, allowed verbs, and available links/actions — so new CRDs render with zero hardcoding. |
| Transport | `net/http` plumbing: **TLS verification on by default**, retry/backoff, client-side rate limiting, auth-header injection. |
| Auth provider (⏸ deferred) | For now: read a token/kubeconfig from env/config. Later: login flows, OS keyring, multi-server, token lifecycle. |

**Domain layer** — thin, mostly schema-driven glue between views and the client.

| Component | Responsibility |
|---|---|
| Rancher management | Maps management views (cluster list, import, projects, users/RBAC, settings) to Norman calls. |
| Kubernetes resources | Generic resource model over Steve; most views need no type-specific code. |
| `internal/harvester` (isolated) | Harvester-specific knowledge. **Create-only** today; kept separate so management (via Harvester's own Steve endpoint) can be added later without a second binary. |

**Day-0 bootstrap (existing, demoted)** — unchanged deployer, now one feature among many.

| Component | Responsibility |
|---|---|
| Providers (`providers/*`) | Infra generation/apply: `aws` (OpenTofu/EC2), `libvirt` (KVM/ISO). |
| Orchestrators (`orchestrators/*`) | K8s install via Ansible: `rke2`, `k3s`, `docker`, `harvester`. |
| Generator (`generator`) | `text/template` renderer for Terraform + Ansible. |
| Workflow runner (`workflow`) | `ModularRunner` deploy pipeline. |
| **Job state + detached workers** (new/formalized) | Durable record (stage/status/hashes/timestamps) + a worker that writes `logs/<name>.log`, so a create survives the UI closing and the TUI reattaches on launch. Replaces "fire-and-forget goroutine." |

**Persistence** — local files, `0600` for anything with secrets (see Config Files in CLAUDE.md).

**External systems** — Rancher (Steve + Norman + proxy), downstream clusters, Harvester, cloud/libvirt infra, and local tools (`$EDITOR`, keyring later).

### Key data flows (target)

```
LIVE VIEW
  view asks client to list type T  ──►  Steve GET /v1/T?sort&filter&page
       │                                      │
       │  watch engine already subscribed ◄───┘ (one /v1/subscribe socket)
       ▼
  resource store updated by deltas  ──►  tea.Msg  ──►  live table re-renders (no polling)

EDIT YAML (neovim)
  select resource ──► client GET object ──► temp file ──► $EDITOR/neovim
       ──► user saves ──► diff & confirm ──► client PUT/PATCH ──► watch delta ──► table updates

CREATE RANCHER / HARVESTER (day-0)
  form/wizard ──► job state written (status=creating) ──► detached worker runs
       (tofu/ansible  or  libvirt/ISO) ──► streams logs/<name>.log
       ──► on success: Rancher reachable ──► client auto-connects ──► live views
  (quit the UI mid-run? job keeps going; relaunch reattaches via job state + log)
```

### Architecture decisions (ADRs — rationale in the chat history & LEARN/)

- **ADR-1 — One binary, no daemon.** Rancher's Steve API is already the stateful server (it
  holds the authoritative cache and streams deltas over `/v1/subscribe`). A client-side daemon
  would cache a cache and add IPC, version skew, and a long-lived token surface. k9s proves a
  single process scales. → single-process TUI; reconnect+resume handles restarts.
- **ADR-2 — Durable job state for long-running creates.** The one thing a viewer-process can't
  get from Rancher is "my deploy keeps running after I quit." Solve it with on-disk job records
  + detached workers + logs, not a daemon.
- **ADR-3 — One app, isolated Harvester.** Harvester's UI is built on the same Steve/dashboard
  stack, so the live engine is reusable. Keep `internal/harvester` quarantined; a second
  entrypoint later is a packaging choice, not a rewrite.
- **ADR-4 — `internal/rancher` is a library.** Keeping the client free of TUI concerns is what
  preserves the option to wrap it in a daemon/web UI if ADR-1 is ever revisited.
- **ADR-5 — Schema-driven, server-side list ops.** Columns/verbs/actions come from `/schemas`
  and objects' `links`/`actions`; filter/sort/paginate happen in Steve. New CRDs "just work";
  the client stays thin.

### Planned packages (build per `feats/rancher-features-todo.md` Milestone 0)

| Package | Role | Status |
|---|---|---|
| `internal/rancher/` | Client façade: Steve `/v1`, Norman `/v3`, proxy, transport, schema registry | planned |
| `internal/rancher/watch/` | `/v1/subscribe` → in-mem store → `tea.Msg` (the live engine) | planned |
| `internal/harvester/` | Harvester create-only domain (isolated) | planned (logic exists under providers/orchestrators) |
| `internal/tui/views/` (extend) | Live table widget, YAML-edit bridge, detail/log views | extend |
| `internal/tui/keymap/` (extend) | Command palette / `:` jump / `/` search driving the client | extend |
| `internal/workflow/` (extend) | Durable job state + detached workers | extend |

## Package Structure

```
internal/
├── cluster/          # CLI cluster commands (CREATE, LIST, DELETE)
├── config/           # YAML persistence
│   ├── clusters.go   # ClustersConfig, ClusterConfig, RancherSection
│   ├── config.go     # Modern Config format for workflows
│   ├── amis.go       # AMI catalog (distro/region/AMI-ID mappings)
│   ├── profiles.go   # Infrastructure profiles
│   ├── bridge.go     # Legacy config conversion
│   └── validation.go # Path expansion, config validation
├── core/             # Core abstractions
│   ├── interfaces.go # Provider, Orchestrator, Generator interfaces
│   ├── registry.go   # Thread-safe component registry
│   └── types.go      # ProviderType, OrchestratorType, FormField, InfrastructureOutputs
├── credentials/      # AWS credential file management
├── generator/        # Go text/template renderer
│   └── renderer.go   # Render, RenderString, RenderWithFuncs
├── orchestrators/
│   ├── rke2/         # RKE2 orchestrator + Ansible templates
│   ├── k3s/          # K3s orchestrator + Ansible templates
│   └── harvester/    # Harvester orchestrator (scaffold: config/validation only)
├── providers/
│   ├── aws/          # AWS provider + Terraform templates
│   │   ├── config.go # AWSConfig with FromMap (handles int/float64)
│   │   └── provider.go # GenerateInfrastructure, GetOutputs
│   └── vagrant/      # Vagrant/libvirt local provider (scaffold)
├── tui/              # Terminal UI (Bubbletea)
│   ├── root.go       # State machine, layout manager
│   ├── header.go     # Header bar
│   ├── footer.go     # Footer with live log panel
│   ├── keymap/       # nvim-style key-sequence resolver (pure logic) + which-key
│   └── views/        # View components
│       ├── messages.go      # AppState enum, message types
│       ├── dashboard.go     # Astronvim-style home screen
│       ├── clusterlist.go   # Cluster table with auto-refresh
│       ├── createform.go    # 19-field cluster creation form
│       ├── deletemodal.go   # Delete confirmation + tofu destroy
│       ├── upgradeform.go   # Rancher upgrade form
│       ├── color_helper.go  # Status colors, formatting
│       ├── credentialsform.go / credentialslist.go
│       ├── profilesform.go / profileslist.go
│       └── amisform.go / amislist.go
├── upgrade/          # Rancher upgrade runner
│   ├── runner.go     # UpgradeConfig, Runner, templateData()
│   └── templates/    # Ansible upgrade playbook + inventory
├── utils/            # Zap logger initialization
└── workflow/         # Deployment orchestration
    └── runner_new.go # ModularRunner (9-step deploy pipeline)
```

## Interface Contracts

### Provider (internal/core/interfaces.go)

```go
type Provider interface {
    Name() ProviderType
    Validate(config map[string]interface{}) error
    GenerateInfrastructure(ctx context.Context, config map[string]interface{}, outputDir string) error
    GetOutputs(ctx context.Context, buildDir string) (*InfrastructureOutputs, error)
    GetRequiredFields() []FormField
    GetDefaultConfig() map[string]interface{}
}
```

### Orchestrator (internal/core/interfaces.go)

```go
type Orchestrator interface {
    Name() OrchestratorType
    Validate(config map[string]interface{}) error
    GeneratePlaybook(ctx context.Context, config map[string]interface{}, outputDir string) error
    GenerateInventory(ctx context.Context, outputs *InfrastructureOutputs, config map[string]interface{}, outputDir string) error
    GetRequiredFields() []FormField
    GetDefaultConfig() map[string]interface{}
    GetModules() []Module
}
```

## Data Flows

### Deployment Flow

```
TUI Create Form (19 fields)
    → config.yaml saved (ClusterConfig)
    → ToModernConfig() → Config struct
    → Provider.GenerateInfrastructure() → clusters/<name>/main.tf
    → tofu init && tofu apply → EC2 instances
    → Provider.GetOutputs() → IPs, DNS names
    → Orchestrator.GenerateInventory() → clusters/<name>/hosts.ini
        [init] = first node, [join] = remaining nodes
    → Orchestrator.GeneratePlaybook() → clusters/<name>/site.yml
        Play 1: Init node (install RKE2/K3s)
        Play 2: Join nodes
        Play 3: Addons (cert-manager + Rancher if enabled)
    → ansible-playbook site.yml -i hosts.ini
    → Status → "running", Rancher URL saved
```

### Delete Flow

```
TUI: press 'x' → DeleteModalModel confirms
    → Status → "deleting" (saved immediately)
    → Background goroutine: tofu destroy -auto-approve
    → os.RemoveAll(clusters/<name>/)
    → cfg.DeleteCluster(name) → config.yaml updated
    → TUI auto-refreshes (cluster disappears)
```

### Upgrade Flow

```
TUI: press 'u' (rancher.deploy must be true)
    → StateUpgradeForm (pre-filled from cluster config)
    → Background goroutine: upgrade.Runner.Run()
        → Render inventory (single init node)
        → Render upgrade playbook (helm upgrade)
        → ansible-playbook -i hosts.ini upgrade.yml
    → Update config.yaml with new version
    → Back to StateClusterList
```

## TUI State Machine

States defined in `internal/tui/views/messages.go`:

| State | View | Entry |
|---|---|---|
| `StateDashboard` | Astronvim-style home screen (banner + action menu) | Default / `esc` from any view |
| `StateClusterList` | Cluster table + optional log panel | From dashboard / after operations |
| `StateCreateForm` | Cluster creation form | `n` / `c` key |
| `StateDeleteConfirm` | Confirmation modal | `x` key |
| `StateCredentialsList` | Credentials table | `Ctrl+X` |
| `StateCredentialsForm` | Credentials editor | From credentials list |
| `StateProfilesList` | Profiles table | `Ctrl+P` |
| `StateProfilesForm` | Profile editor | From profiles list |
| `StateAMIsList` | AMI catalog browser | `Ctrl+A` |
| `StateAMIsForm` | AMI editor | From AMI list |
| `StateUpgradeForm` | Rancher upgrade form | `u` key |
| `StateHelp` | Help overlay | `?` key |

`StateDashboard` is the initial state. Key input is also fed through the nvim-style
resolver in `internal/tui/keymap/` (leader = space, `j/k`, `gg/G`, `:` command, `/` search,
which-key popup), which maps key sequences to stable `CommandID`s decoupled from bubbletea.

Layout: Header (2 lines) + Content (remaining) + Footer (3 lines). Log panel takes 33% when active.

## Configuration Schemas

### ClusterConfig (config.yaml)

```yaml
clusters:
  <name>:
    provider:
      type: aws
      config: { region, instance_type, subnet_id, security_group_id, ami, access_key, secret_key }  # or profile (SSO) instead of the keys
    kubernetes:
      distribution: rke2  # or k3s
      config: { version }
    rancher:
      version: "2.11.7"
      deploy: true
      prime: false
      bootstrap_password: admin
      audit_log: false
      audit_log_level: 0
    ssh: { key_name, private_key_path, user }
    cluster: { node_prefix, instance_count }
    status: running  # creating, running, deleting, failed, upgrading
    instance_ips: [...]
    instance_dns: [...]
    rancher_url: https://...
```

### Template Rendering

`internal/generator/renderer.go` provides:
- `Render(ctx, templatePath, data, outputPath)` — file template to file
- `RenderString(ctx, name, templateStr, data, outputPath)` — string template to file
- `RenderWithFuncs(ctx, templatePath, data, outputPath, funcMap)` — with custom functions

Orchestrators use module-based composition: init.yml.tmpl, join.yml.tmpl, addons.yml.tmpl are rendered individually and composed into playbook.yml.tmpl.
