# feats/ — feature index

Each file documents the **current behavior** of a feature (not its build history).
Every file starts with a `**Status:**` line: *Implemented* / *Partially implemented* /
*Proposed (not implemented)*.

Naming convention: an `x-(completed)-` filename prefix means the feature is fully
implemented and verified. Numbered/un-prefixed files are in progress or proposed — trust
the Status line inside.

| File | Status — purpose |
|---|---|
| `x-(completed)-tags-and-debug.md` | Implemented — optional Rancher image tag (hotfix builds) + Helm `--debug`. |
| `x-(completed)-rancher-docker.md` | Implemented — "Docker" install method: single EC2 instance running `docker run rancher/rancher`. |
| `x-(completed)-rancher-upgrade.md` | Implemented — in-place Rancher Helm upgrade (`u` in the cluster list). |
| `2-harvester-libvirt.md` | Partially implemented — local Harvester via libvirt ISO auto-install; backend + unit tests done, not verified end-to-end. |
| `x-(completed)-dynamic-ami-lookup.md` | Implemented — resolve AWS AMIs at apply time via `data "aws_ami"` (distro → owner/name pattern) instead of hardcoded IDs; explicit AMI still overrides. |
| `5-deployment-checkpoints.md` | Proposed — resumable deploys that retry from the last successful stage. |
| `6-rancher-control-plane-tui.md` | Proposed (vision) — become the live k9s/neovim-class TUI *client* for a running Rancher (watch-backed views, Rancher management, apps/Fleet). Scope locked: create+manage Rancher, create Harvester (create-only), connect to existing Rancher; auth deferred. |
| `rancher-features-todo.md` | Living prioritized backlog — the build order (Milestone 0→7) we implement one feature at a time. See `../LEARN/` for the API background. |
| `rancher-tui-transformation.md` | Phase 1 implemented — overall rancher-tui roadmap (rename, dashboard, nvim keymap, registry) + later phases. |
| `aws-profile-auth.md` | Partially implemented — AWS CLI profile as an alternative to access/secret keys, with a session pre-check before deploy; live verification and the legacy CLI `create` path pending. |
| `harvester-unit-tests.md` | Harvester unit-test coverage plan (maintained by a separate effort). |
