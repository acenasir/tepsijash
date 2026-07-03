package httpapi

import (
	"net/http"
	"strconv"

	"github.com/acenasir/tepsijash/control-plane/internal/provision"
	"github.com/acenasir/tepsijash/control-plane/internal/store"
)

// handleTraefikConfig serves Traefik dynamic configuration over its HTTP
// provider (Traefik polls this endpoint every few seconds). Centralising
// routing here — instead of Docker labels — is what makes multi-node work:
// Traefik's label discovery only sees containers on its own host, while the
// control plane knows every instance on every node.
//
// Local instances are addressed by container name on the shared Docker
// network; remote ones by node address + published host port.
func (s *Server) handleTraefikConfig(w http.ResponseWriter, r *http.Request) {
	instances, err := s.st.InstancesByState(r.Context(), store.StateRunning)
	if err != nil {
		s.internalError(w, err)
		return
	}
	routers := map[string]any{}
	services := map[string]any{}
	for _, inst := range instances {
		node, err := s.st.NodeByID(r.Context(), inst.NodeID)
		if err != nil {
			s.log.Error("traefik config: node lookup", "instance", inst.ID, "err", err)
			continue
		}
		var backend string
		if provision.IsRemoteNode(node) {
			if inst.HostPort == 0 {
				continue // still coming up; next poll will pick it up
			}
			addr, err := provision.NodeAddr(node)
			if err != nil {
				s.log.Error("traefik config: node address", "node", node.Name, "err", err)
				continue
			}
			backend = httpURL(addr, inst.HostPort)
		} else {
			backend = httpURL("tepsi-"+inst.ID, s.cfg.AppPort)
		}
		name := "tepsi-" + inst.ID
		routers[name] = map[string]any{
			"rule":        "Host(`" + inst.Slug + "." + s.cfg.BaseDomain + "`)",
			"entryPoints": []string{"websecure"},
			"service":     name,
			"middlewares": []string{"tepsi-auth"},
			// Per-host HTTP-01 certificates: no DNS-provider API needed,
			// which keeps the TLS story portable across DNS hosts. Swap to
			// a wildcard dnsChallenge later if cert volume grows.
			"tls": map[string]any{"certResolver": "le"},
		}
		services[name] = map[string]any{
			"loadBalancer": map[string]any{"servers": []map[string]string{{"url": backend}}},
		}
	}
	writeJSON(w, map[string]any{
		"http": map[string]any{
			"routers":  routers,
			"services": services,
			"middlewares": map[string]any{
				"tepsi-auth": map[string]any{
					"forwardAuth": map[string]any{
						// Traefik reaches us over the internal network —
						// never back through itself via the public URL.
						"address":             s.cfg.InternalURL + "/authz",
						"authResponseHeaders": []string{"X-Tepsi-User"},
					},
				},
			},
		},
	})
}

func httpURL(host string, port int) string {
	return "http://" + host + ":" + strconv.Itoa(port)
}
