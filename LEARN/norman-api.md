# Norman API (`/v3`) — how we create & manage Rancher itself

> **One-line mental model:** Norman is the framework behind Rancher's **management API**
> (`/v3`). It turns Go structs into a self-describing, HATEOAS REST API backed by Kubernetes
> CRDs (`management.cattle.io`, `project.cattle.io`, …). Where Steve (`/v1`) is generic
> Kubernetes, **Norman (`/v3`) is Rancher-specific**: clusters, projects, users/RBAC,
> catalogs, cloud credentials, settings, and the cluster-registration command. This is the API
> we use to **create and manage a Rancher**.

Sources: [rancher/norman](https://github.com/rancher/norman) ·
[rancher/norman README](https://github.com/rancher/norman/blob/master/README.md) ·
["Who is Norman and why does he do so much work?"](https://support.tools/who-is-norman-and-why-does-he-do-so-much-work/)

> **See also:** [`rancher-api-tiers.md`](./rancher-api-tiers.md) — why `/v1`/`/v2`/`/v3` don't
> form a hierarchy, and Steve-vs-Norman at a glance.

---

## 1. What Norman is

Norman is "an API framework for building Rancher-style APIs backed by Kubernetes
CustomResources and their controllers." Concretely it:

- **Generates a REST API from Go types** — self-describing, with schemas, links, and actions.
- **Manages CRDs and controllers dynamically** — e.g. creating a cluster via `/v3/clusters`
  ensures a `Cluster` CRD object (`management.cattle.io/v3`) exists and is reconciled.
- **Is the backbone of the Rancher server** — the classic Rancher UI talks to Norman rather
  than to Kubernetes directly; it coordinates requests across server pods (HA).

So a `POST /v3/clusters` call becomes a Kubernetes object like:

```yaml
apiVersion: management.cattle.io/v3
kind: Cluster
metadata:
  name: c-m-abcd1234
  finalizers: [ wrangler.cattle.io/mgmt-cluster-remove ]
  annotations:
    authz.management.cattle.io/creator-role-bindings: "..."
  labels:
    provider.cattle.io: rke2
spec:
  displayName: lab-cluster
status:
  state: active
```

Norman is the translation layer between that friendly JSON and the CRD + its controllers.

---

## 2. Base URLs & auth

```
Management API:  https://<rancher>/v3
Public (login):  https://<rancher>/v3-public
Schemas:         https://<rancher>/v3/schemas
```

Two auth styles:
- **Bearer token** (what we'll use): `Authorization: Bearer <id>:<secret>`.
- **Access key / secret key** as HTTP basic auth (older style):
  ```bash
  curl -u "$CATTLE_ACCESS_KEY:$CATTLE_SECRET_KEY" \
       -H 'Accept: application/json' \
       "https://rancher.example.com/v3/clusters/c-m-abcd1234"
  ```

### Logging in (deferred milestone, but here's the shape)
```
POST /v3-public/localProviders/local?action=login
{ "username": "admin", "password": "..." }
→ returns a token (id:secret) you then send as Bearer.
```
Tokens are themselves a managed resource: `GET/POST/DELETE /v3/tokens` (create scoped keys,
list, revoke). *(Full auth/session/multi-server is a later milestone — see the backlog.)*

---

## 3. The HATEOAS object model (same spirit as Steve)

Every Norman response is self-describing. A single object carries:

```jsonc
{
  "id": "c-m-abcd1234",
  "type": "cluster",
  "baseType": "cluster",
  "name": "lab-cluster",
  "state": "active",
  "links":   { "self": "...", "update": "...", "remove": "...", "nodes": "...", "clusterRegistrationTokens": "..." },
  "actions": { "generateKubeconfig": "...", "importYaml": "...", "backupEtcd": "..." },
  // ...management-type fields: name, description, labels at the root
}
```

- **`links`** → GET related collections/sub-resources (e.g. a cluster's `nodes`).
- **`actions`** → POST operations (e.g. `generateKubeconfig`, `backupEtcd`).
- Collections look like `{ "type": "collection", "resourceType": "cluster", "data": [ ... ] }`.

→ Just like Steve, **we build menus from `links`/`actions`**, which keeps them RBAC-correct.

### Schemas
`GET /v3/schemas` lists every management type and its fields, filters, and
`collectionActions`/`resourceActions`. This is how the Rancher UI knows what forms to render —
and how we can too.

---

## 4. Query parameters (list requests)

Norman's are similar to Steve's but predate them (slightly different names):

| Param | Meaning |
|---|---|
| `<field>=<value>` | Filter by field, e.g. `/v3/clusters?state=active` |
| `<field>_like=`, `_notlike`, `_lt`, `_gt`, `_prefix`, `_suffix` | Modifier filters |
| `sort=<field>` & `order=asc|desc` | Sorting |
| `limit=<n>` & `marker=<token>` | Pagination (marker-based) |

Example: `GET /v3/clusters?state=active&sort=name&order=asc&limit=100`.

---

## 5. The management resources we'll use

These are the `/v3` collections behind "**create & manage Rancher**." Ordered by how early we
need them (full priority list is in `feats/rancher-features-todo.md`):

| Resource | Endpoint | What we do with it |
|---|---|---|
| **Clusters** | `/v3/clusters` | List, view state/health, create (RKE2/K3s/imported), upgrade k8s, delete |
| **Cluster registration tokens** | `/v3/clusterregistrationtokens` | Get the `kubectl apply` **import command** for "register existing cluster" |
| **Cloud credentials** | `/v3/cloudcredentials` | Store provider creds Rancher uses to provision nodes |
| **Node/machine pools & templates** | `/v3/nodepools`, `/v3/nodetemplates` | Scale/replace nodes on provisioned clusters |
| **Projects** | `/v3/projects` | Rancher's grouping of namespaces; quotas, defaults |
| **Users** | `/v3/users` | Create/manage users |
| **Global roles / role templates** | `/v3/globalroles`, `/v3/roletemplates` | RBAC: who can do what, cluster/project roles |
| **Role bindings** | `/v3/clusterroletemplatebindings`, `/v3/projectroletemplatebindings`, `/v3/globalrolebindings` | Assign roles to users/groups |
| **Catalogs / chart repos** | `/v3/catalogs` (legacy) → `catalog.cattle.io.clusterrepos` via Steve | App/chart sources (newer apps live on the Steve side) |
| **Settings** | `/v3/settings` | Global Rancher settings: `server-url`, versions, feature flags |
| **Tokens** | `/v3/tokens` | API keys / sessions (auth milestone) |
| **Auth configs** | `/v3/authconfigs` | External auth providers (later) |

Actions worth knowing:
- `POST /v3/clusters/<id>?action=generateKubeconfig` → kubeconfig for a cluster.
- `POST /v3/clusters` with a provisioning spec → create a cluster through Rancher's drivers.
- A cluster's `clusterRegistrationTokens` link yields the **import one-liner** we display for
  "add an existing cluster."

> Note on apps: in modern Rancher, **Helm app install/upgrade lives on the Steve side**
> (`catalog.cattle.io.clusterrepos`, `catalog.cattle.io.apps`, with `?action=install`), even
> though older catalogs were a `/v3` concept. We'll use Steve for app actions and Norman for
> the management objects above. See `steve-api.md` §6.

---

## 6. Generated clients (how Rancher itself consumes Norman)

Rancher code uses **generated Go clients** per API group, e.g.:
- `github.com/rancher/rancher/pkg/generated/norman/management.cattle.io/v3`
- `github.com/rancher/rancher/pkg/generated/norman/project.cattle.io/v3`
- (historically `github.com/rancher/types/apis/management.cattle.io/v3`)

For our TUI we likely **won't import these heavy clients**. A thin REST client (net/http +
typed structs for just the fields we render) keeps the dependency tree small and keeps *you*
able to read every call. We can lift struct definitions from the generated types as reference.
(`rancher/shepherd` is a good, lighter reference client used in Rancher's own tests.)

---

## 7. Norman (`/v3`) vs Steve (`/v1`) — when to use which

| | **Norman `/v3`** | **Steve `/v1`** |
|---|---|---|
| Purpose | Rancher **management** objects | Generic **Kubernetes** resources |
| Backs | Classic Rancher UI | New Rancher Dashboard |
| Scope | Rancher server (clusters, users, settings…) | Any cluster via proxy `/k8s/clusters/<id>/v1` |
| Types | Fixed Rancher management types | Every built-in + CRD, schema-driven |
| We use it to | **Create & manage Rancher**, import clusters, RBAC, settings | **Live views**, logs/exec, edit YAML, app install |
| Live updates | Supported, but we lean on Steve for this | `/v1/subscribe` websocket (our live engine) |

**Rule of thumb for rancher-tui:** *Rancher-level thing?* → Norman `/v3`. *Kubernetes resource
inside a cluster?* → Steve `/v1`. The UI juggles both connections at once (plus the downstream
Steve), just like the real dashboard.

---

## 8. Try it yourself

```bash
export RANCHER_URL=https://your-rancher.example.com
export RANCHER_TOKEN=token-xxxxx:yyyyyyyyyyyyyyyyyyyy
AUTH="Authorization: Bearer $RANCHER_TOKEN"

# What management types exist?
curl -sk -H "$AUTH" "$RANCHER_URL/v3/schemas" | jq '.data[].id' | head -40

# List clusters Rancher manages
curl -sk -H "$AUTH" "$RANCHER_URL/v3/clusters" | jq '.data[] | {id, name, state, k8s: .version.gitVersion}'

# Inspect one cluster's links & actions (this is what our context menu reads)
curl -sk -H "$AUTH" "$RANCHER_URL/v3/clusters/<id>" | jq '{links, actions}'

# Get the import/registration command for a cluster
curl -sk -H "$AUTH" "$RANCHER_URL/v3/clusterregistrationtokens?clusterId=<id>" \
  | jq '.data[0] | {insecureCommand, command, manifestUrl}'

# Read a global setting
curl -sk -H "$AUTH" "$RANCHER_URL/v3/settings/server-url" | jq '{name: .id, value}'
```

---

## Sources

- [rancher/norman — repo](https://github.com/rancher/norman)
- [rancher/norman — README](https://github.com/rancher/norman/blob/master/README.md)
- [rancher/norman — `api/` directory (server, handlers, writer, validate)](https://github.com/rancher/norman/tree/master/api)
- ["Who is Norman and Why Does He Do So Much Work?" — support.tools](https://support.tools/who-is-norman-and-why-does-he-do-so-much-work/)
- [Rancher UI Extensions — API resources & schemas](https://extensions.rancher.io/internal/code-base-works/api-resources-and-schemas)
- [Generated management types (`management.cattle.io/v3`)](https://pkg.go.dev/github.com/rancher/types/apis/management.cattle.io/v3)
- [Rancher Manager docs](https://ranchermanager.docs.rancher.com/)
