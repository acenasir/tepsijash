# Tepsijash Cloud — Managed Hosting Architecture

This document describes the managed hosting layer: what it is, why it is
shaped this way, what it costs to run, and how it grows. The audience is
the product team (who own the app being hosted) and whoever operates the
platform next.

## Goals

1. **Zero-friction onboarding.** A user logs in with their email, picks a
   hardware tier, and has their own authenticated instance at
   `https://<slug>.app.<domain>` in about a minute.
2. **Rock-solid persistence.** A dead server must never mean lost user
   state. Every instance's data is continuously snapshotted off-machine;
   recovery onto a fresh node is one API call.
3. **No cloud lock-in.** Every moving part runs on commodity Linux VMs from
   any provider and stores backups in any S3-compatible bucket. Migrating
   providers is "rsync the head node, re-point DNS".
4. **Operable by a small team.** One static binary, one SQLite file, one
   reverse proxy. No Kubernetes, no managed-service sprawl, no YAML farm.

Non-goals for the MVP: billing (stub tiers carry prices but nothing charges
cards yet), per-instance disk quotas, multi-region, autoscaling.

## The stack, and why

| Layer | Choice | Why |
|---|---|---|
| Control plane | Go, single binary (`tepsijashd`) | Static deploys, tiny footprint, first-class HTTP + concurrency |
| State | SQLite (WAL) | One process writes it; a file on a backed-up disk beats a DB cluster at this scale. Schema is Postgres-portable when needed |
| Compute | Docker on plain VMs | Per-user container + named volume + cgroup limits = the isolation and tiering we need without an orchestrator |
| Routing/TLS | Traefik v3 | Polls the control plane for routes (HTTP provider), terminates TLS with Let's Encrypt, enforces auth via forward-auth |
| Auth | Magic-link email + cookie sessions | No password storage or reset flows; swaps to OAuth later without touching the session model |
| Backups | restic → any S3-compatible bucket | Encrypted, deduplicated, provider-neutral; retention policy built in |

Kubernetes was deliberately rejected: it solves problems (scheduling
hundreds of heterogeneous services, rolling topology changes, team-scale
RBAC) this platform does not have, at an operational cost a product-focused
team should not pay. The placement problem here is "find a VM with enough
free RAM", which is 40 lines of Go. If the platform ever outgrows this, the
control plane's data model (instances, nodes, tiers) maps 1:1 onto a Nomad
or Kubernetes backend — the provisioner is the only package that would
change.

## Topology

```
                        DNS: cloud.app.example.com → head node
                             *.app.example.com     → head node
                              │
                     ┌────────▼─────────  head node (VM 1) ─────────────┐
                     │  Traefik :443                                    │
                     │   ├─ routes from control plane (poll /traefik/…) │
                     │   ├─ TLS via Let's Encrypt                       │
                     │   └─ forward-auth → control plane /authz         │
                     │  tepsijashd :8080 (dashboard, API, lifecycle)    │
                     │  SQLite + local Docker = worker #0               │
                     │   └─ tepsi-<id> containers + tepsi-data volumes  │
                     └────────┬───────────────────────┬────────────────-┘
              docker mTLS :2376                  docker mTLS :2376
                     ┌────────▼────────┐        ┌───────▼─────────┐
                     │ worker node w1  │        │ worker node w2  │
                     │ dockerd + ufw   │        │ dockerd + ufw   │
                     │ tepsi containers│        │ tepsi containers│
                     └────────┬────────┘        └───────┬─────────┘
                              │      restic (encrypted) │
                              └───────────┬─────────────┘
                                  ┌───────▼────────┐
                                  │ S3-compatible  │
                                  │ backup bucket  │
                                  └────────────────┘
```

- **Day one** everything runs on the head node (`TEPSI_LOCAL_NODE=1` makes
  its own Docker engine worker #0).
- **Scaling out** is: boot a VM from `deploy/cloud-init/worker-node.yaml`,
  register it with one `POST /api/admin/nodes` call. The placer starts
  using it immediately.
- Remote instances publish their app port on an ephemeral host port,
  firewalled so **only the head node** can reach it; users always come in
  through Traefik.

## Request path (what "authenticated environment" means)

Every request to `https://<slug>.app.<domain>` hits Traefik, which calls
the control plane's `/authz` (forward-auth) before proxying:

1. No valid session cookie → redirect to the dashboard login.
2. Valid session but not the instance's owner → 404 (no existence leak).
3. Owner + instance running → 200, request proxied; instance's
   `last_active` is touched (throttled to 1 write/min) for the idle reaper.
4. Owner but suspended → redirect to dashboard, which offers Resume.

The session cookie is scoped to the base domain, so one login covers the
dashboard and the user's instance. The product app itself can stay
completely auth-unaware — it trusts the `X-Tepsi-User` header, and its port
is unreachable except through Traefik.

## Instance lifecycle

```
             create (pick tier)
                  │
            provisioning ──failure──► error ──(delete/retry)
                  │
                running ◄────────► suspended        (idle reaper / user)
                  │                    │
                  └──── deleting ◄─────┘             (user delete)
                           │
                        deleted ── grace period ──► volume purged
```

- **Placement**: healthiest node with most free memory that fits the tier
  (reservation-based accounting: sum of tier sizes, not live usage —
  predictable, no oversubscription surprises in v1).
- **Idle suspension** (default 72 h without traffic): backup first, then
  stop the container. The reservation is kept so Resume can never fail for
  capacity reasons. This is the main cost lever — most trial users go idle.
- **Delete** takes a final backup, removes the container, keeps the volume
  for a 14-day grace period (configurable), then the reaper purges it.
- **Tier resize** updates cgroup limits in place — no restart, no data
  move.

## Persistence & disaster recovery

The contract: **an instance's state survives the loss of its node.**

- Every instance's `/data` volume is snapshotted by restic every 6 h
  (configurable), plus before every suspend and delete. Snapshots are
  encrypted client-side, deduplicated, tagged `instance-<id>`, and stored
  in the S3-compatible bucket.
- Retention: 7 daily + 4 weekly per instance, pruned by the reaper.
- Backups run as one-shot restic containers **on the node that owns the
  volume** — data flows node → bucket directly, never through the control
  plane.
- **RPO** = backup interval (≤ 6 h, tunable per cost tolerance).
  **RTO** = minutes: `POST /api/admin/instances/<id>/recover {node_id}`
  re-creates volume + container on the target node and restores the latest
  snapshot. Traefik picks up the new route on its next poll; the URL never
  changes.
- The control plane's own SQLite file lives on the head node's volume and
  should be included in the head node's snapshot/backup schedule (it's
  metadata only — losing it loses no user data, and it's reconstructible
  from `docker ps` labels in the worst case).

The failure drill for a dead worker: mark unhealthy happens automatically
(health probe), then for each of its instances call `recover` with a
surviving node. That's it. A rehearsal script belongs in milestone 2.

## Security model

- Instance containers run with `no-new-privileges`, dropped `NET_RAW`, a
  pids limit, and hard CPU/memory limits.
- Remote Docker daemons require mutual TLS (private CA generated by
  `deploy/scripts/gen-docker-certs.sh`); plaintext `tcp://` is refused in
  code.
- Worker firewalls admit the Docker API and instance ports only from the
  head node.
- Login links and session tokens are stored as SHA-256 hashes; a leaked DB
  yields no usable credentials. Links expire in 15 min, sessions in 30 d.
- Admin API is a separate bearer token, disabled if unset.

Known MVP limits (roadmap items): instances on the head node share the
`tepsijash` Docker network with each other (per-instance networks are the
fix); disk usage is not quota-enforced; no rate limiting on the login
endpoint beyond link expiry. None of these block launch for a trusted early
cohort; all are milestone-4 hardening.

## Cost model (reference: Hetzner, mid-2026 pricing)

| Item | Spec | ~Cost/mo | Hosts |
|---|---|---|---|
| Head node CPX31 | 4 vCPU / 8 GB | €14 | control plane + Traefik + ~6 GB of instances |
| Worker CPX41 | 8 vCPU / 16 GB | €26 | ~14 GB of instances (e.g. 7× Starter or 3× Pro) |
| Backup bucket (B2/Hetzner) | per GB | ~€5 per TB | all snapshots (dedup'd) |

Worked example at 40 paying users (30 Starter, 8 Pro, 2 Power ≈ 108 GB
reserved): 1 head + 7 workers ≈ **€200/mo** infrastructure against
**≈ $500/mo** MRR at the placeholder prices — and idle suspension typically
halves the worker count in practice. The same layout on DigitalOcean or OVH
is a constant factor, not a redesign; nothing above uses a provider API.

## Scaling path

- **0–100 users**: exactly this architecture. Add workers as memory fills.
- **100–1,000**: move SQLite → Postgres (schema is ready), split the
  control plane from worker #0, add a second Traefik + head standby with
  DNS failover, wildcard cert via DNS challenge instead of per-host.
- **Beyond, or if requirements change shape** (multi-region, per-second
  billing, instant cold starts): swap the provisioner package for a Nomad
  or Kubernetes driver. The API, auth, data model, and backup story carry
  over unchanged.

## Milestones (fits the $10–20k envelope)

| # | Deliverable | Acceptance |
|---|---|---|
| 1 | Control plane MVP (this repo): auth, tiers, provisioning, routing/TLS, backups, suspend/delete lifecycle, single node | User signs up and reaches their instance over HTTPS; kill the app container, state survives |
| 2 | Multi-node + DR in anger: worker bootstrap, recovery drills, monitoring (Prometheus + alerting on node health, backup failures, cert expiry) | Scripted drill: destroy a worker, all its instances recovered < 15 min, zero data loss beyond RPO |
| 3 | Billing & self-service: Stripe subscriptions wired to tiers, dunning → suspend, invoices; admin console | A stranger can pay and get an instance with no human involved |
| 4 | Hardening & polish: per-instance networks, disk quotas, login rate limits, backup verification (restore-test automation), image upgrade rollout | Security review passes; upgrades roll across the fleet with < 30 s per-instance downtime |

Milestone 1 is delivered by this repository. 2 and 3 are roughly equal
chunks; 4 sizes to the remaining budget. Ongoing maintenance (upgrades,
alerts, capacity) is deliberately small by design — that's the point of
the boring stack.
