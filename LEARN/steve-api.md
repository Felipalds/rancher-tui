# Steve API (`/v1`) — the engine behind our live views

> **One-line mental model:** Steve is a thin, dashboard-friendly proxy in front of the
> Kubernetes API. It takes every Kubernetes type (built-ins + CRDs + aggregated APIs),
> re-exposes them under `/v1` with a *uniform* shape, and adds the things a UI actually needs:
> **server-side filter, sort, pagination, and a websocket to watch changes.** The official
> Rancher Dashboard (Vue) is built on it — and so will our TUI be.

Source of truth: [rancher/steve README](https://github.com/rancher/steve/blob/master/README.md)
and [rancher/apiserver](https://github.com/rancher/apiserver) (the framework underneath).

> **See also:** [`rancher-api-tiers.md`](./rancher-api-tiers.md) — why `/v1`/`/v2`/`/v3` don't
> form a hierarchy, and Steve-vs-Norman at a glance.

---

## 1. Why Steve exists (and why we care)

The raw Kubernetes API is great for controllers but awkward for dashboards:
- Every type has a slightly different shape; listing "everything" means knowing every GVR.
- No server-side substring filter, no friendly multi-column sort, clunky pagination.
- Watching requires per-type watch streams and bookkeeping.

Steve fixes exactly those. For us that means the four properties you called *super important* —
**sortable, filterable, watch-backed, with context actions** — are **native to the API**. We
don't have to build them client-side; we ask Steve for them.

### Where Steve sits in Rancher
The Rancher Dashboard keeps (typically) **three** long-lived connections, and ours will too:
1. **Steve, Rancher-local** — `/v1/...` on the Rancher server (manages Rancher's own cluster).
2. **Norman management** — `/v3/...` (Rancher management objects; see `norman-api.md`).
3. **Steve, downstream cluster** — via the **cluster proxy**:
   `/k8s/clusters/<clusterID>/v1/...` — the *same* Steve API, but pointed at a managed cluster.

> The cluster proxy is the key trick: **the exact same `/v1` code works against any downstream
> cluster** just by changing the URL prefix. One client, every cluster.

---

## 2. Base URLs & auth

```
Rancher-local Steve:   https://<rancher>/v1
Downstream cluster:    https://<rancher>/k8s/clusters/<clusterID>/v1
Raw kube passthrough:  /api, /api/*, /apis/*, /openapi/*, /version   (forwarded to Kubernetes)
Schemas:               /v1/schemas
```

Auth is a bearer token: `Authorization: Bearer <token-id>:<token-secret>`. (Create one in the
Rancher UI → **Account & API Keys**.)

---

## 3. Schemas — Steve is self-describing

Steve watches all API resources and registers each as a **schema** under `/v1`. Ask it what
exists and what you can do:

```
GET /v1/schemas            # every type Steve knows
GET /v1/schemas/pod        # one type: its fields, attributes, and allowed verbs/links/actions
```

Each schema tells you: the resource's fields, its `collectionMethods`/`resourceMethods`
(GET/POST/PUT/PATCH/DELETE the *current user* may use), and any registered **links** and
**actions**. **This is how we render columns and decide which actions to show without
hardcoding types** — exactly how `kubectl`/`k9s` derive columns. A schema we've never seen
(a new CRD) still renders.

---

## 4. Listing & addressing resources

| Endpoint | Meaning |
|---|---|
| `GET /v1/{type}` | All cluster-scoped resources of `{type}`, or all namespaced ones the user can see |
| `GET /v1/{type}/{name}` | A cluster-scoped resource by name |
| `GET /v1/{type}/{namespace}` | All resources of `{type}` in a namespace |
| `GET /v1/{type}/{namespace}/{name}` | A specific namespaced resource |

`{type}` is the Steve type id. Built-ins use short names (`pod`, `deployment`, `service`,
`node`, `namespace`); grouped/CRD types use dotted ids
(`apps.deployment`, `catalog.cattle.io.clusterrepo`, `management.cattle.io.cluster`).

Each endpoint supports **GET, POST, PATCH, PUT, DELETE** subject to Kubernetes support and the
user's RBAC. So the full CRUD we need (view, create, edit YAML, delete) is one consistent verb
set across every type.

### Response shape (what a list looks like)
```jsonc
{
  "type": "collection",
  "resourceType": "pod",
  "revision": "107440",          // use this to resume/cache pages and watches
  "count": 42,
  "links":   { "self": "https://.../v1/pod" },
  "actions": { /* collection-level actions */ },
  "data": [
    {
      "id": "default/my-pod",
      "type": "pod",
      "apiVersion": "v1",
      "kind": "Pod",
      "metadata": { "name": "my-pod", "namespace": "default", "...": "..." },
      "spec":   { "...": "..." },
      "status": { "...": "..." },
      "links":   { "self": "...", "view": "...", "update": "...", "remove": "...", "log": "..." },
      "actions": { "...": "..." }
    }
  ]
}
```

The **`links`** and **`actions`** maps on each object are HATEOAS: the server tells us what
this user can do with this object *right now*. Our context menu should be built from them
(RBAC-correct by construction).

---

## 5. Query parameters — this is where the "live view" power lives

All on list requests. These map almost 1:1 to TUI affordances.

### `filter` — substring match on fields (dot notation)
```
/v1/pod?filter=metadata.name=foo                     # name contains "foo"
/v1/pod?filter=metadata.name=foo,metadata.namespace=foo   # OR within one filter
/v1/pod?filter=metadata.name=foo&filter=metadata.namespace=bar  # AND (stacked)
/v1/pod?filter=metadata.name!=foo                    # negation
/v1/pod?filter=spec.containers.image=alpine          # arrays: matches if ANY item matches
```
→ This backs our `/` search box.

### `projectsornamespaces` — Rancher-only, filter by project/namespace
```
/v1/pod?projectsornamespaces=p1
/v1/pod?projectsornamespaces=p1,n1,n2       # OR
/v1/pod?projectsornamespaces!=p1,n1,n2      # negation
```
→ Backs our project/namespace scope switcher. (Only works when talking to Rancher.)

### `sort` — multi-column, reversible
```
/v1/pod?sort=metadata.name
/v1/pod?sort=-metadata.name                          # reverse
/v1/pod?sort=metadata.name,metadata.creationTimestamp   # primary, secondary
```
→ Backs clicking/pressing to sort a column.

### `page` / `pagesize` / `revision` — friendly pagination
```
/v1/pod?pagesize=10                                  # page 1 (1-indexed)
/v1/pod?pagesize=10&page=2&revision=107440           # pass revision to serve from cache
```
Response carries total `pages` and `count`. Pass the `revision` from a prior response to page
over a **consistent snapshot** (and cheaply, from cache); omit it to get the latest.

### `limit` / `continue` — server-side chunking (the kube way)
```
/v1/pod?limit=500          # cap what's fetched from kube (default 100000; -1 disables)
/v1/pod?continue=<token>   # next chunk; empty continue in response = done
```
⚠️ With `limit`, filter/sort/pagination apply only to the fetched chunk, so results aren't
globally ordered. For our views we'll usually prefer `page`/`pagesize`+`revision`; use
`limit`/`continue` only for very large collections.

---

## 6. Links (`?link=`) and Actions (`?action=`)

Two HATEOAS mechanisms Steve adds on top of CRUD.

**Links** = GET a sub-resource/stream the schema advertises:
```
GET /v1/management.cattle.io.clusters/local?link=log      # follow logs
```

**Actions** = POST a named operation (often with a body):
```
POST /v1/catalog.cattle.io.clusterrepos/rancher-partner-charts?action=install
```

For our TUI: pod logs, exec/shell, app install, kubeconfig generation, etc. are all exposed as
links/actions. We read them off the object's `links`/`actions` maps (§4) rather than
hardcoding — so we only ever offer what the server says is possible.

---

## 7. `/v1/subscribe` — the websocket that makes it *live*

This is the heart of "watch-backed." Instead of re-GETting lists, open **one** websocket and
receive change events; keep a local store; re-render on deltas. (This is the k9s feel.)

```bash
websocat -k "wss://<rancher>/v1/subscribe"   # add Authorization via header in real clients
```

You send subscribe messages naming a `resourceType`; Steve streams `resource.create` /
`resource.change` / `resource.remove` events for it. You can also subscribe to **special Steve
resources** — notably **counts**:

```json
{ "resourceType": "count" }
```

### Counts
Steve maintains live **counts** of every resource type and streams updates over the same
socket. → This is exactly what powers a dashboard "N pods, M deployments, K nodes" overview
without listing anything. Our home/pulse screen should use it.

**Our plan:** a `internal/rancher/watch/` package opens `/v1/subscribe`, maintains a per-type
store keyed by `id`, and emits Bubbletea messages on change. Views render from the store. On
disconnect: reconnect with backoff and resume from the last `revision`.

---

## 8. How Steve serves lists (perf model — worth understanding)

Steve's **proxy store** is a stack of small stores, created via `NewProxyStore`:

1. `errorStore` — turns errors into proper HTTP errors.
2. `WatchRefresh` — cancels a watch if the user's access to the resource changes (RBAC-safe).
3. `partition.Store` — parallelizes a List across "partitions" (e.g. per namespace), then runs
   the `listprocessor` to **filter → sort → paginate** the combined stream.
4. `rbacPartitioner` — decides the partitions from what namespaces/resources the user can access.
5. `proxy.Store` — the actual Kubernetes connection.

Data stays `unstructured` until after filter/sort/paginate (so arbitrary CRDs work and partial
parallel results can accumulate), then becomes the API object list. The default schema also
wraps this in a metrics store (Prometheus).

Takeaways for us:
- Filter/sort/paginate on the **server** — don't pull everything and sort in the TUI.
- Lists are already RBAC-scoped per user; we won't see what we can't access.
- Newer Steve versions add a SQL/cache layer for big clusters — treat performance as Steve's
  job, and keep our client thin.

---

## 9. How this maps to rancher-tui

| TUI capability | Steve mechanism |
|---|---|
| Live resource tables for any type | `/v1/{type}`, schema-derived columns |
| `/` search / filter | `filter=` (and `projectsornamespaces=`) |
| Column sort | `sort=` |
| Scroll huge lists | `page`/`pagesize`/`revision` |
| Real-time updates (no flicker) | `/v1/subscribe` websocket + local store |
| Overview counts | `count` subscription |
| Context actions (logs, exec, install…) | object `links`/`actions`; `?link=`/`?action=` |
| Edit YAML in `$EDITOR`/neovim | `GET` object → edit → `PUT`/`PATCH` back |
| Delete | `DELETE /v1/{type}/{ns}/{name}` |
| Work across downstream clusters | cluster proxy prefix `/k8s/clusters/<id>/v1` |
| RBAC-correct menus | only show verbs/links/actions the schema/object grants |

---

## 10. Try it yourself

```bash
export RANCHER_URL=https://your-rancher.example.com
export RANCHER_TOKEN=token-xxxxx:yyyyyyyyyyyyyyyyyyyy
AUTH="Authorization: Bearer $RANCHER_TOKEN"

# What types exist?
curl -sk -H "$AUTH" "$RANCHER_URL/v1/schemas" | jq '.data[].id' | head

# List pods in the Rancher-local cluster, newest first, name contains "rancher"
curl -sk -H "$AUTH" "$RANCHER_URL/v1/pod?filter=metadata.name=rancher&sort=-metadata.creationTimestamp&pagesize=10" | jq '.count, .data[].id'

# Same, but against a downstream cluster (find its id first)
curl -sk -H "$AUTH" "$RANCHER_URL/v1/management.cattle.io.clusters" | jq '.data[] | {id, name: .spec.displayName}'
curl -sk -H "$AUTH" "$RANCHER_URL/k8s/clusters/<clusterID>/v1/pod" | jq '.count'

# Watch counts live (install websocat; pass the token via header in a real client)
websocat -k "wss://your-rancher.example.com/v1/subscribe"
# then type: {"resourceType":"count"}
```

---

## 11. Security note (a real lesson, not hypothetical)

Advisory **GO-2025-3648**: a version of `github.com/rancher/steve` **did not verify the
server's TLS certificate**, enabling man-in-the-middle attacks. When we build our client:
- **Verify certificates by default**; support a custom CA bundle.
- Make "insecure" an explicit, loud, opt-in flag — never the silent default.
- Store tokens in the OS keyring, not plaintext.

(These land in the deferred **auth/session** milestone, but the principle shapes the client
from day one.)

---

## Sources

- [rancher/steve — README (Steve `/v1` reference)](https://github.com/rancher/steve/blob/master/README.md)
- [rancher/steve — repo](https://github.com/rancher/steve)
- [rancher/apiserver — the API framework under Steve](https://github.com/rancher/apiserver)
- [Rancher API Extensions (wiki)](https://github.com/rancher/rancher/wiki/Rancher-API-Extensions)
- [rancher/shepherd — Go client with a SteveClient (reference implementation)](https://pkg.go.dev/github.com/rancher/shepherd/clients/rancher/v1)
- [Rancher Dashboard (consumer of Steve)](https://github.com/rancher/dashboard)
- [Rancher Manager docs](https://ranchermanager.docs.rancher.com/)
