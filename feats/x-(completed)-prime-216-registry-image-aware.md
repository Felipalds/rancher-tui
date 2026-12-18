# Edition/version-aware Rancher image & registry (Prime 2.16+)

Issue: #52

## Problem

Every Rancher-deploying path hardcoded `--set rancherImage=registry.suse.com/rancher/rancher`
and `--set systemDefaultRegistry=registry.suse.com`. This breaks **Rancher Prime 2.16+**:

- The Prime server image was renamed `rancher` -> `rancher-server` in 2.16.
- The 2.16+ Prime Helm chart moved to an `image.*` structure
  (`image.repository: rancher/rancher-server`, `systemDefaultRegistry: registry.rancher.com`)
  and **deprecated** `rancherImage`/`rancherImageTag`.
- 2.16+ Prime images live at `registry.rancher.com` (open location pulls anonymously;
  `registry.rancher.com/rancher/authenticated/...` is gated behind a Prime subscription).

Forcing `registry.suse.com/rancher/rancher:v2.16.x` => image not found => `ImagePullBackOff`
=> `helm --atomic --timeout 10m` times out => rollback => cluster stuck in `upgrading`.

Two secondary bugs found while debugging were also fixed (see below).

## Changes

### #1 Edition/version-aware image & registry
- New leaf package `internal/rancherimg`: `AtLeast(version, maj, min)`, `PrimeHelmImage(version)`,
  `PrimeDockerImage(version, imageTag)`. Tolerates `v`, `-rc`, `-head`, `-hotfix` suffixes.
- Mapping:
  - Prime `<2.16`: unchanged — `rancherImage=registry.suse.com/rancher/rancher` +
    `systemDefaultRegistry=registry.suse.com` (byte-identical to before).
  - Prime `>=2.16`: omit the deprecated `rancherImage` (chart's `image.repository` selects
    `rancher-server`), `systemDefaultRegistry=registry.rancher.com` (open location).
  - Non-prime (latest) and `deploy=false`: unchanged.
  - Docker (no chart): explicit ref — `<2.16` `registry.suse.com/rancher/rancher:v<v>`,
    `>=2.16` `registry.rancher.com/rancher/rancher-server:v<v>`.
- Wired through: upgrade helm (`internal/upgrade`), install helm
  (`rke2`/`k3s` config methods + playbook vars `rancher_image`/`rancher_registry` + addons
  Jinja), install docker (`DockerRancherConfig.PrimeImage` + `rancher_prime_image` var),
  upgrade docker (`dockerUpgradeImage`).

### #3 Agent image derive
- `deriveAgentImage`: `rancher-server` -> `rancher-agent` (was `rancher-server-agent`).

### #4 Per-cluster upgrade lock
- `canStartUpgrade(status)`: block a second Apply while a cluster is `upgrading`, so two
  concurrent `helm upgrade` runs cannot wedge the release in `pending-upgrade`.

### Prime toggle in the upgrade form
- The upgrade form gains a **Prime** Yes/No select (focus 1, after Target Version),
  pre-filled from the cluster's stored edition. Its value drives the upgrade (helm repo
  `rancher-prime` vs `rancher-latest`, image/registry) instead of the fixed
  `cluster.Rancher.Prime`, and is persisted on success. This enables the
  community -> Prime switch at upgrade time (a real QA scenario) and matches the create form,
  which already offers the choice.

### #5 Runner resilience
- ssh keepalive via `ANSIBLE_SSH_ARGS` (`ServerAliveInterval`/`CountMax`/`ConnectTimeout`)
  so a dead connection surfaces as an ansible error (the existing error path then marks
  `upgrade-failed`) instead of hanging the runner forever.
- `runManagedCommand`: context timeout backstop (default 30m) that kills the whole process
  group, so an orphaned ssh child dies with the parent.

## Out of scope
Authenticated/gated registry pull-secret support (open location covers test/use for now).

## Tests
- `internal/rancherimg`: `AtLeast`, `PrimeHelmImage`, `PrimeDockerImage`.
- `internal/upgrade`: template render for prime `<2.16` (golden) vs `>=2.16`, `deriveAgentImage`
  incl. `rancher-server`, watchdog (`runManagedCommand` timeout/success/exit/env).
- `rke2`/`k3s`: `site.yml` render matrix (prime `<2.16`, prime `>=2.16`, `deploy=false`) + methods.
- `docker`: `PrimeImage` + install render matrix.
- `views`: `canStartUpgrade`, `dockerUpgradeImage`.
