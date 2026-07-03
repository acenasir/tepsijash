# Operations Runbook

Assumes the head node deployed per `deploy/docker-compose.yml` and
`$ADMIN` set to the admin token, `$CLOUD` to `https://cloud.<domain>`.

## First deploy

```sh
# On a fresh Ubuntu VM with docker + docker compose installed:
git clone <this repo> && cd tepsijash/deploy
cp .env.example .env && $EDITOR .env        # secrets: openssl rand -hex 32
docker compose up -d --build
```

DNS needed before instances work: `cloud.<base-domain>` and
`*.<base-domain>` → head node IP. Watch logs with
`docker compose logs -f control-plane`; in dev (no SMTP) magic links are
printed there.

## Add a worker node

```sh
cd deploy
./scripts/gen-docker-certs.sh init                 # first time only
./scripts/gen-docker-certs.sh worker w1 203.0.113.7
# paste certs into cloud-init/worker-node.yaml (+ head node IP), boot the VM
curl -X POST $CLOUD/api/admin/nodes \
  -H "Authorization: Bearer $ADMIN" \
  -d '{"name":"w1","docker_host":"tcp://203.0.113.7:2376","cpus":7,"memory_gb":14}'
```

Advertise ~1 CPU / 2 GB less than physical for OS headroom. The node is
used for placement immediately; the reaper probes its health every minute.

## A worker died

Symptoms: `node health changed healthy=false` in logs; instances on it
unreachable.

1. List its instances: `sqlite3 …/tepsijash.db "select id,slug from instances where node_id='<id>' and state='running'"`.
2. For each: `curl -X POST $CLOUD/api/admin/instances/<id>/recover -H "Authorization: Bearer $ADMIN" -d '{"node_id":"<healthy node>"}'`
   — restores the latest snapshot (RPO ≤ backup interval) and starts the
   container. The instance URL does not change.
3. If capacity is short, boot a new worker first (previous section).

## Backups

- Scheduled automatically (`TEPSI_BACKUP_INTERVAL`, default 6 h) plus
  before suspend/delete. Failures appear as `scheduled backup failed` log
  lines — treat repeats as a page.
- Manual: `POST $CLOUD/api/instances/<id>/backup` (as the owner) or run a
  reaper-style restic container by hand.
- Verify (do this monthly until milestone-4 automation): pick a random
  instance, `restic -r $RESTIC_REPOSITORY snapshots --tag instance-<id>`,
  restore to a scratch dir, sanity-check contents.

## Upgrading the product image

Set `TEPSI_APP_IMAGE` to the new tag and restart the control plane; new
instances use it immediately. Existing instances keep their image until
recreated — rolling restarts across the fleet are milestone-4 work. To
force one instance now: suspend + resume does **not** re-pull; use
recover onto the same node (backup → recreate → restore).

## Control plane maintenance

- State: single SQLite file in the `control-plane-data` volume. Snapshot it
  with the head node's backup routine.
- Upgrade: `docker compose build control-plane && docker compose up -d` —
  migrations run at boot; downtime is a few seconds and running instances
  are unaffected (Traefik keeps serving with its last-polled config).
- Logs: structured (slog) on stderr → `docker compose logs`.
