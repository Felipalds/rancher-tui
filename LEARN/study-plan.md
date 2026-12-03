# Study Plan — read the docs in this order

A guided path through everything written for the rancher-tui pivot. Goal: by the end you can
**explain the architecture and the two Rancher APIs well enough to approve/reject each coding
step.** Work top to bottom; check boxes as you go. Each item says *what it is*, *what you'll be
able to do after*, and a couple of **self-check** questions — if you can't answer them, re-read.

Suggested pace: ~2 short sessions. Steps 1–4 = the "why/what" (big picture). Steps 5–6 = the
"how" (the APIs — the core, do the hands-on). Steps 7–9 = build order + grounding in code.

---

## Part 1 — The big picture (why we're doing this)

- [ ] **1. `README.md`** (top banner + Roadmap only) — *~5 min*
  - What: the one-paragraph pivot and scope.
  - After: you can state the new identity in a sentence.
  - Self-check: What is the backend? What's "create-only"? What's deferred?

- [ ] **2. `docs/product.md`** (Vision + "Next identity" + Roadmap) — *~10 min*
  - What: vision, locked scope, the M0→M7 roadmap summary.
  - After: you know the milestone order and the non-negotiable UX spine.
  - Self-check: Name the four properties every resource view must have. Why is auth deferred
    safe to defer?

- [ ] **3. `feats/6-rancher-control-plane-tui.md`** — *~20 min*
  - What: the full vision — architecture shift, the Rancher-specific control surface (§4),
    neovim UX, production-readiness, scope table, deferred auth.
  - After: you understand *what* we're building and *why two API layers*.
  - Self-check: Why Steve for k8s and Norman for management? What does "the cluster proxy" buy
    us? Which section lists the features we'll implement one-by-one?

---

## Part 2 — The architecture (how the pieces fit)

- [ ] **4. `docs/architecture.md`** — read the whole file, but focus on **"Target Architecture
  (live Rancher client)"** — *~25 min*
  - What: the component box diagram, what each component does, the data flows, and the ADRs.
  - After: you can redraw the diagram from memory and justify "no daemon."
  - Self-check: Trace the **LIVE VIEW** flow end to end. Trace the **EDIT YAML** flow. Why is
    there no daemon (ADR-1)? What problem does durable job state solve (ADR-2)? Which layer is
    the *only* one allowed to talk to Rancher?
  - ✍️ Exercise: on paper, draw the four layers (TUI → Client → Domain/Day-0 → Persistence →
    External) and label one responsibility per box.

---

## Part 3 — The APIs (the core — do the hands-on) ⭐

> Get a Rancher to point at (a lab one is fine — even a local k3d + Rancher Helm, or an
> existing dev Rancher). Grab a token: UI → avatar → **Account & API Keys → Create API Key**.
> ```bash
> export RANCHER_URL=https://your-rancher.example.com
> export RANCHER_TOKEN=token-xxxxx:yyyyyyyyyyyyyyyyyyyy
> ```

- [ ] **5. `LEARN/steve-api.md`** — read, then **run the "Try it yourself" section** — *~40 min*
  - What: the `/v1` API — schemas, list/CRUD, filter/sort/pagination, links/actions, the
    `/v1/subscribe` websocket + counts, the cluster proxy, the perf model, security note.
  - After: you understand how our **live/sortable/filterable/watch-backed** views actually work
    — because they're API features, not client tricks.
  - Self-check: What does `filter=metadata.name=foo` do vs `&filter=...` (stacked)? What's the
    `revision` for in pagination? What arrives over `/v1/subscribe`? How do we render columns
    for a CRD we've never seen? What's the GO-2025-3648 lesson?
  - 🧪 Hands-on: list pods sorted + filtered; list the managed clusters; hit a downstream
    cluster via the proxy; open `/v1/subscribe` with websocat and subscribe to `count`.

- [ ] **6. `LEARN/norman-api.md`** — read, then **run its "Try it yourself"** — *~30 min*
  - What: the `/v3` management API — HATEOAS model, CRD mapping, the management resources we
    create/manage, auth/token shape, generated clients, Norman-vs-Steve.
  - After: you understand how we **create & manage Rancher** (clusters, import, users, settings).
  - Self-check: What Kubernetes object does `POST /v3/clusters` produce? Where does the cluster
    **import command** come from? For "install a Helm app," do we use Norman or Steve — and why?
  - 🧪 Hands-on: list `/v3/clusters`; dump one cluster's `{links, actions}`; fetch a cluster's
    `clusterregistrationtokens`; read the `server-url` setting.

> After 5 & 6, re-read the Norman-vs-Steve table in `norman-api.md` §7. If you can say which API
> you'd use for any given feature, you've got the core.

---

## Part 4 — The build order + grounding in the real code

- [ ] **7. `feats/rancher-features-todo.md`** — *~15 min*
  - What: the prioritized backlog (Milestone 0→7) we implement one feature at a time.
  - After: you know exactly what we build first and can reorder it if you disagree.
  - Self-check: What's in Milestone 0 and why must it come before everything? Which milestone is
    "create Harvester"? What's explicitly deferred?

- [ ] **8. Connect docs → existing code** (skim, ~30 min) — read these source files with the
  architecture doc open:
  - `internal/tui/root.go` — the state machine the new views plug into.
  - `internal/tui/keymap/keymap.go` + `whichkey.go` — the engine that becomes the command router.
  - `internal/tui/views/dashboard.go` — the home screen style we extend.
  - `internal/workflow/runner_new.go` — the deploy pipeline that becomes a durable job.
  - `internal/core/interfaces.go` — the Provider/Orchestrator contracts (day-0 side).
  - After: you can point to where each planned package *attaches* to today's code.
  - Self-check: Where would `internal/rancher/` be called from? Which existing file already does
    "background work + log file," i.e. the seed of durable job state?

- [ ] **9. Optional background** — *as needed*
  - `feats/2-harvester-libvirt.md` — the Harvester create path (Milestone 2).
  - `feats/rancher-tui-transformation.md` — the earlier Phase-1 plan (context).
  - `CLAUDE.md` — the project's working rules (incl. "don't code what you haven't approved").
  - `LEARN/README.md` — index + planned future notes.

---

## When you're done

You should be able to answer, without looking:
1. Why one binary and no daemon? (ADR-1) And what *does* need to persist? (ADR-2)
2. Steve vs Norman — which for what, and why two connections (plus the proxy)?
3. How a live view stays live without polling.
4. How editing a YAML in neovim round-trips back to Rancher.
5. What Milestone 0 must deliver before any feature work.

If all five are solid, we're ready to design **Milestone 0** (the `internal/rancher/` client
interface + first live view) for your approval — one small, reviewable step at a time.
