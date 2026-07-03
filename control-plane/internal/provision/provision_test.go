package provision

import (
	"context"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/acenasir/tepsijash/control-plane/internal/config"
	"github.com/acenasir/tepsijash/control-plane/internal/store"
)

func testSetup(t *testing.T) (*Provisioner, *store.Store, *config.Config) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	cfg := &config.Config{Tiers: config.DefaultTiers, BaseDomain: "app.test", AppPort: 3000}
	return New(cfg, st, nil, slog.Default()), st, cfg
}

func addNode(t *testing.T, st *store.Store, name string, cpus, memGB float64, healthy bool) *store.Node {
	t.Helper()
	n := &store.Node{Name: name, DockerHost: "unix:///var/run/docker.sock", CPUs: cpus, MemoryGB: memGB, Healthy: healthy}
	if err := st.AddNode(context.Background(), n); err != nil {
		t.Fatal(err)
	}
	return n
}

func addInstance(t *testing.T, st *store.Store, nodeID, tierID, state string) *store.Instance {
	t.Helper()
	u, err := st.UpsertUserByEmail(context.Background(), store.NewID()+"@example.com")
	if err != nil {
		t.Fatal(err)
	}
	inst := &store.Instance{
		ID: store.NewID(), UserID: u.ID, NodeID: nodeID, Slug: NewSlug(),
		TierID: tierID, State: state, VolumeName: "v", LastActive: time.Now(), CreatedAt: time.Now(),
	}
	if err := st.CreateInstance(context.Background(), inst); err != nil {
		t.Fatal(err)
	}
	return inst
}

func TestPlacePicksNodeWithMostFreeMemory(t *testing.T) {
	p, st, cfg := testSetup(t)
	ctx := context.Background()
	addNode(t, st, "small", 4, 8, true) // empty: 8 GB free
	big := addNode(t, st, "big", 8, 32, true)
	addInstance(t, st, big.ID, "pro", store.StateRunning) // big: 6 cpu / 28 GB free

	got, err := p.Place(ctx, cfg.TierByID("starter"))
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != big.ID {
		t.Errorf("placed on %s, want big node (28 GB free beats 8 GB)", got.Name)
	}
}

func TestPlaceSkipsUnhealthyAndFullNodes(t *testing.T) {
	p, st, cfg := testSetup(t)
	ctx := context.Background()
	addNode(t, st, "dead", 16, 64, false)
	full := addNode(t, st, "full", 4, 8, true)
	addInstance(t, st, full.ID, "power", store.StateRunning) // consumes all of it

	if _, err := p.Place(ctx, cfg.TierByID("starter")); err == nil {
		t.Fatal("expected placement to fail with no capacity")
	}
}

func TestPlaceIgnoresDeletedInstances(t *testing.T) {
	p, st, cfg := testSetup(t)
	ctx := context.Background()
	n := addNode(t, st, "n1", 4, 8, true)
	inst := addInstance(t, st, n.ID, "power", store.StateRunning)
	if _, err := p.Place(ctx, cfg.TierByID("power")); err == nil {
		t.Fatal("node should be full while instance is running")
	}
	if err := st.MarkInstanceDeleted(ctx, inst.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Place(ctx, cfg.TierByID("power")); err != nil {
		t.Fatalf("deleted instance should free capacity: %v", err)
	}
}

func TestSuspendedInstancesStillReserveCapacity(t *testing.T) {
	// A suspended instance must be able to resume, so its reservation holds.
	p, st, cfg := testSetup(t)
	ctx := context.Background()
	n := addNode(t, st, "n1", 4, 8, true)
	addInstance(t, st, n.ID, "power", store.StateSuspended)
	if _, err := p.Place(ctx, cfg.TierByID("power")); err == nil {
		t.Fatal("suspended instance should still reserve capacity")
	}
}

func TestNewSlugShapeAndUniqueness(t *testing.T) {
	seen := map[string]bool{}
	for range 1000 {
		s := NewSlug()
		if len(s) != 12 || s[:2] != "t-" {
			t.Fatalf("unexpected slug %q", s)
		}
		if seen[s] {
			t.Fatalf("duplicate slug %q", s)
		}
		seen[s] = true
	}
}
