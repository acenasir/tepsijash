// Package reaper runs the platform's background maintenance loops:
//
//   - scheduled backups of running instances (the persistence guarantee)
//   - idle suspension (the cost-control guarantee: a stopped container
//     frees its CPU/RAM reservation for placement)
//   - purging volumes of deleted instances after the grace period
//   - node health probes, so placement avoids dead nodes and operators
//     get a log line the moment a node stops answering
//
// Each loop is independent and crash-isolated: a failure on one instance is
// logged and the sweep continues, so one wedged node cannot stall backups
// for everyone else.
package reaper

import (
	"context"
	"log/slog"
	"time"

	"github.com/acenasir/tepsijash/control-plane/internal/config"
	"github.com/acenasir/tepsijash/control-plane/internal/provision"
	"github.com/acenasir/tepsijash/control-plane/internal/store"
)

type Reaper struct {
	cfg  *config.Config
	st   *store.Store
	prov *provision.Provisioner
	log  *slog.Logger
}

func New(cfg *config.Config, st *store.Store, prov *provision.Provisioner, log *slog.Logger) *Reaper {
	return &Reaper{cfg: cfg, st: st, prov: prov, log: log}
}

// Run blocks until ctx is cancelled, ticking every interval.
func (r *Reaper) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.sweep(ctx)
		}
	}
}

func (r *Reaper) sweep(ctx context.Context) {
	r.probeNodes(ctx)
	r.backupDueInstances(ctx)
	r.suspendIdleInstances(ctx)
	r.purgeExpiredInstances(ctx)
}

func (r *Reaper) probeNodes(ctx context.Context) {
	nodes, err := r.st.Nodes(ctx)
	if err != nil {
		r.log.Error("reaper: list nodes", "err", err)
		return
	}
	for i := range nodes {
		n := &nodes[i]
		cli, err := r.prov.ClientForNode(n)
		healthy := err == nil
		if healthy {
			pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			healthy = cli.Ping(pingCtx) == nil
			cancel()
		}
		if healthy != n.Healthy {
			r.log.Warn("node health changed", "node", n.Name, "healthy", healthy)
			if err := r.st.SetNodeHealth(ctx, n.ID, healthy); err != nil {
				r.log.Error("reaper: set node health", "node", n.Name, "err", err)
			}
		}
	}
}

func (r *Reaper) backupDueInstances(ctx context.Context) {
	instances, err := r.st.InstancesByState(ctx, store.StateRunning)
	if err != nil {
		r.log.Error("reaper: list running instances", "err", err)
		return
	}
	for _, inst := range instances {
		due := inst.LastBackup == nil || time.Since(*inst.LastBackup) >= r.cfg.BackupInterval
		if !due {
			continue
		}
		if err := r.prov.Backup(ctx, inst); err != nil {
			r.log.Error("scheduled backup failed", "instance", inst.ID, "err", err)
			continue
		}
		r.log.Info("backup complete", "instance", inst.ID)
	}
}

func (r *Reaper) suspendIdleInstances(ctx context.Context) {
	if r.cfg.IdleSuspendAfter <= 0 {
		return
	}
	instances, err := r.st.InstancesByState(ctx, store.StateRunning)
	if err != nil {
		r.log.Error("reaper: list running instances", "err", err)
		return
	}
	for _, inst := range instances {
		if time.Since(inst.LastActive) < r.cfg.IdleSuspendAfter {
			continue
		}
		// Snapshot before stopping so "suspended" always implies "backed up".
		if err := r.prov.Backup(ctx, inst); err != nil {
			r.log.Error("pre-suspend backup failed; leaving instance running", "instance", inst.ID, "err", err)
			continue
		}
		if err := r.prov.Suspend(ctx, inst); err != nil {
			r.log.Error("idle suspend failed", "instance", inst.ID, "err", err)
			continue
		}
		r.log.Info("suspended idle instance", "instance", inst.ID, "idle_since", inst.LastActive)
	}
}

func (r *Reaper) purgeExpiredInstances(ctx context.Context) {
	instances, err := r.st.InstancesByState(ctx, store.StateDeleted)
	if err != nil {
		r.log.Error("reaper: list deleted instances", "err", err)
		return
	}
	for _, inst := range instances {
		if inst.DeletedAt == nil || time.Since(*inst.DeletedAt) < r.cfg.DeleteGracePeriod {
			continue
		}
		if inst.VolumeName == "" {
			continue // already purged
		}
		if err := r.prov.Purge(ctx, inst); err != nil {
			r.log.Error("purge failed", "instance", inst.ID, "err", err)
			continue
		}
		if err := r.st.ClearInstanceVolume(ctx, inst.ID); err != nil {
			r.log.Error("reaper: clear volume marker", "instance", inst.ID, "err", err)
			continue
		}
		r.log.Info("purged deleted instance volume", "instance", inst.ID)
	}
}
