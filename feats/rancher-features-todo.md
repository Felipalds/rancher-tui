# rancher-tui — Feature Backlog (prioritized TODO)

**Status:** Living checklist. We implement **top-to-bottom, one feature at a time.** Nothing
is coded without your approval and understanding (see `../LEARN/`).

**Scope decisions (locked for now):**
- ✅ **Create Rancher** (bootstrap a new Rancher) and **manage it**.
- ✅ **Connect to an existing Rancher** and manage it.
- ✅ **Create Harvester** clusters — **create only, no management yet.**
- ⏸️ **Auth / session / multi-server** — deferred. Early milestones assume a single Rancher +
  a pasted token (or kubeconfig) from an env var / config file. Real auth comes later.
- 🎯 **First usable goal:** a TUI that can *create a simple Rancher*, *manage it with live
  views*, and *create a simple Harvester cluster*.

**Cross-cutting principles (apply to every view we build):**
- Every resource view is **live**: **sortable, filterable, watch-backed, with context
  actions.** (Steve `/v1/subscribe` + query params — see `../LEARN/steve-api.md`.) ⭐
- **neovim-style navigation everywhere**: `j/k`, `gg/G`, `/` search, `:` command, leader +
  which-key, buffers/splits. ⭐
- **Edit YAML in neovim** (`$EDITOR`): fetch → edit → diff → `PUT`/`PATCH` back. ⭐
- RBAC-correct menus (build actions from the object's `links`/`actions`).
- Read-only by default where risky; confirm destructive ops.

Legend: `[ ]` todo · `[~]` in progress · `[x]` done · ⭐ = you flagged as super-important.

---

## Milestone 0 — Foundations: connect & render (before anything else)

- [ ] **Rancher client layer** (`internal/rancher/`): thin REST client for Steve `/v1`,
      Norman `/v3`, and the cluster proxy `/k8s/clusters/<id>/v1`. Token from env/config.
- [ ] **Schema-driven tables**: fetch `/v1/schemas`, derive columns for any type. ⭐
- [ ] **Watch cache** (`internal/rancher/watch/`): one `/v1/subscribe` socket → local store →
      Bubbletea messages; reconnect w/ backoff + `revision` resume. ⭐
- [ ] **Live table component**: sortable (`sort=`), filterable (`filter=`, `/`), paginated
      (`page/pagesize/revision`), rendered from the watch store. ⭐
- [ ] **neovim nav + command palette**: extend `internal/tui/keymap/` to drive the client
      (`:` jump to any resource type, `/` search, which-key tree). ⭐
- [ ] **YAML viewer/editor**: `y` view, `e` edit in `$EDITOR`/neovim → diff → apply. ⭐
- [ ] **Context-action menu** built from object `links`/`actions`.

## Milestone 1 — Create Rancher (bootstrap / day-0)

- [ ] Reuse existing deployer to **stand up a cluster + install Rancher** (RKE2/K3s, Prime or
      standard), simplified "create a simple Rancher" flow.
- [ ] On success, **auto-connect** the TUI to the new Rancher (hand the token to Milestone 0).
- [ ] Minimal post-install health check (Rancher reachable, `/v1/schemas` responds).

## Milestone 2 — Create Harvester (create only)

- [ ] Finish/verify the **libvirt ISO auto-install** path (`feats/2-harvester-libvirt.md`) to
      "create a simple Harvester" end-to-end.
- [ ] Create-form (or wizard) for a simple Harvester cluster.
- [ ] *(No Harvester management views — out of scope for now.)*

## Milestone 3 — Live Kubernetes views (k9s core, read-first) ⭐

All via Steve, in the Rancher-local cluster and any downstream cluster (proxy).

- [ ] Scope switcher: Rancher → cluster → project/namespace (`projectsornamespaces=`).
- [ ] Core resource views: **pods, deployments, statefulsets, daemonsets, services, ingress,
      configmaps, secrets, pvc/pv, nodes, namespaces, jobs/cronjobs**.
- [ ] Generic view for **any CRD** (schema-driven) — `:` jump to arbitrary types.
- [ ] **Logs** (stream/follow, multi-container, since, grep) via `?link=log`.
- [ ] **Events** view (cluster/namespace, severity-colored).
- [ ] **Describe** / detail pane.
- [ ] **Counts/overview** (pulse) from the `count` subscription.

## Milestone 4 — Act on Kubernetes (write) ⭐

- [ ] **Edit YAML** apply (from M0 editor) across all types.
- [ ] **Delete** (confirm modal, RBAC-gated).
- [ ] **Scale** / **rollout restart** (deploy/sts/ds).
- [ ] **Exec / shell** into a pod (PTY over cluster proxy).
- [ ] **Port-forward** (managed list, auto-reconnect).
- [ ] **Node ops**: cordon / uncordon / drain.
- [ ] Label / annotate / taint editors.

---

## Milestone 5 — Rancher management (the differentiator)

Prioritized within the milestone (most important first). Mirrors the vision doc's
"§4 Rancher-specific control." Norman `/v3` unless noted.

### 5.1 Clusters (highest priority)
- [ ] **List clusters** across the Rancher: state, provider, k8s version, node count, health. ⭐
- [ ] **Cluster detail**: conditions, agent status, components.
- [ ] **Import existing cluster**: show the registration command
      (`/v3/clusterregistrationtokens`). ⭐
- [ ] **Provision a cluster via Rancher** (RKE2/K3s through node drivers + cloud credentials).
- [ ] **Upgrade** cluster k8s version.
- [ ] **etcd snapshot / restore**.
- [ ] **Delete** cluster.
- [ ] **Generate kubeconfig** (`?action=generateKubeconfig`).

### 5.2 Nodes / machine pools
- [ ] View node/machine pools & provisioning state.
- [ ] Scale up/down; drain & replace nodes.

### 5.3 Projects & namespaces
- [ ] Projects CRUD; move namespaces between projects.
- [ ] Resource quotas & container defaults.

### 5.4 Users & RBAC
- [ ] Users CRUD.
- [ ] Global roles, cluster/project role templates.
- [ ] Role bindings (assign roles to users/groups).
- [ ] "Who-can" reverse RBAC explorer.

### 5.5 Cloud credentials & node templates
- [ ] CRUD cloud credentials (used by Rancher provisioning).
- [ ] Node templates.

### 5.6 Settings & platform
- [ ] Global settings viewer/editor (`/v3/settings`: server-url, versions, feature flags).
- [ ] **Rancher upgrade** (fold in the existing `u`-key Helm upgrade; prime/standard).
- [ ] Audit log viewer (if enabled).
- [ ] rancher-backup operator: backup / restore.

---

## Milestone 6 — Apps, catalogs & Fleet

Apps use the **Steve** side (`catalog.cattle.io.clusterrepos` / `apps`, `?action=install`).

- [ ] Browse chart repos / catalogs; search charts; view versions & values schema.
- [ ] Install / upgrade / rollback / uninstall apps (values form from schema *or* raw YAML).
- [ ] Live install log; release history.
- [ ] First-class flows: Monitoring, Logging, Longhorn, NeuVector, cert-manager, CIS, Backup.
- [ ] **Fleet / GitOps**: git repos, bundles, rollout status, drift, re-sync, pause/resume.

---

## Milestone 7 — Pro TUI polish (ongoing)

- [ ] Buffers / tabs / splits (e.g. pod list + logs side by side).
- [ ] Marks & jumps (`` ` ``, jumplist), registers/yank (`"+y`).
- [ ] Themes (catppuccin/tokyonight/gruvbox), `NO_COLOR`, truecolor detection.
- [ ] User config (`~/.config/rancher-tui/config.yaml`): keymap overrides, aliases, columns.
- [ ] `:help` generated from the command registry.
- [ ] Deep-link `o` → open the resource's page in the Rancher dashboard.

---

## Deferred (explicitly later)

- ⏸️ **Auth / session / multi-server**: login flows (password/OIDC/device-code), OS keyring
  secret storage, token lifecycle, TLS pinning/CA bundles, multiple Rancher servers, RBAC
  pre-checks. (Security principle still applies now: verify TLS, don't log tokens — see the
  GO-2025-3648 note in `../LEARN/steve-api.md`.)
- ⏸️ **Harvester management** (only create for now).
- ⏸️ Packaging/signing/Homebrew, telemetry, e2e CI — fold in once the core is usable.

---

## Related docs

- Vision & architecture: `feats/6-rancher-control-plane-tui.md`
- Learning material: `../LEARN/steve-api.md`, `../LEARN/norman-api.md`
- Harvester create path: `feats/2-harvester-libvirt.md`
