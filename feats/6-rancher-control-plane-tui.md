# Feature: rancher-tui as a Live Control Plane UI for Rancher (k9s/neovim-class)

**Status:** Vision + feature catalog. Implementation in progress.

> **⚠️ Implementation note (read first):** this document is the north-star vision.
> The parts below that describe a hand-written client layer over Steve `/v1` /
> Norman `/v3` (an HTTP client, a websocket watch cache, a session package) are
> **superseded by the chosen approach: rancher-tui drives [`rancher-cli`](https://github.com/rancher/rancher-cli)
> (the AI-native Rancher CLI) as a subprocess** — one `cli.rancher.io/v1` JSON
> envelope per call, typed exit codes, server-side dry-run/apply. rancher-cli
> already speaks Steve, Norman and the cluster proxy behind one façade, so we
> parse its output instead of reimplementing those APIs. The feature *catalog*
> here still holds; only the transport changes. See
> **`feats/7-rancher-cli-integration.md`** for the real architecture and build
> order, and `LEARN/rancher-cli.md` / `LEARN/rancher-auth.md` for the background.

## Thesis

Today rancher-tui is a *deployer*: it stands up RKE2/K3s + Rancher on infrastructure and
exits. This document proposes the next identity: rancher-tui becomes **the terminal UI for
Rancher itself** — a fast, keyboard-first client that talks to a running Rancher server and
lets you *see and control everything Rancher manages*, the way `k9s` is the TUI for a
Kubernetes cluster and `lazygit` is the TUI for git.

The deployer does not go away. It becomes the **bootstrap path**: create/adopt a Rancher,
then *connect* to it and live there. Rancher stays the backend and source of truth; this is
its native-feeling front end for people who live in the terminal.

Design north stars:
- **k9s** — live resource tables, instant navigation, logs/exec/port-forward, filters, YAML
  edit, zero-latency feel via watches/informers.
- **neovim / AstroNvim** — modal interaction, leader keys, which-key, command palette (`:`),
  fuzzy finder (telescope-style), buffers/tabs, marks/jumps, themeable, discoverable.
- **Production-ready** — real auth, secure secrets, RBAC-aware actions, resilient to flaky
  networks, observable, tested, packaged, and safe by default.

> **Non-negotiable UX spine** (flagged as most important): **every resource view is live —
> sortable, filterable, watch-backed, with context actions** — driven by neovim-style
> navigation, and **YAML is edited in `$EDITOR`/neovim**. These are properties of the API we
> build on (Steve `/v1`), not things we bolt on; see `../LEARN/steve-api.md`.

## Scope (locked for now)

| Capability | In scope? |
|---|---|
| **Create Rancher** (bootstrap a new one) | ✅ yes |
| **Manage Rancher** (live) | ✅ yes |
| **Connect to an existing Rancher** and manage it | ✅ yes |
| **Auth / session / multi-server** | ⏸️ **deferred** — early milestones use a single Rancher + pasted token / kubeconfig from env/config |

First usable goal: a TUI that **creates a simple Rancher and manages it with live views.**

**Companion docs:** prioritized build order in `feats/rancher-features-todo.md`; the APIs this
rests on in `../LEARN/steve-api.md` (Steve `/v1` — live views) and `../LEARN/norman-api.md`
(Norman `/v3` — Rancher management).

---

## 1. Architecture shift: from generator to client

A new **Rancher client layer** becomes the heart of the app. The existing
provider/orchestrator/generator stack is retained but demoted to the "bootstrap/day-0"
feature set.

| Layer | Role | New? |
|---|---|---|
| `internal/rancher/` | **rancher-cli runner** (subprocess + `cli.rancher.io/v1` envelope + exit codes + per-call server selection + headless connect) — *not* a hand-written API client | **Done** |
| ~~`internal/rancher/watch/`~~ | Superseded: in-memory store fed by `rancher get -o json` (Steve `/v1/subscribe` is a later optimization, driven through the CLI or directly) | — |
| ~~`internal/rancher/session/`~~ | Superseded: rancher-cli owns profiles/tokens/credential store; the TUI selects a profile per call | — |
| `internal/tui/views/*` | Live resource views (clusters, workloads, nodes, apps, Fleet…) | Extend |
| `internal/tui/keymap/` | Already exists — becomes the universal command router | Extend |
| providers/orchestrators/generator/workflow | **Day-0 bootstrap** (create a Rancher / import infra) | Keep |

### Rancher API surface to target
Rancher exposes several layers; the client should speak all of them behind one façade:

- **Norman API (`/v3`)** — Rancher management objects: clusters, projects, users, global
  roles, cluster/project role templates, catalogs, node pools/templates, cloud credentials,
  auth providers, settings, tokens.
- **Steve API (`/v1`)** — Kubernetes-style access to *any* resource in the local cluster and,
  via the **cluster proxy (`/k8s/clusters/<id>/v1/...`)**, in every downstream cluster.
  This is how we get k9s-grade coverage of arbitrary CRDs without hardcoding types.
- **Dashboard/auth (`/v3-public`)** — login flow, token issuance.
- **Cluster kube-proxy (`/k8s/clusters/<id>/`)** — raw Kubernetes API for exec, logs,
  port-forward, attach (SPDY/websocket).

### Transport & performance (the "it feels instant" part)
- **Watch-backed caches**: open websocket/`watch=true` streams through Steve; keep a local
  store; views render from the store and update on deltas. Never poll-render a full list.
- **Lazy, scoped subscriptions**: only watch what's on screen; reference-count and GC idle
  watches.
- **Pagination + server-side filtering** for large collections; virtualized table rendering.
- **Reconnect with backoff + resourceVersion resume**; show a connection indicator.
- **Response/schema caching** keyed by Rancher version so the UI adapts to CRDs it's never
  seen (schema-driven columns, like k9s/kubectl).

---

## 2. Authentication, sessions & multi-server (⏸️ DEFERRED)

> **Deferred by decision.** For the first usable milestones we assume a **single Rancher** and
> a **token (or kubeconfig) supplied via env var / config file** — no login UI, no keyring, no
> multi-server switching yet. The security *principles* below (verify TLS, never log/plaintext
> tokens) still apply to the client from day one — see the GO-2025-3648 note in
> `../LEARN/steve-api.md`. The full design below is the target once the core TUI is usable.

This is the gate to "production ready" — get it right (later).

- **Server profiles**: connect to multiple Rancher servers; name them; switch instantly
  (`<leader>s` server picker). Each profile stores URL, CA bundle/insecure flag, and a token
  reference (not the token itself).
- **Login methods**:
  - API bearer token (paste or generate).
  - Username/password via `/v3-public` → mints a token.
  - Existing `kubeconfig` with a Rancher token context.
  - (Later) SSO/OIDC device-code flow for Rancher-fronted auth providers.
- **Secure secret storage**: tokens in the OS keyring (libsecret/macOS Keychain/WinCred) via
  `zalando/go-keyring`; never written to the 0600 YAMLs in plaintext. Fallback to an
  encrypted file with a passphrase when no keyring is present.
- **Token lifecycle**: show expiry, warn before expiry, re-auth in place, scoped/least-priv
  token creation from the UI.
- **TLS correctness**: trust-on-first-use with fingerprint pinning, custom CA bundles, and a
  loud (not silent) insecure mode.
- **RBAC awareness**: read the caller's permissions (SelfSubjectAccessReview / Rancher role
  bindings) and **disable or hide actions the user can't perform**, with a clear "forbidden"
  reason instead of a failed call.

---

## 3. k9s-class live Kubernetes & Rancher navigation

The core daily-driver experience. Everything below is a **live view**: sortable, filterable,
watch-backed, with context actions.

### 3.1 Scope switching (the k9s "context" bar, Rancher-aware)
- **Three-level scope**: Rancher server → managed cluster → project/namespace. A persistent
  breadcrumb shows where you are; `<leader>c` switches clusters, `<leader>p` projects, `:ns`
  switches namespace.
- Resolve the cluster proxy automatically so all k8s views "just work" against downstream
  clusters without juggling kubeconfigs.

### 3.2 Resource browser (schema-driven, like k9s `:`-jump)
- `:` command → type any resource (`po`, `deploy`, `svc`, `ing`, `cm`, `secret`, `pvc`,
  `node`, `ns`, `sa`, `crd`, or full `group/version/kind`) and jump to its live table.
- **Aliases & fuzzy resource resolution** (telescope-style) so `:deploy`, `:deployments`,
  `:apps/v1/deployments` all land.
- Columns derived from Steve schema + sensible defaults; `wide` toggle; custom column sets
  saved per resource.

### 3.3 Per-resource context actions
| Action | Keys (default) | Notes |
|---|---|---|
| Describe | `d` | Rendered, syntax-highlighted detail pane |
| View/Edit YAML | `y` / `e` | Edit opens `$EDITOR`; diff + confirm before apply |
| Logs (stream, multi-container, follow, since, grep) | `l` | k9s-style; tail selector, previous logs |
| Exec / shell into pod | `s` | PTY over the cluster proxy; container picker |
| Port-forward | `f` | Managed forwards list, auto-reconnect |
| Delete (with confirm modal) | `x` | RBAC-gated; cascade awareness |
| Scale / restart rollout | `=` / `r` | Deployments/STS/DS; rollout status live |
| Cordon/drain/uncordon | on nodes | Node ops with eviction progress |
| Label/annotate/taint edit | — | Structured editors |
| Port/metrics/usage | — | CPU/mem from metrics-server or Prometheus |
| Events for object | `v` | Filtered event stream |
| Open in browser | `o` | Deep-link to the Rancher dashboard page |

### 3.4 Cross-cutting views
- **Events** — cluster/namespace-wide, severity-colored, filterable.
- **Resource usage / top** — nodes & pods CPU/mem, sparklines; Prometheus when Monitoring is
  installed, metrics-server otherwise.
- **Pulse/overview dashboard** — k9s-pulse-style health grid: nodes ready, pods by phase,
  failing workloads, cert expiries, PV pressure.
- **Search everywhere** — `/` fuzzy filter within a view; `<leader>/` global search across
  resource kinds.

---

## 4. Rancher-specific control (what makes this *Rancher's* UI, not just k9s)

These are the Rancher management objects that k9s cannot touch. This is the differentiator.

### 4.1 Cluster management
- **Cluster list** across the Rancher: state, provider, k8s version, node count, health,
  Rancher agent status; drill into conditions and logs.
- **Provision new clusters** through Rancher (not just our raw tofu path): RKE2/K3s via node
  drivers/cloud credentials, imported clusters, and **registration command** display for
  "import existing" (copy the `kubectl apply` one-liner).
- **Lifecycle**: upgrade k8s version, edit cluster config, rotate certificates, snapshot &
  restore etcd, delete.
- **Node pools / machine pools**: scale up/down, see machine provisioning state, drain, and
  replace nodes.
- **Registration / agent** troubleshooting view.

### 4.2 Projects, namespaces & RBAC
- Projects CRUD; move namespaces between projects; resource quotas & container defaults.
- **Users & groups**, global roles, cluster/project role templates, role bindings — view and
  edit who can do what. A "who-can" explorer (reverse RBAC lookup).
- Cloud credentials & node templates management.

### 4.3 Apps & catalogs (Helm via Rancher)
- Browse Rancher **chart repos / catalogs**; search charts; view versions & values schema.
- **Install / upgrade / rollback / uninstall** apps with a values editor (form from schema
  *or* raw YAML); live install log; release history.
- First-class flows for the Rancher ecosystem: **Monitoring, Logging, Longhorn, NeuVector,
  cert-manager, CIS Benchmarks, Backup/Restore operator**.

### 4.4 Fleet (GitOps / Continuous Delivery)
- Git repos, bundles, and their rollout status across cluster groups.
- Per-cluster bundle state, drift, and errors; force re-sync; pause/resume.

### 4.5 Rancher platform
- **Global settings** viewer/editor (server-url, versions, feature flags).
- **Rancher upgrade** (fold the existing `u`-key Helm upgrade in here, plus prime/standard).
- Audit log viewer (if enabled); backups (rancher-backup operator) create/restore.

### 4.6 Extensions & integrations (ecosystem awareness)
- Longhorn volume/replica health, snapshots, backups.
- NeuVector security events summary.
- Observability deep-links / embedded top-N from Prometheus.

---

## 5. neovim-class UX layer

Build on the existing `internal/tui/keymap/` resolver and AstroNvim-style dashboard.

- **Modal + leader + which-key** (already scaffolded): extend to cover every action above,
  with a discoverable which-key tree grouped by domain (`<leader>k` kubernetes, `<leader>r`
  rancher, `<leader>f` fleet, `<leader>a` apps, `<leader>g` git/fleet…).
- **Command palette (`:`)** — fuzzy command + resource jump + "run action on selection,"
  with argument hints (telescope/command-palette hybrid).
- **Fuzzy finder** — telescope-style finder for clusters, namespaces, resources, charts,
  commands; live preview pane.
- **Buffers / tabs / splits** — keep several resource views open; `gt`/`gT` to cycle;
  horizontal/vertical splits (e.g., pod list + its logs side by side).
- **Marks & jumps** — `` ` `` to bookmark a resource/view; jumplist (`Ctrl-o`/`Ctrl-i`).
- **Registers/yank** — yank a resource name/YAML/URL to clipboard (`"+y` semantics).
- **Macros / command history** — replay recent command sequences; `q:` history.
- **Statusline** — context (server/cluster/ns), connection health, pending ops, RBAC hints.
- **Themes** — catppuccin/tokyonight/gruvbox presets + user themes; respects
  `NO_COLOR`/truecolor detection.
- **Config file** — `~/.config/rancher-tui/config.yaml` for keymaps, theme, aliases,
  default columns; **keymap overrides** (rebind anything). `:help` + `?` overlay.
- **In-app help** — generated from the command registry so docs never drift.

---

## 6. Production-readiness (non-negotiables)

| Area | Requirement |
|---|---|
| **Secrets** | OS keyring; encrypted fallback; never plaintext tokens on disk; redact in logs. |
| **RBAC safety** | Gate/hide actions by permission; confirm destructive ops; typed-name confirm for cluster/namespace delete. |
| **Resilience** | Reconnecting watches with backoff + resume; offline banner; no data loss on blips; idempotent actions. |
| **Rate limiting** | Client-side throttling + respect `429`/Retry-After; batch and debounce. |
| **Observability** | Structured logs (existing zap), `--debug` live log pane, optional OpenTelemetry traces, crash reports opt-in. |
| **Versioning** | Detect Rancher/k8s version; schema-driven so new CRDs work; graceful degradation on old servers; documented support matrix. |
| **Config & state** | XDG dirs; profiles; migration of today's `config.yaml`/credentials; dry-run mode. |
| **Testing** | TDD per CLAUDE.md: unit tests for client (httptest-backed), keymap, reducers; golden tests for render; a recorded-API integration suite; e2e against a throwaway Rancher in CI (k3d + Rancher Helm). |
| **Packaging** | Static binaries for linux/macos/windows (arm64+amd64), Homebrew tap, `go install`, checksums + signing (cosign), release notes, auto-update check. |
| **Docs** | `docs/` user guide, keymap cheatsheet, connection/auth guide, troubleshooting; `:help`. |
| **Accessibility** | `NO_COLOR`, high-contrast theme, configurable keys, screen-size adaptivity, mouse optional. |
| **Safety defaults** | Read-only mode flag; "danger zone" confirmations; per-cluster write guard. |

---

## 7. Suggested phasing

1. **Phase A — Connect & observe (MVP).** Rancher client + auth + keyring; server/cluster
   context switching; **read-only** k9s-style views for core k8s resources (pods, deploy,
   svc, nodes, ns, events) via Steve + cluster proxy; logs streaming; watch-backed caches;
   command palette + fuzzy finder wired to the existing keymap engine.
2. **Phase B — Act on Kubernetes.** Exec, port-forward, edit/apply YAML, delete, scale,
   rollout restart, node drain — all RBAC-gated with confirmations.
3. **Phase C — Rancher management.** Cluster list/lifecycle, projects/namespaces, users &
   RBAC, cloud credentials; fold the existing deploy/upgrade flows in as the "create/import
   cluster" path.
4. **Phase D — Apps, catalogs & Fleet.** Chart install/upgrade/rollback with values editor;
   Fleet GitOps views; first-class Monitoring/Logging/Longhorn/NeuVector flows.
5. **Phase E — Pro polish.** Buffers/splits/marks/registers, themes, config & keymap
   overrides, packaging + signing + Homebrew, e2e CI, telemetry opt-in, docs & `:help`.

A thin **Phase A vertical slice** (connect to a real Rancher, list pods live, stream logs)
is the right first proof — it validates the client, watch cache, and UX spine before breadth.

---

## 8. Open questions (to decide before building)

- **Scope of "control"**: full write parity with the Rancher dashboard, or curated power-user
  subset first? (Recommend: read-everything, write the high-frequency 20%.)
- **Steve-only vs. typed clients**: lean entirely on schema-driven Steve for forward-compat,
  or add typed Norman clients for richer Rancher-specific UX? (Recommend: Steve for k8s
  breadth, typed `/v3` for the Rancher management objects.)
- **Minimum Rancher version** to support, and the degradation policy below it.
- **Relationship to the deployer**: keep raw tofu/ansible bootstrap as a distinct mode, or
  route all provisioning through Rancher's own drivers?
- **Offline/air-gapped** Rancher support expectations (Prime).

---

## 9. Not done

Nothing here exists yet. There is no Rancher API client, no auth/session layer, no
watch cache, and no live resource views — only the day-0 deployer, the dashboard, and the
nvim-style keymap engine this would build on.
