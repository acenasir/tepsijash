# Tepsijash Cloud

The managed hosting layer for Tepsijash: users log in with their email,
pick a hardware tier, and get their own isolated, authenticated instance
at `https://<slug>.app.<your-domain>` — backed up continuously, suspended
when idle, recoverable in minutes if a server dies.

Runs on plain Linux VMs from any provider. No Kubernetes, no cloud APIs,
no lock-in: one Go binary, SQLite, Docker, Traefik, and restic.

```
control-plane/   tepsijashd — dashboard, API, auth, provisioning, lifecycle
deploy/          head-node compose stack, worker cloud-init, cert tooling
docs/            ARCHITECTURE.md (design & why) · RUNBOOK.md (operations)
```

## Quick start (local, no TLS/SMTP)

```sh
cd control-plane
TEPSI_SECRET=$(openssl rand -hex 32) TEPSI_LOCAL_NODE=1 \
TEPSI_APP_IMAGE=traefik/whoami TEPSI_APP_PORT=80 \
  go run ./cmd/tepsijashd
```

Open http://localhost:8080, enter an email, copy the magic link from the
log output, pick a tier — a container is provisioned on your local Docker.
(Full routing needs the Traefik stack; see below.)

## Production

See [docs/RUNBOOK.md](docs/RUNBOOK.md). Short version:

```sh
cd deploy
cp .env.example .env && $EDITOR .env
docker compose up -d --build
```

plus DNS (`cloud.<base-domain>` and `*.<base-domain>` → the VM). Add
worker nodes with one API call each as you grow.

## How it fits together

Traefik polls the control plane for routes and asks it to authorize every
request (forward-auth), so instances are only reachable by their logged-in
owner. The provisioner places instances on the emptiest healthy node and
enforces tier limits via cgroups. restic snapshots every instance volume
to any S3-compatible bucket; a dead node is recovered with one admin API
call and no data loss beyond the backup interval.

Design rationale, cost model, security notes, and the milestone plan:
[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

## Development

```sh
cd control-plane
go test ./...
go vet ./...
```
