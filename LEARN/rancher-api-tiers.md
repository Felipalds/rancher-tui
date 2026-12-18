# Rancher API tiers (`/v1`, `/v2`, `/v3`) — what they are and which we use

> **One-line mental model:** the version numbers in Rancher's API paths are **historical
> accidents, not a v1 < v2 < v3 hierarchy.** Two live tiers matter to us: **Steve (`/v1`)** for
> generic Kubernetes and **Norman (`/v3`)** for Rancher management. There is **no general
> `/v2`** today.

This is the "why there's a gap at /v2, and when to reach for /v1 vs /v3" note. For the deep
dives see [`steve-api.md`](./steve-api.md) (`/v1`) and [`norman-api.md`](./norman-api.md) (`/v3`).

---

## The history (why the numbers don't line up)

- **`/v1` (original)** — the Rancher 1.x "Cattle" API. Retired. The path was later **reused by
  Steve** when Rancher 2.x needed a generic Kubernetes proxy and `/v1` was free.
- **`/v2-beta`** — the early Rancher 2.0 management API. **Deprecated and removed.** This is the
  closest thing to a "v2" that ever existed; there is **no stable `/v2`** to target now.
- **`/v3`** — **Norman**, the Rancher 2.x management API. Still shipping, but now considered
  legacy: Rancher is migrating pieces of it onto Steve (e.g. tokens).
- **RK-API** (Rancher Kubernetes API), from **Rancher v2.8+** — the *first officially supported*
  API for automation. Neither Steve nor Norman was ever officially "supported," yet the Rancher
  Dashboard is built on them and depends on them, so they are stable in practice. RK-API is a
  later migration target and stays isolated behind our `internal/apis` layer when it matters.

## The two tiers we use

| | **Steve — `/v1`** | **Norman — `/v3`** |
|---|---|---|
| Nature | Generic Kubernetes proxy/aggregator | Rancher-specific management framework |
| Objects | Any k8s resource: pods, deployments, secrets, namespaces, nodes, CRDs (Fleet, `provisioning.cattle.io`) | clusters, cloud-credentials, projects, users/RBAC, tokens, settings |
| Scope | Rancher-local cluster **and** any downstream cluster via the proxy `/k8s/clusters/<id>/v1/...` | the Rancher server itself |
| Collections | Uniform **list / watch / sort / filter / paginate** (the Dashboard tables) | Norman schema list/get/action |
| Live | **`/v1/subscribe` websocket** streams `resource.create/change/remove` | limited; we don't watch over `/v3` |
| We use it for | **all live views and k8s writes** (pods, secrets, clusters-as-CRDs, Fleet) | **manage the Rancher** (create cloud-credential, generate kubeconfig, actions) |

Clusters appear in **both**: as `management.cattle.io.cluster` / `provisioning.cattle.io.cluster`
over Steve (watchable, so our live clusters list uses Steve) and as `/v3/cluster` over Norman
(for management actions like `generateKubeconfig`). Prefer Steve for viewing, Norman for
Rancher-only actions.

## How rancher-tui maps onto this

Clean layers, dependency one-way (`tui`/`cmd` → service → api → transport):

- `internal/apis/transport/` — the only package that speaks `net/http`/websocket (`Doer`, TLS,
  query params, typed `APIError`, ws dial). Shared by both tiers.
- `internal/apis/v1/` — **Steve** client: `List/Get/Create/Update/Delete` + `Watch`
  (`/v1/subscribe`). Type ids are Steve's (short `pod`/`secret`/`node`, dotted
  `management.cattle.io.cluster`).
- `internal/apis/v3/` — **Norman** client: `List/Get/Create/Action/Delete` for management objects.
- `internal/rancher/store/` — in-memory, watch-fed cache partitioned by `{server, cluster,
  type}`; the TUI reads snapshots and re-renders on a change signal (no polling).

Multi-Rancher is first-class: one connection (one `transport.Doer` + its v1/v3 clients) **per
Rancher server**, held in parallel — there is no global "current server," so one slow or offline
Rancher never blocks the others.
