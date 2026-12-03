# TUI Navigation & Architecture — Explained

This document answers two things:

1. Why moving between the create-form buttons required `Tab` (not the arrow keys).
2. How the whole app is wired — the Bubbletea loop, the root state machine, a
   single view's focus model, the deploy pipeline, and persistence.

---

## 1. Why moving between the buttons needed `Tab`

The create form is one Bubbletea model (`CreateFormModel`) that keeps a single
integer, `focusIndex`, saying "what is focused right now." Fields are
`0 … len(fields)-1`; the buttons live *past* the end of the fields array:

```
focusIndex:   0        1        2    ...   n-1      n          n+1              n+2
            [field]  [field]  [field] ... [field] [ Apply ] [ Apply&Save ] [ Save ]
                     └──────────── m.fields ────────────┘  └──────── the three buttons ────────┘
                                                            (n == len(m.fields))
```

In `CreateFormModel.Update` (`internal/tui/views/createform.go:591`), each key is
handled explicitly:

- **`tab` / `down`** → `nextVisibleFieldOrApply(focusIndex)` — the one function
  that knows the buttons sit after the fields and walks
  `field → … → Apply → Apply&Save → Save → back to a field`.
  (`createform.go:659`)
- **`shift+tab` / `up`** → `prevVisibleFieldOrApply` — the same thing backwards.
- **`left` / `right`** → wired to *one job only*: change the value of a dropdown,
  and only when the guard
  `focusIndex < len(m.fields) && fields[focusIndex].fieldType == FieldSelect`
  was true (`createform.go:688`, `:713`).

So when `focusIndex` was `n`, `n+1`, or `n+2` (a button), that guard was
**false** — the arrow key hit no branch and fell through to nothing. Only
`Tab`/`Shift+Tab` (and `Down`/`Up`) ran through `nextVisibleFieldOrApply`, which
is the only mover that understands the button row. **That's the entire reason.**
Nothing about terminals or Bubbletea forced it — `left`/`right` simply had no
code path for the button row, while `Tab` did.

---

## 2. The architecture

### 2a. The foundation: Bubbletea is the Elm loop

Every view and the root are the same shape — the `tea.Model` contract:

```
                    ┌──────────────────────────────────────────────┐
                    │                                              │
   user key / ──►  Msg  ──►  Update(Msg) (Model, Cmd)  ──►  new Model
   mouse /                         │                            │
   tick /                         emits                        │
   bg result                      Cmd (a func returning Msg)    │
                    │              │                            ▼
                    │              └──► runtime runs Cmd ──► View(Model) ──► string ──► terminal
                    │                   (async, off-thread)
                    └───────────────────◄── Cmd's Msg loops back ◄───────────┘
```

Three rules this codebase leans on:

- **`Update` returns a *new* model** — state is a value, copied, not mutated in
  place across the boundary. That's why read-only methods take a value receiver
  (`func (m CreateFormModel)`), and setup/mutation methods take `*CreateFormModel`.
- **`Cmd` is how you do anything slow or external** — it's `func() tea.Msg`. The
  runtime runs it on a goroutine and feeds the returned `Msg` back into `Update`.
  Loading YAML, deploying a cluster, a 1-second refresh tick — all `Cmd`s.
- **`View` just renders the current model to a string** (via lipgloss). No logic,
  no I/O.

### 2b. The top level: `RootModel` is the state machine / router

`internal/tui/root.go`. It owns **one instance of every view** as a struct field
(`dashboard`, `clusterList`, `createForm`, …; `root.go:18-45`) and a `state` enum
(`views.AppState`) saying which one is active.

```
                         ┌───────────────────────── RootModel ──────────────────────────┐
                         │  state: AppState     width/height   help overlay   footer     │
                         │  ┌────────── owns every view as a field ──────────┐           │
   tea.Msg ──► Update ──►│  │ dashboard  clusterList  createForm  deleteModal │           │
                         │  │ credList   credForm     profilesList …          │           │
                         │  │ savedClusters   clusterTree (explorer pane)     │           │
                         │  └─────────────────────────────────────────────────┘          │
                         └───────────────┬───────────────────────────┬───────────────────┘
                                         │                           │
                 global keys first:      │                           │  everything else:
                 ctrl+c quit, ? help,    │                           │  routeUpdate(msg) delegates to
                 esc→back, space-leader,  ▼                           ▼  the ONE view that `state` names
                 ctrl+b pane-select                          m.createForm, _ = m.createForm.Update(msg)
```

Two things happen in `RootModel.Update` (`root.go:83`), in order:

1. **Global/chrome keys are intercepted before any view sees them**
   (`root.go:118-213`): `ctrl+c` quits; `?` toggles help (and while help is open
   it owns the keyboard); `esc` means "back / up a level"; **space** starts an
   nvim-style *leader* sequence (`space e` toggles the explorer tree); **ctrl+b**
   starts a pane-select (`ctrl+b h/l` jumps between the tree pane and content
   pane). This is the "nvim navigation" spine from CLAUDE.md, kept here so
   individual views don't each reimplement it.
2. **Everything else is routed to the active view** via `routeUpdate(msg)` — a
   `switch m.state` that calls `.Update` on exactly one child and stores the
   returned copy back.

**Navigation between views is message-driven, not call-driven.** A view never
swaps itself out. It emits a `StateChangeMsg{NewState, Data}` as a `Cmd`; the
root catches it in `Update` (`root.go:215`), sets `m.state`, and calls the new
view's `Init()`. `Data` is the typed hand-off payload — e.g. a saved-cluster name
in `Data` tells `StateCreateForm` to open prefilled-for-edit
(`root.go:223-229`); a cluster name tells `StateDeleteConfirm` which cluster.

```
  Dashboard ──enter──► StateChangeMsg{StateSavedClustersList} ──► root sets state ──► savedClusters.Init()
  SavedClustersList ──'e'──► StateChangeMsg{StateCreateForm, Data:"prod"} ──► createForm.BeginEditSavedCluster("prod")
  CreateForm ──esc──► StateChangeMsg{StateClusterList}
  anywhere ──esc──► root intercepts ──► back to Dashboard
```

### 2c. Inside one view: the create form's focus model

Covered in §1 — the key idea is a flat `focusIndex` over
`[fields…][Apply][Apply&Save][Save]`, with `updateFocus()` lighting up the
focused widget, and the `*VisibleFieldOrApply` helpers skipping hidden fields.
Fields hide/show depending on provider — AWS vs libvirt vs Docker — via
`syncProviderVisibility`, `syncInstallMethodVisibility`, etc. "Hidden field"
matters because the AWS form and the Harvester/libvirt form are *the same model*
with different fields shown.

### 2d. The deploy pipeline: TUI → background goroutine → workflow → provider/orchestrator

The cluster list view auto-refreshes every 1s by re-reading `config.yaml`, so
progress shows up without the deploy goroutine ever touching the UI.

```
 CreateForm.handleSubmit()
      │ validates, builds ClusterConfig, saves it to config.yaml (status "creating")
      ▼
 go deployCluster(name, cfg)                      ◄── a plain goroutine, NOT a Cmd:
      │                                                it's long-lived and streams to a log file,
      │                                                the UI just polls config.yaml + the log.
      ▼
 deployMgr.begin(name, deploy=true) ─► (ctx, release, ok)     [internal/tui/views/deploymanager.go]
      │   ok=false  ⇒ another op already running for this cluster ⇒ refuse (no double-deploy)
      │   ctx       ⇒ cancellable: a delete, or the abort action, cancels this exact deploy
      ▼
 preflight.StateLock(buildDir)  ─► refuse if OpenTofu already holds this cluster's state lock
      ▼
 workflow.NewModularRunner(cfg, GlobalRegistry)   [internal/workflow/runner_new.go]
      │
      ▼
 runner.RunWithBuildDir(ctx, buildDir):
      ├─ Provider.Validate(cfg)                 ┐
      ├─ Provider generates Terraform, tofu apply, reads EC2 outputs   │ internal/providers/aws (libvirt, …)
      ├─ Orchestrator generates Ansible inventory+playbooks, runs them │ internal/orchestrators/rke2 (k3s, harvester)
      └─ returns ctx.Err() if cancelled, else nil                      ┘
```

Two decoupled registries make providers and orchestrators pluggable
(`internal/core/interfaces.go` + registry): the config says `provider: aws` /
`kubernetes.distribution: rke2`, and the runner looks each up by string. That's
why adding Harvester/libvirt is "register a new implementation," not "edit the
runner."

`opManager` (`deploymanager.go`) is the concurrency guard — one operation per
cluster, deploys cancellable so a delete can't tear down state underneath a
running apply.

### 2e. Persistence — plain YAML, loaded/saved through `Cmd`s

`internal/config/`. Each concern is a file (all `0600`):

```
 config.yaml          live clusters (name, status, IPs, timestamps)        ◄─ polled 1s by cluster list
 saved-clusters.yaml  reusable full configs, secrets stripped, cred by name ◄─ Saved Clusters view
 cloud-credentials.yaml  AWS key pairs (resolved into a deploy at the last moment)
 profiles.yaml        partial AWS infra presets (ctrl+s / ctrl+p in the form)
 amis.yaml            distro→region→AMI catalog
```

Saved clusters store the credential **by name**, not the keys;
`deploySavedClusterCmd` resolves the name → live keys only at deploy time and
clones the config with an auto-unique name (`savedclusterslist.go:224`).

---

## Full picture, one diagram

```
 ┌─────────────────────────────────────── Bubbletea runtime ───────────────────────────────────────┐
 │  terminal ──keys/mouse/ticks──► RootModel.Update ──routes by state──► active view.Update          │
 │       ▲                               │  (global keys: nvim leader, panes, help, esc, quit)       │
 │       │                               ├── emits Cmd (load YAML, StateChangeMsg, 1s refresh tick)  │
 │       └──── View() strings ◄──────────┘                                                           │
 └───────────────────────────────────────────┬──────────────────────────────────────────────────────┘
                                              │ deploy/delete handed to a goroutine (not a Cmd)
            internal/config (YAML)            ▼
          config / saved / creds ◄──►  deployCluster ─► opManager guard ─► workflow.ModularRunner
                 ▲                                                          │     │
                 │ cluster list polls config.yaml every 1s                  ▼     ▼
                 └─────────────────────────────────────────────  Provider (aws/libvirt)   Orchestrator (rke2/k3s/harvester)
                                                                tofu apply + outputs      Ansible inventory + playbooks
                                                                     └──── looked up by string from core.GlobalRegistry ────┘
```
