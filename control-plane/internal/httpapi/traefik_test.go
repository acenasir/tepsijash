package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/acenasir/tepsijash/control-plane/internal/store"
)

func traefikConfig(t *testing.T, f *fixture) map[string]any {
	t.Helper()
	w := httptest.NewRecorder()
	f.srv.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/traefik/config", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d: %s", w.Code, w.Body)
	}
	var cfg map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg["http"].(map[string]any)
}

func TestTraefikConfigRoutesLocalAndRemoteInstances(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	_, user := f.login(t, "u@example.com")

	local := &store.Node{Name: "local", DockerHost: "unix:///var/run/docker.sock", CPUs: 4, MemoryGB: 8, Healthy: true}
	remote := &store.Node{Name: "w1", DockerHost: "tcp://10.0.0.5:2376", CPUs: 4, MemoryGB: 8, Healthy: true}
	for _, n := range []*store.Node{local, remote} {
		if err := f.st.AddNode(ctx, n); err != nil {
			t.Fatal(err)
		}
	}
	mk := func(slug, nodeID, state string, hostPort int) *store.Instance {
		inst := &store.Instance{
			ID: store.NewID(), UserID: user.ID, NodeID: nodeID, Slug: slug, TierID: "starter",
			State: state, HostPort: hostPort, VolumeName: "v", LastActive: time.Now(), CreatedAt: time.Now(),
		}
		if err := f.st.CreateInstance(ctx, inst); err != nil {
			t.Fatal(err)
		}
		return inst
	}
	localInst := mk("t-local", local.ID, store.StateRunning, 0)
	remoteInst := mk("t-remote", remote.ID, store.StateRunning, 32768)
	mk("t-off", local.ID, store.StateSuspended, 0)

	cfg := traefikConfig(t, f)
	routers := cfg["routers"].(map[string]any)
	services := cfg["services"].(map[string]any)

	if len(routers) != 2 {
		t.Fatalf("only running instances get routes; want 2 routers, got %d", len(routers))
	}
	backend := func(inst *store.Instance) string {
		svc := services["tepsi-"+inst.ID].(map[string]any)
		servers := svc["loadBalancer"].(map[string]any)["servers"].([]any)
		return servers[0].(map[string]any)["url"].(string)
	}
	if got := backend(localInst); got != "http://tepsi-"+localInst.ID+":3000" {
		t.Errorf("local backend = %s", got)
	}
	if got := backend(remoteInst); got != "http://10.0.0.5:32768" {
		t.Errorf("remote backend = %s", got)
	}
	router := routers["tepsi-"+localInst.ID].(map[string]any)
	if rule := router["rule"].(string); rule != "Host(`t-local.app.test`)" {
		t.Errorf("rule = %s", rule)
	}
	mw := cfg["middlewares"].(map[string]any)
	if _, ok := mw["tepsi-auth"]; !ok {
		t.Error("forward-auth middleware missing from dynamic config")
	}
}
