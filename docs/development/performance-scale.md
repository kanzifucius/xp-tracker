# Performance plan: large XR and MR fleets

Planning notes for running xp-tracker against clusters with **large composite (XR) and managed resource (MR) counts**, and with **many Active MRDs** (often 1000+ MR GVRs on multi-provider fleets).

This is a prioritised engineering plan, not a shipped feature. Defaults and knobs below match the code at the time of writing; treat `make ci` and the env-var docs as source of truth if they drift.

## Goals and non-goals

**Goals**

- Keep a full poll cycle comfortably under `POLL_INTERVAL_SECONDS` (default 30s) on large fleets.
- Keep Prometheus series growth predictable as XR/MR object counts grow.
- Reduce API-server and exporter CPU/memory pressure without changing the product’s read-only contract.
- Add measurable benchmarks and self-metrics so regressions are visible before production.

**Non-goals**

- Replacing Crossplane controller metrics (reconcile latency, workqueues).
- Emitting full object payloads or high-cardinality free-text beyond the existing opt-in helpers.
- Requiring a cluster for unit/`make ci` checks (fakes remain the default path).

## Scale model (what “large” means here)

| Dimension | Modest | Large | Why it hurts |
|---|---|---|---|
| XR objects | hundreds | 5k–50k+ | Full object lists, sequential XR GVR polls, enrichment, per-name Prom series |
| MR objects (composite-labelled) | hundreds | 10k–100k+ | Same as XR, plus many GVR fan-outs and heavier MR label sets |
| Active MR GVRs | tens | 500–2000+ | One List (often paginated) per GVR per cycle; dominates wall clock |
| Namespaces in scope | few | hundreds | Multiplies namespaced list calls when `KUBE_NAMESPACE_SCOPE` is set |
| Prometheus scrapes | 1× poll | scrape ≪ poll | Collect rebuilds aggregations from the in-memory snapshot every scrape |

Rough series intuition (defaults on): each XR/MR is roughly **one label tuple × ~5–6 gauges**. Identity labels include `name`, so series count tracks **object count**, not “kinds × namespaces”. At 20k MRs that is already on the order of **~100k MR samples** before helpers, XR series, claims, or packages.

## Current path (poll → store → scrape)

```mermaid
flowchart LR
  API[Kubernetes API] -->|List Limit=500| Poller
  Poller -->|Replace* per GVR| Store[In-memory store]
  Poller -->|Enrich* under write lock| Store
  Prom[Prometheus scrape] -->|Snapshot + aggregate| Collectors
  Store --> Collectors
```

Relevant code:

- Poll loop and MR worker pool: `pkg/kube/poller.go`
- Client QPS/burst and MR concurrency: `pkg/kube/ratelimit.go` (`QPS=100`, `Burst=200`, `mrPollConcurrency=20`)
- Full unstructured conversion: `pkg/kube/convert.go`
- Enrichment and snapshots: `pkg/store/store.go`
- Per-object XR/MR series: `pkg/metrics/xr_collector.go`, `pkg/metrics/mr_collector.go`
- Collect timing smoke tests at 1k objects: `pkg/metrics/performance_test.go`

### Existing mitigations (keep these)

- **MR List fan-out** with a bounded worker pool (sequential MR listing would take minutes with 1000+ GVRs).
- **Composite label selector** on MR lists (`COMPOSITE_LABEL_KEY`, default `crossplane.io/composite`) so unlinked provider objects are not inventoried.
- **Server-side pagination** (`Limit: 500`) on all inventory poll lists (claims/XRs/MRs/packages). XRD and MRD discovery use unpaginated `ListOptions` and are an exception.
- **Composition is not a Prometheus inventory label** (enforced by tests).
- **Opt-in** high-cardinality helpers (`XR_CHILD_INFO_METRIC`, `MR_OWNER_INFO_METRIC`, `CONDITION_MESSAGE_INFO`, `RESOURCE_IDENTITY_LABELS`, transition timestamps). Docs already discourage `MR_OWNER_INFO_METRIC` around ~1200+ MRs.
- **Namespace scope** (`KUBE_NAMESPACE_SCOPE`) for namespaced claims/XRs/MRs.
- **Toggleable XR parent / MR owner / typed XR parent labels** to trim label width.
- Self-metrics: `xp_tracker_poll_duration_seconds`, `xp_tracker_poll_errors_total`, store object gauges, readiness gated on `FirstPollDone`.

## Bottlenecks (ranked)

### 1. Per-object Prometheus cardinality (highest product risk)

XR and MR collectors key on `name` (and MRs also on `external_name`, `provider_config`, linkage labels, etc.). Aggregation therefore collapses almost nothing when every object is unique.

**Impact:** Prometheus memory, scrape duration, remote-write cost, and dashboard query cost grow roughly linearly with XR+MR count × enabled gauges/helpers.

**Directions**

1. Document operational “cardinality budgets” and recommended flag sets for large fleets (see Phase 0).
2. Consider a **low-cardinality inventory mode** (aggregate by `group`/`kind`/`namespace`/`ready`/`reason`/…, drop `name` / `external_name`) behind an explicit env flag, keeping today’s per-object mode as default for smaller fleets.
3. Split “inventory counts” from “identity / edge” series more aggressively so operators can disable the expensive surface without losing readiness rollups.

### 2. Full-object List polling + empty MR GVR tax (highest API / CPU cost)

Every cycle lists **full unstructured objects** for every XR GVR (sequentially) and every MR GVR (pool of 20). Conversion walks specs, conditions, ownerRefs, and resourceRefs even though exporters only need a thin metadata+status projection. With 1000+ Active MRDs, most MR GVRs are often **empty** each cycle, yet still pay a List round-trip (≈ `ceil(MR_GVR_count / 20)` waves even when all results are empty).

**Impact:** API-server bytes and CPU, exporter allocs/GC, and wall-clock time dominated by GVR fan-out and large object bodies (provider MRs with big `status.atProvider`).

**Directions**

1. Prefer **metadata-oriented** list strategies where feasible (`PartialObjectMetadata` / metadata tables) **if** Ready/Synced and needed fields remain available; fall back to full objects when not.
2. **Skip or slow-probe cold/empty MR GVRs** (last-nonempty cache, longer probe cadence, or provider allowlists) so unused types do not tax every poll.
3. Longer term: **shared informers / watch caches** for hot GVRs so steady state is watch traffic, not full resync every `POLL_INTERVAL_SECONDS`. RBAC already allows `watch`; the poller is List-only today (architecture diagrams that say “List / Watch” should be corrected).
4. Make list page size and MR concurrency **configurable** (still constrained by client burst invariants in `pkg/kube/ratelimit.go`).
5. Consider **protobuf** / Accept headers where the dynamic client stack allows, to cut JSON decode cost.

### 3. XR GVR polling is sequential

Claims and XRs poll one GVR at a time; only MRs use `errgroup` concurrency. Clusters with many XRDs (nested platforms, many claim types) pay serial List latency before MR fan-out starts.

**Directions**

- Reuse the MR worker-pool pattern for XR (and optionally claim) GVRs with the same burst/QPS invariant tests.
- Preserve enrichment ordering: enrichment still runs **after** all Replace* calls for the cycle.

### 4. Enrichment and store lock contention (CPU + scrape latency)

`EnrichXRClaims` can be O(XRs × claims) in the label-miss path. `lookupParentXR` / `lookupOwnerXR` / `findXRByResourceRef` scan XR inventory (and resourceRefs) per child/MR. The whole enrichment phase holds the store write lock, blocking scrapes that need snapshots. Concurrent MR workers also contend on `ReplaceMRs` write locks during the List phase. `XRInfo.ResourceRefs` retained for every XR grow memory with composed-child fan-out (needed today for owner fallback).

**Directions**

1. Build **indexes** once per cycle: UID → XR, `(namespace,name)` → XR, claim XRRef maps, inverted resourceRef → XR.
2. Narrow lock scope: compute enrichments on snapshots, then apply a single swap / batched update; reduce `Replace*` contention (per-GVR shards or batch apply after workers finish).
3. Skip expensive resourceRef fallback when ownerRefs already resolve (already preferred; ensure it stays hot-path free).

### 5. Collect() rebuilds aggregations every scrape

Collectors snapshot slices and rebuild `map[aggKey]val` on every Prometheus scrape. Helper / relationship collectors may Snapshot again. Fast scrapes relative to poll interval repeat the same work. Very large `/metrics` payloads can approach the HTTP `WriteTimeout` (60s in `pkg/server`).

**Directions**

- Cache the last aggregation (or precompute gauges at end of poll) and invalidate on store generation / poll sequence.
- Share one scrape-coherent snapshot across collectors instead of N independent copies.
- Extend `performance_test.go` beyond 1k objects (10k / 50k) with allocs and wall-clock budgets; **add MR Collect and enrichment benches** (today only claim/XR Collect smoke tests exist).

### 6. Persistence amplification (S3 backend)

A successful cycle persists the full claim/XR/MR/package snapshot. Large MR fleets make Persist CPU, memory, and S3 PUT size significant and extend the critical section after enrichment.

**Directions**

- Compress snapshots; consider incremental or sharded blobs; allow “persist every N cycles”; document when `STORE_BACKEND=memory` is preferable for huge fleets.

## Phased plan

### Phase 0 — Measure and operate (docs + knobs, no behaviour change)

Ship guidance and observability so large fleets can be tuned with what already exists.

| Work item | Detail |
|---|---|
| Cardinality / ops guide | This page + links from env-var docs: which flags to turn **off** first at scale |
| Alert / dashboard notes | Tie scrape duration and `xp_tracker_poll_duration_seconds` to fleet size; call out readiness delays on first poll; note `xp_tracker_poll_errors_total{gvr=...}` grows with GVR inventory |
| Docs accuracy | Architecture diagrams say List/Watch; implementation is List-only — fix wording |
| Scale bench harness | Synthetic store benches at 10k/50k XR+MR **including MR Collect + enrichment**; optional kind soak with many MRD GVRs |
| Self-metrics | Break down poll duration by stage (XR list, MR list, enrich, persist) and by GVR count / empty-GVR Lists |

**Operator checklist (today)**

1. Leave opt-in helpers **off** (`MR_OWNER_INFO_METRIC`, `XR_CHILD_INFO_METRIC`, `CONDITION_MESSAGE_INFO`, `RESOURCE_IDENTITY_LABELS`, `CONDITION_TRANSITION_TIMESTAMPS`).
2. Prefer `owner_xr_*` / typed `xr_*` labels over edge `*_info` metrics when MR counts are large; set `MR_OWNER_XR_LABELS` / `MR_XR_PARENT_LABELS` / `XR_PARENT_LABELS` deliberately if Prometheus budget is tight.
3. Set `KUBE_NAMESPACE_SCOPE` when only a subset of namespaces matter.
4. Raise readiness `initialDelaySeconds` when first poll lists many GVRs (`docs/api/health.md`).
5. Align Prometheus scrape interval with `POLL_INTERVAL_SECONDS` (scraping faster does not freshen data).
6. Watch `xp_tracker_poll_duration_seconds`, `xp_tracker_store_*`, and `xp_tracker_poll_errors_total`.
7. Prefer `STORE_BACKEND=memory` on huge fleets unless S3 restore is required.

### Phase 1 — Poll throughput (API wall clock)

| Work item | Risk | Notes |
|---|---|---|
| Configurable `MR_POLL_CONCURRENCY` (+ keep ≤ burst invariant) | Low | Env-driven; extend `TestMRPollConcurrencyFitsClientBurst` |
| Concurrent XR (and claim) GVR polling | Medium | Same pool pattern; do not enrich mid-flight |
| Cold/empty MR GVR probe cadence + optional provider allowlist | Medium | Cuts the “1000+ empty Lists” tax without dropping hot types |
| Configurable list page size | Low | Default 500; tune for API latency vs chattiness |
| Stage timing metrics | Low | Guides whether Lists or enrich dominate |

### Phase 2 — Enrichment and scrape CPU

| Work item | Risk | Notes |
|---|---|---|
| Per-cycle indexes for parent/owner/claim joins | Medium | Correctness-sensitive; expand store tests |
| Reduce `Replace*` / Enrich write-lock contention | Medium | Batch apply after workers; scrape-friendly lock scope |
| Generation-cached Collect + shared scrape snapshot | Medium | Must not serve torn label sets across metrics |
| Heavier performance tests / benchmarks | Low | Gate CI on smaller sizes; larger sizes in optional job; cover MR Collect |

### Phase 3 — Cardinality product choices

| Work item | Risk | Notes |
|---|---|---|
| Low-cardinality inventory mode flag | High (UX) | Document PromQL breakage; Grafana query updates |
| Optional drop of `external_name` / unused MR labels | Medium | Compatibility + migration notes |
| Clear “identity vs rollup” metric families | High | May warrant a metrics major revision |

### Phase 4 — Architectural (larger bets)

| Work item | Risk | Notes |
|---|---|---|
| Informer / watch cache for discovered GVRs | High | Memory vs List trade-off; resync policy; RBAC already allows watch |
| Partial metadata / projected lists | High | Must preserve Ready/Synced/reason extraction |
| Persist strategy for huge snapshots | Medium | Only when `STORE_BACKEND=s3` |

## Suggested acceptance criteria

Use these as gates when implementing phases (numbers are starting points — recalibrate with real fleet profiles):

- Poll cycle p99 \< 0.8 × `POLL_INTERVAL_SECONDS` at target XR/MR/GVR counts in soak tests.
- `/metrics` gather for XR+MR collectors \< 1s at 10k objects with default labels (extend today’s 1k tests).
- No increase in default Prometheus series shape without an explicit opt-in flag.
- Enrichment remains correct for: legacy claim↔XR, nested XR parents (UID-validated), MR composite + ownerRefs + resourceRef fallback.
- `mrPollConcurrency ≤ clientBurst` (and any new pools) stay enforced by invariants tests.
- `make ci` stays cluster-free; e2e/`workflow_dispatch` covers soak only when labelled or scheduled.

## Quick mental model

- **Poll time** ≈ f(#XR_GVRs sequential + ceil(#MR_GVRs / 20) + pages×500 + enrichment).
- **Prometheus cost** ≈ f(≈6 × object_count × label_width).
- **Memory** ≈ store structs (incl. ResourceRefs) + List decode buffers + scrape copies (+ S3 JSON if enabled).

Polls do not overlap (single poller goroutine). If a cycle exceeds `POLL_INTERVAL_SECONDS`, ticker ticks are effectively skipped. xp-tracker remains a **single-replica** exporter — there is no sharded polling today.

## Implementation order (recommended)

1. Phase 0 docs + stage timing metrics + larger synthetic benches (incl. MR Collect).
2. Phase 1 concurrency/config knobs **and cold-GVR probing** (fastest wall-clock wins on GVR-heavy clusters).
3. Phase 2 indexes + Collect caching (CPU wins on object-heavy clusters).
4. Phase 3 cardinality mode only after measuring series impact on a real Prometheus.
5. Phase 4 informers/partial metadata once List bytes dominate and knobs are insufficient.

## Related docs

- [Environment variables](../configuration/environment-variables.md)
- [Health / readiness](../api/health.md)
- [Prometheus scraping](../deployment/prometheus.md)
- [Metrics reference](../metrics/reference.md)
