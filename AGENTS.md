# AGENTS.md

## Cursor Cloud specific instructions

This repository is a **single Go product**: `xp-tracker`, a read-only Prometheus
exporter for Crossplane claims, composite resources (XRs), XR-linked managed
resources (MRs), and low-cardinality package meta-types. The entrypoint is
`cmd/exporter` (`:8080` → `/metrics`, `/healthz`, `/readyz`).

Product invariants that used to live only as prose are enforced in tests
(discovery skip sibling parity, no `composition` inventory Prom label, `/readyz`
waits on `FirstPollDone`, env GVR merge via `ApplyDiscoveredInventory`,
toolchain pin alignment, MR poll concurrency ≤ client burst). Prefer extending
those checks over restating rules here.

### Toolchain

- **Go** and **golangci-lint** versions are pinned in `go.mod` and `.mise.toml`
  (CI reads the same golangci-lint version). Do not hard-code version literals
  in this file — `internal/invariants` fails if the pin files drift.
- The Cloud Agent image provides Go; `golangci-lint` may need installing to a
  user-writable `bin` if `/usr/local/bin` is not writable. `mise` itself is
  **not** installed here.

### Standard dev commands (no cluster required)

CI-equivalent checks use fakes — **no Kubernetes cluster needed**. See the
`Makefile`:

- `make build` / `make vet` / `make lint` / `make test`
- `make check` / `make ci`
- `make e2e` — kind + Crossplane 2.0.x + sample inventory (Docker, kind, helm,
  kubectl; **not** kindplane). CI: `.github/workflows/e2e.yml` on
  `workflow_dispatch`, weekday 06:00 UTC cron, and PRs labelled `e2e` only.

### Running the exporter end-to-end (requires a Crossplane cluster)

The binary **exits at startup** with `no XR GVRs discovered from XRDs` unless it
can reach a cluster with Crossplane XRDs. `make dev` uses external `kindplane`,
which is **not installed here**. Manual equivalent:

1. Docker is not running by default. Docker 29 in this VM needs
   `fuse-overlayfs`, `iptables-legacy`, and the `containerd-snapshotter` feature
   **disabled** (`/etc/docker/daemon.json`), then start `dockerd` in the
   background. Install `kind`/`kubectl`/`helm` for e2e only (not in the update
   script).
2. `kind` runs via Docker as **root**: `sudo kind create cluster`, then
   `sudo kind get kubeconfig --name <cluster> > /tmp/kubeconfig` and
   `export KUBECONFIG=/tmp/kubeconfig`.
3. Install **Crossplane v2** (chart `crossplane-stable/crossplane`, e.g.
   `2.0.x`) — required for v1+v2 XRDs and `v1alpha1` MRDs.
4. Apply `hack/samples/`. `make samples-apply` may time out waiting on
   `function-patch-and-transform` from `xpkg.upbound.io` — non-fatal; XRDs still
   establish. You can apply `hack/samples/claims.yaml` directly.
5. Run with sample annotation keys:
   `KUBECONFIG=/tmp/kubeconfig CREATOR_ANNOTATION_KEY=xptracker.dev/created-by TEAM_ANNOTATION_KEY=xptracker.dev/team POLL_INTERVAL_SECONDS=10 ./bin/xp-tracker`
   then `curl localhost:8080/metrics`.
6. `make e2e` is the kindplane-free CI path (Crossplane `2.0.2`, `provider-nop`
   from `hack/e2e/versions.env`, samples, `hack/e2e/assert-metrics.sh`).
   Function/provider Healthy waits may time out — non-fatal; e2e falls back to
   sample Active MRD + CRD. Label PRs `e2e` to run in GitHub Actions.

All configuration is via environment variables — see
`deploy/base/configmap.yaml` and the `README`.
