# Feature: CNI Selector for RKE2

**Status:** Partially implemented — code and unit tests done, `make test` and `make lint` green; not verified on a live RKE2 deploy; create-form field placement still open (see "Open items").

Upstream issue: `Felipalds/rancher-saddle#2` — "Add support to user change the CNI (calico, canal, flannel)".

## What it does

- RKE2 clusters can choose their CNI plugin at install time: `canal` (default), `calico`, `cilium`, `flannel`.
- The choice is stored as `kubernetes.config.cni` in `config.yaml` and as `CNI` in `profiles.yaml`.
- RKE2 does not support changing the CNI on a running cluster, so the option is only offered for new clusters.
- K3s, Harvester and the Docker install method do not get the field.

## Where it lives

- `internal/orchestrators/rke2/config.go` — `CNIPlugins` (valid list), `ValidateCNI`, `FromMap` reads `cni` and defaults to `canal`.
- `internal/orchestrators/rke2/orchestrator.go` — `Validate` calls `ValidateCNI`.
- `internal/orchestrators/rke2/templates/init.yml.tmpl` — writes `cni: {{ rke2_cni }}` to `/etc/rancher/rke2/config.yaml` before `rke2-server` starts. With `cilium` and one node, it also writes `/var/lib/rancher/rke2/server/manifests/rke2-cilium-config.yaml` (`HelmChartConfig` with `operator.replicas: 1`), because the Cilium operator's default two replicas, bound to host port 9234, cannot both schedule on one node.
- `internal/orchestrators/rke2/templates/join.yml.tmpl` — writes the same key on join.
- `internal/orchestrators/rke2/templates/playbook.yml.tmpl` — sets `rke2_cni` and `rke2_node_count` for the init play, `rke2_cni` for the join play.
- `internal/config/profiles.go` — `Profile.CNI`.
- `internal/tui/views/createform.go` — CNI select field (`fieldCNI`), `isRKE2Distro`, `selectedCNI`, load/save helpers for clusters and profiles.

## Limits

- Cilium's single-operator setting is written only when the cluster is created with one node. Adding nodes later does not remove the `HelmChartConfig`, so the operator stays at one replica.

## Example config

```yaml
clusters:
  my-rke2-cluster:
    kubernetes:
      distro: rke2
      config:
        cni: cilium
```
