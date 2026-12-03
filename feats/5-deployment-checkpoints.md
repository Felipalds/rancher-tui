# Feature: Deployment Checkpoints & Resumable Retries

**Status:** Proposed (not implemented)

## 1. Problem

`internal/workflow/runner_new.go` (`RunWithBuildDir`) runs the deploy as one sequential
pipeline (generate tofu → init → apply → outputs → playbook → inventory → wait SSH → ansible).
Any failure marks the cluster `failed`, and today the pipeline is only wired to the **create**
flow — there is no way to re-run it for an existing cluster. The only recovery is delete +
recreate, which re-provisions EC2 instances that were already up. A late, transient failure
(e.g. the Rancher Helm install losing an admission-webhook race) throws away a healthy cluster.

## 2. Core realization

Every stage of the pipeline is already **idempotent or self-correcting**:

| Step | Re-run safety | Cost of re-run |
|---|---|---|
| generate tofu / playbook / inventory | regenerated each run | ~0 |
| `tofu init` | idempotent | low |
| `tofu apply` | self-correcting via state diff | no-op if unchanged; applies drift if changed |
| fetch outputs | read-only | ~0 |
| wait SSH | re-probe | low if already up |
| `ansible-playbook` | idempotent (done tasks → `ok`) | re-connects, resumes at the failed task |

So **re-running the whole pipeline against the existing build dir is already a correct resume.**
The feature is therefore: *(a)* expose a "run again for an existing cluster" action, and *(b)*
add a stage-tracking layer that shows **where** it failed and lets us skip the obviously-done
slow parts. Drift hashing and splitting Ansible are **optimizations**, not prerequisites —
because `tofu apply` is self-correcting and Ansible is idempotent.

## 3. Goals / non-goals

**Goals**
- Recover a `failed` cluster **without recreating instances** or starting over.
- Always show **which phase failed**, and within Ansible **which task**.
- One-key **retry** in the TUI, defaulting to resume, with an explicit "restart" escape hatch.

**Non-goals (for now)**
- Resuming the libvirt/Harvester `runCustomApply` path (coarse retry only).
- Rollback / undo of partial work.
- Concurrent deploys of the same cluster (guarded, not supported).

## 4. Stage model

Three user-facing **phases**, each with internal **steps** and a checkpoint **milestone**:

```
Infrastructure → Connectivity → Provisioning → Complete
```

| Phase | Steps | Milestone | Proof it's done |
|---|---|---|---|
| Infrastructure | generate-infra, tofu-init, tofu-apply, fetch-outputs | `infra-ready` | tfstate has resources + outputs non-empty |
| Connectivity | generate-playbook, generate-inventory, wait-ssh | `ssh-ready` | SSH probe succeeds |
| Provisioning | ansible (k8s → rancher) | `provisioned` | ansible rc==0 / done-marker |

Milestones are the checkpoint boundaries; the cheap steps around them always re-run (they
rebuild in-memory state like the infra outputs).

## 5. Persisted state — `DeploymentSection`

New field on `ClusterConfig`, persisted in `config.yaml`:

```go
type DeploymentSection struct {
    Phase      string            // furthest reached: ""|infrastructure|connectivity|provisioning|complete
    Status     string            // in-progress | failed | complete
    FailedStep string            // granular: "tofu-apply", "wait-ssh", "ansible"
    FailedTask string            // (ansible) parsed failed task name, for display
    Error      string            // trimmed last error
    Attempts   int
    StartedAt  string            // RFC3339
    UpdatedAt  string
    Hashes     map[string]string // phase→input hash (v2; empty in v1)
}
```

## 6. Reporting — decouple runner from persistence

The runner stays ignorant of `config.yaml`; it wraps each step and emits events via a callback:

```go
type StageEvent struct { Phase, Step string; State StepState; Err error } // Start|Done|Failed
type StageReporter func(StageEvent)

func (r *ModularRunner) RunFrom(ctx context.Context, buildDir string, from Milestone, report StageReporter) error
```

- Each step is wrapped: `report(Start)` → run → `report(Done|Failed)`.
- `deployCluster` supplies a reporter that updates `cluster.Deployment` + writes the log line.
  Because the cluster list auto-refreshes every 1s, the phase updates **live**.
- Keeps the runner **unit-testable** with a fake reporter and no disk writes.

## 7. Resume algorithm

`computeResumePlan` (pure, new `internal/workflow/checkpoints` package):

1. `force restart` → start at `infra-ready` (run everything).
2. Else start at the **furthest recorded milestone whose proof passes** (artifact check).
   A failing proof (tfstate gone, SSH now refused) demotes to the previous milestone.
3. *(v2)* also demote a phase whose input **hash changed** (drift).

Within `RunFrom`, "skip to milestone X" still runs the cheap prep steps but short-circuits the
**slow** guarded step. v1 stays conservative:

- **tofu-apply** — always run (self-correcting, fast no-op) → no drift hashing needed in v1.
- **wait-ssh** — skip if resuming at `ssh-ready`+ and a quick probe passes.
- **ansible** — always run (idempotent) → resumes at the failed task on its own.

## 8. "Which Ansible task failed" (v1, no playbook changes)

Ansible output is already streamed to the log. A small parser scans for
`fatal: [...]: FAILED!` / `PLAY RECAP` and extracts the failing **task name** (e.g.
*"Install or Upgrade Rancher (Prime)"*) into `Deployment.FailedTask` — fine-grained "where"
with zero playbook changes.

## 9. TUI changes

- **Statuses:** `failed` carries the phase → list shows `failed · provisioning`; detail shows
  `FailedTask` + trimmed error. (Optional `partial` status deferred to v2.)
- **`R` (retry)** on a failed/partial cluster → **retry modal**:
  - `Resume from <phase>` *(default)*
  - `Restart from Infrastructure`
  - `Cancel`
- Confirm → background `deployCluster` with the chosen plan; `Attempts++`. Live progress via the
  existing 1s refresh once `Deployment.Phase` updates.

## 10. Edge cases

| Case | Handling |
|---|---|
| Process killed mid-step | Next retry: proof check demotes to last verified milestone; idempotent re-run fixes it. |
| EC2 terminated out-of-band after infra | fetch-outputs/SSH proof fails → demote; `tofu apply` recreates. |
| Config edited between runs (e.g. new AMI) | v1: `tofu apply` always runs and applies the diff. v2: hash drift invalidates downstream phases. |
| Double/concurrent retry | `Status == in-progress` guard blocks a second run (best-effort in v1). |
| Rancher version changed, infra fine | v1: re-run ansible (idempotent helm upgrade). v2: hash → skip straight to Provisioning. |

## 11. Testing strategy (TDD)

- **`checkpoints` pkg (pure):** table tests for `computeResumePlan` over
  (recorded section × force × artifact-check results [× hashes in v2]).
- **Ansible failed-task parser:** feed a real sample log → assert the extracted task name.
- **Runner:** inject fake `Provider`/`Orchestrator` + fake command runner → assert steps
  run/skip per plan and the reporter fires in order (requires abstracting `runCommand`).
- **`DeploymentSection` round-trip** in config load/save.

## 12. Phasing

**v1 — Retry + visibility (usable slice)**
- `DeploymentSection` + load/save.
- `RunFrom` + `StageReporter`; persist phase/step/error live.
- Resume plan with artifact proof; conservative skipping (always `tofu apply` + ansible; skip
  only ssh-wait). No hashing, no playbook changes.
- Ansible failed-task parser → `FailedTask`.
- TUI `R` retry modal (resume / restart). **AWS path only.**

**v2 — Precision & breadth**
- Per-phase input **hashing** → drift-aware resume + safe `tofu apply` skip.
- Ansible `k8s`/`rancher` **tags** + sub-markers → Rancher-only retries skip the k8s replay;
  checkpoint `k8s-ready`.
- Checkpoints for the **libvirt custom-apply** path.
- `runCommand` abstraction → full runner unit tests; concurrency-guard hardening.
- Optional `partial` status.

## 13. Open decisions

1. **v1 scope** as above (retry + visibility; no hashing/splitting) — confirm.
2. **"Restart from Infrastructure":** re-apply over existing state (recommended) vs
   `tofu destroy` first (destroy already exists as the delete flow).
3. **`partial` status** now vs deferring to v2 (recommend defer; `failed`+phase is enough).

## Related

- Runner: `internal/workflow/runner_new.go` (`RunWithBuildDir`).
- Deploy entrypoint: `internal/tui/views/createform.go` (`deployCluster`).
- Cluster config/persistence: `internal/config/clusters.go` (`ClusterConfig`).
- Motivating failure: Rancher install admission-webhook race (fixed in the RKE2/K3s addons
  playbooks; this feature makes recovery from such failures a one-key retry).
