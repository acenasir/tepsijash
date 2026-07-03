package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/acenasir/tepsijash/control-plane/internal/auth"
	"github.com/acenasir/tepsijash/control-plane/internal/config"
	"github.com/acenasir/tepsijash/control-plane/internal/provision"
	"github.com/acenasir/tepsijash/control-plane/internal/store"
)

type fixture struct {
	srv  *Server
	st   *store.Store
	auth *auth.Auth
	cfg  *config.Config
}

func setup(t *testing.T) *fixture {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	cfg := &config.Config{
		Tiers:           config.DefaultTiers,
		BaseDomain:      "app.test",
		ControlPlaneURL: "https://cloud.test",
		InternalURL:     "http://control-plane:8080",
		AppPort:         3000,
		AdminToken:      "admintok",
		Secret:          "s",
	}
	log := slog.Default()
	a := auth.New(cfg, st, log)
	prov := provision.New(cfg, st, nil, log)
	return &fixture{srv: New(cfg, st, a, prov, log), st: st, auth: a, cfg: cfg}
}

// login creates a user via the real magic-link flow and returns a session cookie.
func (f *fixture) login(t *testing.T, email string) (*http.Cookie, *store.User) {
	t.Helper()
	ctx := context.Background()
	u, err := f.st.UpsertUserByEmail(ctx, email)
	if err != nil {
		t.Fatal(err)
	}
	_ = u
	// Drive the real magic-link verify path with a token we plant ourselves
	// (dev mode logs the link instead of returning it).
	tok := "testtoken-" + email
	if err := f.st.CreateLoginToken(ctx, auth.HashToken(tok), email, time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	session, user, err := f.auth.Verify(ctx, tok)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Cookie{Name: auth.SessionCookie, Value: session}, user
}

func (f *fixture) addInstance(t *testing.T, userID, slug, state string) *store.Instance {
	t.Helper()
	ctx := context.Background()
	n := &store.Node{Name: "n-" + slug, DockerHost: "unix:///dev/null", CPUs: 8, MemoryGB: 16, Healthy: true}
	if err := f.st.AddNode(ctx, n); err != nil {
		t.Fatal(err)
	}
	inst := &store.Instance{
		ID: store.NewID(), UserID: userID, NodeID: n.ID, Slug: slug, TierID: "starter",
		State: state, VolumeName: "v", LastActive: time.Now().Add(-time.Hour), CreatedAt: time.Now(),
	}
	if err := f.st.CreateInstance(ctx, inst); err != nil {
		t.Fatal(err)
	}
	return inst
}

func authzRequest(host string, cookie *http.Cookie) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/authz", nil)
	r.Header.Set("X-Forwarded-Host", host)
	r.Header.Set("X-Forwarded-Uri", "/some/page")
	if cookie != nil {
		r.AddCookie(cookie)
	}
	return r
}

func TestAuthzAllowsOwnerOfRunningInstance(t *testing.T) {
	f := setup(t)
	cookie, user := f.login(t, "owner@example.com")
	inst := f.addInstance(t, user.ID, "t-abc", store.StateRunning)

	w := httptest.NewRecorder()
	f.srv.Handler().ServeHTTP(w, authzRequest("t-abc.app.test", cookie))
	if w.Code != http.StatusOK {
		t.Fatalf("owner should pass forward-auth, got %d: %s", w.Code, w.Body)
	}
	// Activity must be recorded so the idle reaper doesn't suspend live instances.
	got, err := f.st.InstanceByID(context.Background(), inst.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.LastActive.After(inst.LastActive) {
		t.Error("authz should touch last_active")
	}
}

func TestAuthzRedirectsAnonymousToLogin(t *testing.T) {
	f := setup(t)
	_, user := f.login(t, "owner@example.com")
	f.addInstance(t, user.ID, "t-abc", store.StateRunning)

	w := httptest.NewRecorder()
	f.srv.Handler().ServeHTTP(w, authzRequest("t-abc.app.test", nil))
	if w.Code != http.StatusFound {
		t.Fatalf("anonymous should be redirected, got %d", w.Code)
	}
	loc, _ := url.Parse(w.Header().Get("Location"))
	if !strings.HasPrefix(loc.String(), "https://cloud.test/") {
		t.Errorf("redirect should target control plane, got %s", loc)
	}
}

func TestAuthzDeniesNonOwner(t *testing.T) {
	f := setup(t)
	_, owner := f.login(t, "owner@example.com")
	f.addInstance(t, owner.ID, "t-abc", store.StateRunning)
	intruderCookie, _ := f.login(t, "intruder@example.com")

	w := httptest.NewRecorder()
	f.srv.Handler().ServeHTTP(w, authzRequest("t-abc.app.test", intruderCookie))
	if w.Code != http.StatusNotFound {
		t.Fatalf("non-owner must be denied with 404, got %d", w.Code)
	}
}

func TestAuthzRejectsForeignAndNestedHosts(t *testing.T) {
	f := setup(t)
	cookie, user := f.login(t, "owner@example.com")
	f.addInstance(t, user.ID, "t-abc", store.StateRunning)

	for _, host := range []string{"evil.com", "app.test", "t-abc.evil.com", "x.t-abc.app.test"} {
		w := httptest.NewRecorder()
		f.srv.Handler().ServeHTTP(w, authzRequest(host, cookie))
		if w.Code != http.StatusNotFound {
			t.Errorf("host %q: want 404, got %d", host, w.Code)
		}
	}
}

func TestCreateInstanceRejectsUnknownTierAndDuplicates(t *testing.T) {
	f := setup(t)
	cookie, user := f.login(t, "u@example.com")

	post := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/api/instances", strings.NewReader(body))
		r.AddCookie(cookie)
		w := httptest.NewRecorder()
		f.srv.Handler().ServeHTTP(w, r)
		return w
	}
	if w := post(`{"tier_id":"nope"}`); w.Code != http.StatusBadRequest {
		t.Errorf("unknown tier: want 400, got %d", w.Code)
	}
	f.addInstance(t, user.ID, "t-abc", store.StateRunning)
	if w := post(`{"tier_id":"starter"}`); w.Code != http.StatusConflict {
		t.Errorf("duplicate instance: want 409, got %d", w.Code)
	}
}

func TestInstanceAPIDeniesOtherUsersInstance(t *testing.T) {
	f := setup(t)
	_, owner := f.login(t, "owner@example.com")
	inst := f.addInstance(t, owner.ID, "t-abc", store.StateRunning)
	intruderCookie, _ := f.login(t, "intruder@example.com")

	r := httptest.NewRequest(http.MethodPost, "/api/instances/"+inst.ID+"/suspend", nil)
	r.AddCookie(intruderCookie)
	w := httptest.NewRecorder()
	f.srv.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusNotFound {
		t.Fatalf("intruder must get 404, got %d", w.Code)
	}
}

func TestAdminAPIRequiresToken(t *testing.T) {
	f := setup(t)
	r := httptest.NewRequest(http.MethodGet, "/api/admin/nodes", nil)
	w := httptest.NewRecorder()
	f.srv.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("missing token: want 403, got %d", w.Code)
	}

	r = httptest.NewRequest(http.MethodGet, "/api/admin/nodes", nil)
	r.Header.Set("Authorization", "Bearer admintok")
	w = httptest.NewRecorder()
	f.srv.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("valid token: want 200, got %d", w.Code)
	}
}

func TestAddNodeValidation(t *testing.T) {
	f := setup(t)
	r := httptest.NewRequest(http.MethodPost, "/api/admin/nodes",
		strings.NewReader(`{"name":"w1","docker_host":"tcp://10.0.0.5:2376","cpus":8,"memory_gb":16}`))
	r.Header.Set("Authorization", "Bearer admintok")
	w := httptest.NewRecorder()
	f.srv.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusCreated {
		t.Fatalf("want 201, got %d: %s", w.Code, w.Body)
	}
	var n store.Node
	if err := json.Unmarshal(w.Body.Bytes(), &n); err != nil {
		t.Fatal(err)
	}
	if n.ID == "" || !n.Healthy {
		t.Errorf("node should be created healthy with an ID: %+v", n)
	}

	r = httptest.NewRequest(http.MethodPost, "/api/admin/nodes", strings.NewReader(`{"name":"w2"}`))
	r.Header.Set("Authorization", "Bearer admintok")
	w = httptest.NewRecorder()
	f.srv.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("incomplete node: want 400, got %d", w.Code)
	}
}
