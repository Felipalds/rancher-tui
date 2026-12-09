# Feature: integrate rancher-cli as the management backend

**Status:** Proposed (investigation done; nothing coded). Parent issue: **#32**
"Connect rancher-tui with rancher-cli to start management of clusters".

**Study material:** `LEARN/rancher-cli.md` (the tool, its commands, its contract).
**Vision alignment:** this is how we execute Milestones 0, 3, 4 and 5 of
`feats/rancher-features-todo.md` without hand-writing a Steve/Norman client —
`rancher-cli` already speaks `/v1`, `/v3` and the cluster proxy behind one façade.

---

## 1. The core decision: shell out, don't import

`rancher-cli` is **built to be driven as a subprocess** (agent-first, one JSON
envelope per run, stable exit codes, `schema` self-description). Its Go code is
under `internal/`, so it is **not importable** as a library. We will:

- Invoke the rancher-cli binary (executable named `rancher`) as a subprocess,
  always with `-o json`.
- **Branch on the exit code first**, then parse the `cli.rancher.io/v1` envelope.
- Discover the surface at connect-time via `rancher schema -o json`.
- Reuse the pattern the project already has for `tofu`/`ansible` (background
  goroutines + log streaming in `internal/workflow/`).

This is a recommendation, not yet approved — it is the first thing to agree on
(see CLAUDE.md: approve the approach, then implement across files).

### Reframing "fetch state (sqlite or file)"

The issue brainstorm mentioned fetching Rancher state "via sqlite or file".
**rancher-cli keeps no local state mirror** — no SQLite, no cached resources. Its
`config.yaml` holds only profiles (credentials live in the OS keychain / a cred
helper). So **state is fetched live** with `rancher get <kind> -o json` each time.
Any cache/watch store is **ours to build** on top of live reads (that is
Milestone 0's watch cache in the vision doc). The sub-feature below is written
that way.

---

## 2. Sub-features (each independently workable → candidate sub-issues)

Ordered as a build sequence. Each lists scope, acceptance, and dependencies.
`[S]`/`[M]`/`[L]` = rough size.

### SF-1 — `internal/rancher/`: CLI runner + envelope/exit-code layer `[M]`
The foundation everything else builds on.
- **Scope:** a thin Go package that locates the rancher-cli binary (executable
  named `rancher`), runs a command
  with `-o json`, captures stdout/stderr + exit code, and decodes the
  `cli.rancher.io/v1` envelope into typed Go structs (`Envelope{apiVersion, kind,
  data, warnings, profile}` and `Error{code, message, hint, retryable}`). Map exit
  codes to Go error types. Honor `RANCHER_CLI_CONFIG_DIR` / `--config`.
  **Server selection is abstracted here:** the runner exposes "run against Rancher
  X" and serializes calls; on beta.2 it sets the current server (`config
  use-server`) when the target changes, and on beta.3/main it will pass `--profile`
  — callers never see the difference.
- **Acceptance:** table-driven tests (no network) feeding recorded JSON + exit
  codes; `0`→data, non-zero→typed error carrying code+hint; warnings surfaced;
  list `data` decoded as a bare array (not `.items`).
- **Depends on:** nothing. **Blocks:** all others.

### SF-2 — Multi-Rancher connection & profiles (auth) `[M]` — FIRST FEATURE
Wire the TUI to **one or more existing Rancher servers**. The maintainer runs
several separate Rancher instances for testing, so **multi-Rancher is a
first-class requirement here** (this overrides the vision doc's "multi-server
deferred" note for rancher-tui). In the pinned CLI (**v0.1.0-beta.2**) a configured
Rancher is a **server entry** in `config.yaml`, selected by a **stateful "current
server"** (`config use-server <name>`). beta.3 will change login and likely move to
`--profile` per call; **we isolate server selection behind the runner so that is a
localized swap** (see [[rancher-cli-pin-beta2]]).

- **Mental model:** the TUI's connection state is three in-memory selections —
  `{server (Rancher), cluster, namespace}`. **Switching any level is a selection
  change + refetch, never a re-login.** Login happens once per Rancher, when it is
  added. On beta.2 the runner maps "target Rancher X" to `config use-server X`
  (only when X differs from the current server) and **serializes all CLI calls**
  through one executor, so background refetches on different Ranchers never race on
  the shared current-server state. (On beta.3/main this becomes `--profile X` per
  call — the only thing that changes is inside the runner.)
- **Scope:**
  - Detect the rancher-cli binary (executable named `rancher`) + check its version against a pinned tag
    (`rancher --version`; warn on skew). Version-locking is required because the
    CLI is experimental.
  - Add a Rancher: a TUI **modal** reads the API token with **masked input** and
    pipes it to `rancher auth login <name> --url <url> --token-stdin` — token
    **never on the command line** (argv shows in `ps`), never persisted by us,
    held in memory only for the duration of the pipe.
  - **Credential store fallback:** default `keychain`; on exit `14`
    (`CREDENTIAL_STORE_UNAVAILABLE` — e.g. headless/SSH box with no D-Bus session
    bus) offer the `file` store or guide the user (`loginctl enable-linger`). See
    `LEARN/os-keychains-and-secret-service.md`.
  - List Ranchers for the switcher: `rancher config list-servers -o json` (no
    network — instant).
  - Switch the active Rancher: `rancher config use-server <name>` (beta.2's stateful
    current server), issued by the serialized runner only when the target differs.
  - Validate: `rancher auth status -o json` (current server: connectivity + credential).
  - Remove a Rancher: `rancher config delete-server <name>`.
  - Read clusters of the active Rancher: `rancher get clusters -o json`.
  - Surface `NOT_LOGGED_IN`(3)/`AUTH`(3)/`TLS_TRUST`(10) as actionable TUI states
    (show the structured hint). Support `--cacert` for private CAs.
- **UI & navigation (part of this feature):**
  - **Login UI:** the add-Rancher modal above (masked token), plus a
    connected-Ranchers view driven by `config list-servers`.
  - **Unified listing (decided):** the cluster listing shows **both** the
    deployer's own clusters (from `config.yaml`) **and** connected Ranchers
    (servers) with their downstream clusters (`get clusters` against each). Enter on
    any entry opens the detail screen appropriate to its kind.
  - **New cluster-detail screen (targets the Rancher's `local`/main cluster):**
    pressing **Enter** on a connected Rancher no longer opens the log pager — it
    opens a **new k9s/neovim-style detail screen** for that Rancher's **local
    (management) cluster**, not a downstream. In this feature the screen is the
    **frame + nvim-style navigation + basic data**: `inspect cluster local`
    (identity, state, nodes) **plus a basic pods list of `cattle-system`**
    (`get pods --cluster local --namespace cattle-system`). The full browse of
    every kind + CRUD is **#43**; interactive shell/exec is **#44**; the generic
    live-table engine is SF-4 (#41).
  - **Terminal panes (concept):** terminals are on-demand panes (overlay/split),
    not fixed. `<leader>t` opens the existing deploy/ops log pager (below). Reserve
    `l` (pod/container logs), `s` (shell/exec — #44), `f` (port-forward) in the
    which-key tree as "coming soon"; do not implement them here.
  - **Rebind the log pager:** the action Enter does today (open the streaming
    deploy/ops log pager) moves to **`<leader>t`** (leader = space), discoverable in
    the which-key tree. Reuse `internal/tui/keymap/`.
- **Credential/config ownership (decided):** isolated `RANCHER_CLI_CONFIG_DIR`
  owned by rancher-tui + OS keychain. Never write Rancher tokens into the
  project's own YAMLs; never log tokens (zap must redact).
- **Out of scope here:** auto-connect to a just-created Rancher (bootstrap) —
  Milestone 1 / SF-5; and the live resource tables inside the detail screen — SF-4.
- **Acceptance:** tests for each exit-code path (3 auth, 10 TLS) → right TUI
  state; token never logged or placed on the command line; `list-servers` parsed
  into a multi-Rancher switcher model; server selection goes through the serialized
  runner (current-server set only on change), race-free; Enter opens the detail
  screen (not the log pager); `<leader>t`
  opens the log pager; unified listing renders both deployer clusters and connected
  Ranchers; keymap/nav logic unit-tested per the project's pure-logic convention.
- **Depends on:** SF-1.

### SF-3 — `schema` discovery → capability model `[M]`
Learn the server's surface instead of hardcoding it.
- **Scope:** fetch `rancher schema --all -o json` once per connection (cache it,
  keyed by server version), parse kinds / commands / gates into a model the TUI
  can drive menus and per-resource actions from. Note which commands are `[Prime]`,
  deprecated, or destructive.
- **Acceptance:** parser tests over a committed `schema.golden.json` fixture (one
  exists in the clone at `internal/cli/testdata/schema.golden.json`); model lists
  the 73 kinds and marks gates/prime/stability.
- **Depends on:** SF-1. **Enables:** SF-4, SF-6 to be schema-driven.

### SF-4 — Live resource views via `get -o json` + watch store `[L]`
The k9s-grade read experience (Milestone 0/3).
- **Scope:** `rancher get <kind> -o json` against the active Rancher (server
  selection via the runner — `use-server` on beta.2) → render a live, sortable,
  filterable table built from the envelope; an **in-memory store partitioned by
  Rancher (server)**, refreshed on an interval (and, later, Steve `/v1/subscribe`
  directly — out of scope here). Decision A: in-memory only, **no SQLite**, secret
  values never written to disk. Scope switch by Rancher (current server) / cluster
  (`--cluster`) / namespace (`--namespace`/`--project`). Columns derived from SF-3 schema.
- **Acceptance:** golden-render tests from recorded `*List` envelopes for pods,
  deployments, clusters, namespaces, nodes; empty/degraded (`data.degraded`) and
  `warnings` handled.
- **Depends on:** SF-1, (ideally SF-3). **This is the "fetch Rancher state" sub-issue, correctly framed.**

### SF-5 — Downstream cluster lifecycle (create / manage) `[L]`
The headline of issue #32.
- **Scope:** read clusters (`inspect cluster -o json`: identity, pools, members,
  **registration command**); create (`create cluster` imported/custom/node-driver,
  `create machine-config`, `create cloud-credential`); day-2 (`cluster upgrade`,
  `scale`, `save-etcd-snapshot`/`restore-etcd-snapshot`, `set-upgrade-strategy`);
  `delete provisioning-cluster`. Each write through the dry-run → show Effect/diff
  → apply loop.
- **Acceptance:** tests that each mutating action first runs `--dry-run`, renders
  `data.action`/`data.target`/`data.destructive`/`data.diff`, demands `--apply`
  (+`--yes` when destructive), and maps `CONFIRMATION_REQUIRED`/`CONFLICT`(5)/
  `PRIME_REQUIRED`(9) to TUI states. Fold the existing deployer in as the
  "create a simple Rancher/cluster" path later, not here.
- **Depends on:** SF-1, SF-2; benefits from SF-3, SF-4.

### SF-6 — Generic mutation safety loop (reusable) `[M]`
One component so every write shares the dry-run/apply UX.
- **Scope:** a reusable flow: run `--dry-run -o json`, present the preview (action,
  target, fields, `data.diff`, redacted secrets, warnings), require explicit
  confirm, then `--apply` (+`--yes`/`--allow-deprecated` as the gates demand),
  honoring the `resourceVersion` precondition (exit 5 → reload + re-preview).
- **Acceptance:** tests covering gate refusal, destructive escalation, conflict,
  and the `outcomeUnknown`/`committed`+`recovery` paths.
- **Depends on:** SF-1. **Used by:** SF-5, and every later write.

### SF-7 — YAML view/edit in `$EDITOR` `[M]`
The UX spine's "edit YAML in neovim".
- **Scope:** `rancher get <kind> <name> -o yaml` → open `$EDITOR` → `rancher
  create resource -f -` (or `patch`) through SF-6. Diff + confirm before apply.
- **Acceptance:** tests for the fetch→edit→apply round trip with a fake editor;
  no-change is a no-op; apply uses the safety loop.
- **Depends on:** SF-1, SF-6.

### SF-8 — kubectl/kubeconfig bridge `[S]`
Covers what the CLI doesn't, and reuses closed issue #26 (connect via kubeconfig).
- **Scope:** `rancher kubeconfig --cluster <id>` to produce a kubeconfig the TUI
  (or the user) can use with kubectl; optionally `create kubeconfig` for the
  server-side embedded form.
- **Acceptance:** tests that the kubeconfig is emitted and the sensitive-gate
  (`--yes`) path for `create kubeconfig` is handled.
- **Depends on:** SF-1, SF-2.

### SF-9 — RBAC-aware actions via `access` `[M]`
Makes menus honest (vision §4.2, Milestone 5.4).
- **Scope:** use `access can`/`who-can`/`explain`/`clusters`/`projects` to gate or
  annotate actions and to power a "who-can" explorer. Exit `12` denied / `13`
  unknown handled.
- **Depends on:** SF-1; pairs with SF-4/SF-5 menus.

### SF-10 — Apps & extensions (later) `[M]`
Milestone 6 territory, listed for completeness.
- **Scope:** `charts`, `app install|upgrade|uninstall`, `extension *` through the
  safety loop; live install log via `--wait`.
- **Depends on:** SF-1, SF-6.

---

## 3. Suggested sub-issue set for #32

Minimal viable slice first: **SF-1 → SF-2 → SF-4 → SF-5**, with SF-3 and SF-6
pulled in as soon as SF-4/SF-5 need them. SF-7–SF-10 follow.

| Sub-issue | Title | Depends on |
|---|---|---|
| SF-1 | rancher-cli runner: subprocess + JSON envelope + exit-code mapping | — |
| SF-2 | Multi-Rancher connect: servers (add/list/switch/remove), version detect, auth status | SF-1 |
| SF-3 | `schema` discovery → capability/kinds model (cached per version) | SF-1 |
| SF-4 | Live resource views (fetch Rancher state via `get -o json` + store) | SF-1, SF-3 |
| SF-5 | Downstream cluster create + lifecycle management | SF-1, SF-2, SF-6 |
| SF-6 | Reusable dry-run/apply mutation safety loop | SF-1 |
| SF-7 | YAML view/edit in `$EDITOR` round trip | SF-1, SF-6 |
| SF-8 | kubeconfig / kubectl bridge | SF-1, SF-2 |
| SF-9 | RBAC-aware actions via `access` | SF-1 |
| SF-10 | Apps & extensions (Helm via Rancher) | SF-1, SF-6 |

---

## 4. Open questions (decide before coding)

- **Binary dependency + version lock (leaning):** **auto-install** rancher-cli as
  part of the rancher-tui install, via the official `install.sh --bin-dir
  <ours>` into a rancher-tui-owned dir (e.g. `~/.local/share/rancher-tui/bin`),
  and **invoke it by absolute path** — this avoids the `rancher` name clash with
  the classic CLI and lets us control the exact version. The lock is a single repo
  constant (e.g. `RancherCLIVersion = "v0.1.0-beta.2"`) passed to `install.sh
  --version`. **Pinned to the released beta.2** (not main), so `install.sh --version`
  works with no build-from-source. beta.2 uses the stateful "current server" model
  (`config use-server`); **beta.3 is expected soon with login changes (likely
  `--profile`)** — bump the constant and swap the runner's selection path then.
  Because the CLI is experimental, the **real compatibility gate is the envelope
  `apiVersion: cli.rancher.io/v1`** (+ `rancher schema`), not the semver: at runtime
  only **warn** on a newer binary and **fail** only on an unknown envelope
  apiVersion or a below-minimum version. (Min server: Rancher 2.14.)
- **State persistence (DECIDED — option A):** fetched Rancher data lives in an
  **in-memory store partitioned by profile**; it is **not** persisted to disk, and
  **secret values are never written to disk** (fetched on demand, kept in memory).
  The only thing persisted is the tiny last-active selection
  `{profile, cluster, namespace}`, in a `0600` YAML file in the project config dir
  (matching `config.yaml`/`profiles.yaml`). **No SQLite now.** A durable cache
  (SQLite, per-profile, non-sensitive metadata only) is deferred until a concrete
  need appears (offline/air-gapped viewing, cold-start speed at scale, or status
  history); it can be added later behind the same store interface without an
  architecture change.
- **Config/credential ownership (DECIDED):** isolated `RANCHER_CLI_CONFIG_DIR`
  owned by rancher-tui + OS keychain; do not touch the user's `~/.config/rancher`.
- **Multi-Rancher (DECIDED: in scope):** the maintainer manages several Rancher
  servers for testing → profiles are first-class; the TUI needs a server switcher
  from day one (this overrides the vision doc's "multi-server deferred").
- **Relationship to the deployer:** route new provisioning through `rancher create
  cluster`, or keep the raw tofu/ansible bootstrap as a distinct day-0 mode? (Vision
  open question #4.)
- **Live updates:** polling `get` first, then migrate hot views to Steve
  `/v1/subscribe` directly — or drive everything through the CLI?
