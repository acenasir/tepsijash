// tepsijashd is the Tepsijash Cloud control plane: one static binary that
// serves the dashboard/API, authenticates users, provisions per-user
// instances onto Docker nodes, and runs the backup/suspend/purge loops.
package main

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/acenasir/tepsijash/control-plane/internal/auth"
	"github.com/acenasir/tepsijash/control-plane/internal/backup"
	"github.com/acenasir/tepsijash/control-plane/internal/config"
	"github.com/acenasir/tepsijash/control-plane/internal/httpapi"
	"github.com/acenasir/tepsijash/control-plane/internal/provision"
	"github.com/acenasir/tepsijash/control-plane/internal/reaper"
	"github.com/acenasir/tepsijash/control-plane/internal/store"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	st, err := store.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer st.Close()

	engine := &backup.Engine{Repository: cfg.ResticRepository}
	if !engine.Enabled() {
		log.Warn("RESTIC_REPOSITORY not set: backups and disaster recovery are DISABLED — do not run production like this")
	}
	prov := provision.New(cfg, st, engine, log)
	a := auth.New(cfg, st, log)
	srv := httpapi.New(cfg, st, a, prov, log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := bootstrapLocalNode(ctx, st, log); err != nil {
		return err
	}

	go reaper.New(cfg, st, prov, log).Run(ctx, time.Minute)

	httpSrv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
	}()

	log.Info("tepsijashd listening", "addr", cfg.Addr, "base_domain", cfg.BaseDomain, "tiers", len(cfg.Tiers))
	if err := httpSrv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// bootstrapLocalNode registers the machine's own Docker socket as a node
// when TEPSI_LOCAL_NODE=1 and no nodes exist yet — so a single-server
// deployment (control plane and workloads on one box) needs zero admin API
// calls to become functional.
func bootstrapLocalNode(ctx context.Context, st *store.Store, log *slog.Logger) error {
	if os.Getenv("TEPSI_LOCAL_NODE") != "1" {
		return nil
	}
	nodes, err := st.Nodes(ctx)
	if err != nil || len(nodes) > 0 {
		return err
	}
	n := &store.Node{
		Name:       "local",
		DockerHost: "unix:///var/run/docker.sock",
		// Reserve headroom for the OS, Traefik, and the control plane by
		// advertising one core / 2 GB less than the machine has.
		CPUs:     float64(max(runtime.NumCPU()-1, 1)),
		MemoryGB: localMemoryGB(),
		Healthy:  true,
	}
	if err := st.AddNode(ctx, n); err != nil {
		return err
	}
	log.Info("bootstrapped local docker node", "cpus", n.CPUs, "memory_gb", n.MemoryGB)
	return nil
}

// localMemoryGB reads total RAM from /proc/meminfo, minus 2 GB headroom.
func localMemoryGB() float64 {
	raw, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 2
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if !strings.HasPrefix(line, "MemTotal:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			break
		}
		kb, err := strconv.ParseFloat(fields[1], 64)
		if err != nil {
			break
		}
		return math.Max(math.Floor(kb/1024/1024)-2, 1)
	}
	return 2
}
