# LEARN — background you need to build rancher-tui

This folder is **study material**, not code docs. The goal: understand the systems
rancher-tui talks to *before* we write the client that talks to them, so you can approve and
own every line.

Guiding rule for this project: **nothing gets coded that you don't understand and approve.**
These notes exist to make that possible.

## Why these topics

rancher-tui is becoming the terminal UI *for Rancher*. Rancher is the backend. To read and
control what Rancher manages, we speak Rancher's two API layers:

- **Steve API (`/v1`)** — the generic, Kubernetes-style API. This is how we get k9s-grade
  live views of *any* resource (pods, deployments, nodes, CRDs…) in the Rancher-local cluster
  and, via the cluster proxy, in every downstream cluster. **This is the engine behind our
  live, sortable, filterable, watch-backed views.**
- **Norman API (`/v3`)** — the Rancher *management* API. This is how we create/manage Rancher
  itself: clusters, projects, users/RBAC, catalogs, cloud credentials, settings, and the
  registration command for importing clusters.

## Files

| File | What it teaches |
|---|---|
| ⭐ [`study-plan.md`](study-plan.md) | **Start here.** Ordered, checkbox study path through all the docs, with self-check questions and hands-on steps. |
| [`steve-api.md`](steve-api.md) | The `/v1` API: schemas, list/CRUD, filter/sort/pagination, links & actions, the `/v1/subscribe` websocket (how we get live updates), cluster proxy, and how it maps to our TUI. |
| [`norman-api.md`](norman-api.md) | The `/v3` API: HATEOAS model, management CRDs, auth/tokens, the key management resources we'll create & manage, generated clients, and Steve-vs-Norman. |

## Planned future notes (not written yet)

- `kubernetes-api.md` — raw kube API basics (exec, logs, port-forward over SPDY/websocket).
- `bubbletea-architecture.md` — the Elm/TEA model, how our state machine fits a client app.
- `harvester-install.md` — how Harvester is created (ISO auto-install / cloud); **create-only**
  for now, no management.
- `watch-and-informer-cache.md` — how to keep a local store fed by watches (the k9s trick).

## How to read the API files

Both files are written to be *tried*, not just read. Each has a "Try it yourself" section
with `curl`/`websocat` commands against a real Rancher. Get a token from the Rancher UI
(user avatar → **Account & API Keys** → **Create API Key**) and export it:

```bash
export RANCHER_URL=https://your-rancher.example.com
export RANCHER_TOKEN=token-xxxxx:yyyyyyyyyyyyyyyyyyyy   # "Bearer Token" from the UI
# verify:
curl -sk -H "Authorization: Bearer $RANCHER_TOKEN" "$RANCHER_URL/v1/schemas" | head
```

> ⚠️ `-k`/`insecure` disables TLS verification — fine for a lab, never for production. (Note
> the real-world lesson: a Steve TLS-verification bug, GO-2025-3648, is exactly why our future
> client must verify certs properly — see `steve-api.md`.)
