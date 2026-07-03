// Package httpapi serves three surfaces from one mux:
//
//  1. the user-facing dashboard (login, pick a tier, manage your instance),
//  2. a JSON API the dashboard uses (and a future CLI/billing system can),
//  3. /authz — the Traefik forward-auth endpoint that gates every user
//     instance behind the platform session and ownership check.
package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/acenasir/tepsijash/control-plane/internal/auth"
	"github.com/acenasir/tepsijash/control-plane/internal/config"
	"github.com/acenasir/tepsijash/control-plane/internal/provision"
	"github.com/acenasir/tepsijash/control-plane/internal/store"
)

type Server struct {
	cfg  *config.Config
	st   *store.Store
	auth *auth.Auth
	prov *provision.Provisioner
	log  *slog.Logger
	mux  *http.ServeMux
}

func New(cfg *config.Config, st *store.Store, a *auth.Auth, prov *provision.Provisioner, log *slog.Logger) *Server {
	s := &Server{cfg: cfg, st: st, auth: a, prov: prov, log: log, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) routes() {
	// Pages.
	s.mux.HandleFunc("GET /{$}", s.handleDashboard)
	// Auth.
	s.mux.HandleFunc("POST /auth/request-link", s.handleRequestLink)
	s.mux.HandleFunc("GET /auth/verify", s.handleVerify)
	s.mux.HandleFunc("POST /auth/logout", s.handleLogout)
	// Traefik integration: forward-auth gate + dynamic routing config.
	s.mux.HandleFunc("GET /authz", s.handleAuthz)
	s.mux.HandleFunc("GET /traefik/config", s.handleTraefikConfig)
	// Health for load balancers / uptime checks.
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	// User API.
	s.mux.HandleFunc("GET /api/tiers", s.handleTiers)
	s.mux.HandleFunc("GET /api/instances", s.withUser(s.handleListInstances))
	s.mux.HandleFunc("POST /api/instances", s.withUser(s.handleCreateInstance))
	s.mux.HandleFunc("POST /api/instances/{id}/suspend", s.withInstance(s.handleSuspend))
	s.mux.HandleFunc("POST /api/instances/{id}/resume", s.withInstance(s.handleResume))
	s.mux.HandleFunc("POST /api/instances/{id}/resize", s.withInstance(s.handleResize))
	s.mux.HandleFunc("POST /api/instances/{id}/backup", s.withInstance(s.handleBackup))
	s.mux.HandleFunc("DELETE /api/instances/{id}", s.withInstance(s.handleDelete))
	// Admin API (node management, disaster recovery).
	s.mux.HandleFunc("GET /api/admin/nodes", s.withAdmin(s.handleListNodes))
	s.mux.HandleFunc("POST /api/admin/nodes", s.withAdmin(s.handleAddNode))
	s.mux.HandleFunc("POST /api/admin/instances/{id}/recover", s.withAdmin(s.handleRecover))
}

// ---- middleware ----

type userHandler func(w http.ResponseWriter, r *http.Request, u *store.User)

func (s *Server) withUser(h userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := s.auth.UserFromRequest(r)
		if u == nil {
			jsonError(w, http.StatusUnauthorized, "not logged in")
			return
		}
		h(w, r, u)
	}
}

type instanceHandler func(w http.ResponseWriter, r *http.Request, u *store.User, inst *store.Instance)

// withInstance authenticates and enforces ownership of the {id} instance.
func (s *Server) withInstance(h instanceHandler) http.HandlerFunc {
	return s.withUser(func(w http.ResponseWriter, r *http.Request, u *store.User) {
		inst, err := s.st.InstanceByID(r.Context(), r.PathValue("id"))
		if errors.Is(err, store.ErrNotFound) || (err == nil && inst.UserID != u.ID) {
			jsonError(w, http.StatusNotFound, "instance not found")
			return
		}
		if err != nil {
			s.internalError(w, err)
			return
		}
		h(w, r, u, inst)
	})
}

func (s *Server) withAdmin(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if s.cfg.AdminToken == "" || token != s.cfg.AdminToken {
			jsonError(w, http.StatusForbidden, "admin token required")
			return
		}
		h(w, r)
	}
}

// ---- auth handlers ----

func (s *Server) handleRequestLink(w http.ResponseWriter, r *http.Request) {
	email := r.FormValue("email")
	if err := s.auth.RequestLink(r.Context(), email); err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, map[string]string{"status": "sent", "detail": "check your inbox for a login link"})
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	session, _, err := s.auth.Verify(r.Context(), r.URL.Query().Get("token"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.auth.SetSessionCookie(w, session, s.isSecure(r))
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.auth.Logout(r)
	s.auth.ClearSessionCookie(w)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// isSecure reports whether the request arrived over HTTPS (directly or via
// the proxy) so the session cookie can carry the Secure flag in production.
func (s *Server) isSecure(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

// ---- forward-auth ----

// handleAuthz is called by Traefik for every request to every instance.
// 200 lets the request through; anything else blocks it. We check that the
// caller has a valid session, owns the instance behind the requested host,
// and that the instance is running — and we record activity for the idle
// reaper as a side effect.
func (s *Server) handleAuthz(w http.ResponseWriter, r *http.Request) {
	host := r.Header.Get("X-Forwarded-Host")
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	slug, ok := strings.CutSuffix(host, "."+s.cfg.BaseDomain)
	if !ok || slug == "" || strings.Contains(slug, ".") {
		http.Error(w, "unknown host", http.StatusNotFound)
		return
	}
	u := s.auth.UserFromRequest(r)
	if u == nil {
		// Send the browser to the dashboard to log in; API callers get 401.
		originalURL := "https://" + host + r.Header.Get("X-Forwarded-Uri")
		http.Redirect(w, r, s.cfg.ControlPlaneURL+"/?next="+url.QueryEscape(originalURL), http.StatusFound)
		return
	}
	inst, err := s.st.InstanceBySlug(r.Context(), slug)
	if errors.Is(err, store.ErrNotFound) || (err == nil && inst.UserID != u.ID) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	if inst.State != store.StateRunning {
		// Suspended/provisioning: bounce to the dashboard, which shows state
		// and offers resume.
		http.Redirect(w, r, s.cfg.ControlPlaneURL+"/", http.StatusFound)
		return
	}
	// Throttled activity touch: at most one write per minute per instance.
	if time.Since(inst.LastActive) > time.Minute {
		if err := s.st.TouchInstance(r.Context(), inst.ID); err != nil {
			s.log.Error("touch instance", "instance", inst.ID, "err", err)
		}
	}
	w.Header().Set("X-Tepsi-User", u.ID)
	w.WriteHeader(http.StatusOK)
}

// ---- user API ----

func (s *Server) handleTiers(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, s.cfg.Tiers)
}

type instanceView struct {
	ID         string     `json:"id"`
	Slug       string     `json:"slug"`
	URL        string     `json:"url"`
	TierID     string     `json:"tier_id"`
	State      string     `json:"state"`
	LastActive time.Time  `json:"last_active"`
	LastBackup *time.Time `json:"last_backup,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

func (s *Server) view(i *store.Instance) instanceView {
	return instanceView{
		ID:         i.ID,
		Slug:       i.Slug,
		URL:        fmt.Sprintf("https://%s.%s", i.Slug, s.cfg.BaseDomain),
		TierID:     i.TierID,
		State:      i.State,
		LastActive: i.LastActive,
		LastBackup: i.LastBackup,
		CreatedAt:  i.CreatedAt,
	}
}

func (s *Server) handleListInstances(w http.ResponseWriter, r *http.Request, u *store.User) {
	instances, err := s.st.InstancesByUser(r.Context(), u.ID)
	if err != nil {
		s.internalError(w, err)
		return
	}
	views := []instanceView{}
	for _, i := range instances {
		views = append(views, s.view(i))
	}
	writeJSON(w, views)
}

func (s *Server) handleCreateInstance(w http.ResponseWriter, r *http.Request, u *store.User) {
	var req struct {
		TierID string `json:"tier_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	tier := s.cfg.TierByID(req.TierID)
	if tier == nil {
		jsonError(w, http.StatusBadRequest, "unknown tier")
		return
	}
	// MVP policy: one instance per user. Lifting this is a product decision
	// (and a billing one), not a technical constraint.
	existing, err := s.st.InstancesByUser(r.Context(), u.ID)
	if err != nil {
		s.internalError(w, err)
		return
	}
	if len(existing) > 0 {
		jsonError(w, http.StatusConflict, "you already have an instance")
		return
	}
	inst, err := s.prov.Create(r.Context(), u.ID, tier)
	if err != nil {
		if inst == nil {
			jsonError(w, http.StatusServiceUnavailable, err.Error())
			return
		}
		// Instance row exists in state=error; surface it so the UI can show
		// the failed instance and offer delete/retry.
		s.log.Error("create instance", "user", u.ID, "err", err)
		w.WriteHeader(http.StatusAccepted)
		writeJSON(w, s.view(inst))
		return
	}
	w.WriteHeader(http.StatusCreated)
	writeJSON(w, s.view(inst))
}

func (s *Server) handleSuspend(w http.ResponseWriter, r *http.Request, _ *store.User, inst *store.Instance) {
	if inst.State != store.StateRunning {
		jsonError(w, http.StatusConflict, "instance is not running")
		return
	}
	if err := s.prov.Suspend(r.Context(), inst); err != nil {
		s.internalError(w, err)
		return
	}
	inst.State = store.StateSuspended
	writeJSON(w, s.view(inst))
}

func (s *Server) handleResume(w http.ResponseWriter, r *http.Request, _ *store.User, inst *store.Instance) {
	if inst.State != store.StateSuspended {
		jsonError(w, http.StatusConflict, "instance is not suspended")
		return
	}
	if err := s.prov.Resume(r.Context(), inst); err != nil {
		s.internalError(w, err)
		return
	}
	inst.State = store.StateRunning
	writeJSON(w, s.view(inst))
}

func (s *Server) handleResize(w http.ResponseWriter, r *http.Request, _ *store.User, inst *store.Instance) {
	var req struct {
		TierID string `json:"tier_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	tier := s.cfg.TierByID(req.TierID)
	if tier == nil {
		jsonError(w, http.StatusBadRequest, "unknown tier")
		return
	}
	if err := s.prov.Resize(r.Context(), inst, tier); err != nil {
		s.internalError(w, err)
		return
	}
	inst.TierID = tier.ID
	writeJSON(w, s.view(inst))
}

func (s *Server) handleBackup(w http.ResponseWriter, r *http.Request, _ *store.User, inst *store.Instance) {
	if err := s.prov.Backup(r.Context(), inst); err != nil {
		s.internalError(w, err)
		return
	}
	now := time.Now().UTC()
	inst.LastBackup = &now
	writeJSON(w, s.view(inst))
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request, _ *store.User, inst *store.Instance) {
	if inst.State == store.StateDeleted || inst.State == store.StateDeleting {
		jsonError(w, http.StatusConflict, "instance is already deleted")
		return
	}
	if err := s.prov.Delete(r.Context(), inst); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, map[string]string{
		"status": "deleted",
		"detail": fmt.Sprintf("data retained for %s; contact support to restore", s.cfg.DeleteGracePeriod),
	})
}

// ---- admin API ----

func (s *Server) handleListNodes(w http.ResponseWriter, r *http.Request) {
	nodes, err := s.st.Nodes(r.Context())
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, nodes)
}

func (s *Server) handleAddNode(w http.ResponseWriter, r *http.Request) {
	var n store.Node
	if err := json.NewDecoder(r.Body).Decode(&struct {
		Name       *string  `json:"name"`
		DockerHost *string  `json:"docker_host"`
		CPUs       *float64 `json:"cpus"`
		MemoryGB   *float64 `json:"memory_gb"`
	}{&n.Name, &n.DockerHost, &n.CPUs, &n.MemoryGB}); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if n.Name == "" || n.DockerHost == "" || n.CPUs <= 0 || n.MemoryGB <= 0 {
		jsonError(w, http.StatusBadRequest, "name, docker_host, cpus, memory_gb are required")
		return
	}
	n.Healthy = true
	if err := s.st.AddNode(r.Context(), &n); err != nil {
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
	writeJSON(w, n)
}

// handleRecover re-provisions an instance from backup onto the node named in
// the body — the operator's one-call disaster recovery for a dead node.
func (s *Server) handleRecover(w http.ResponseWriter, r *http.Request) {
	var req struct {
		NodeID string `json:"node_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	inst, err := s.st.InstanceByID(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		jsonError(w, http.StatusNotFound, "instance not found")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	node, err := s.st.NodeByID(r.Context(), req.NodeID)
	if errors.Is(err, store.ErrNotFound) {
		jsonError(w, http.StatusNotFound, "node not found")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	if err := s.prov.Recover(r.Context(), inst, node); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, s.view(inst))
}

// ---- helpers ----

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func jsonError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func (s *Server) internalError(w http.ResponseWriter, err error) {
	s.log.Error("internal error", "err", err)
	jsonError(w, http.StatusInternalServerError, "internal error")
}
