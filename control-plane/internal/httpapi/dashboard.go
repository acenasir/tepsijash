package httpapi

import (
	"html/template"
	"net/http"

	"github.com/acenasir/tepsijash/control-plane/internal/store"
)

// The dashboard is intentionally a single server-rendered page with a few
// fetch() calls — no build step, no frontend toolchain to maintain. When the
// product grows a real console, this page's JSON API is already the contract.
var dashboardTmpl = template.Must(template.New("dashboard").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Tepsijash Cloud</title>
<style>
  :root { color-scheme: light dark; font-family: system-ui, sans-serif; }
  body { max-width: 640px; margin: 3rem auto; padding: 0 1rem; line-height: 1.5; }
  h1 { font-size: 1.4rem; }
  .card { border: 1px solid color-mix(in srgb, currentColor 25%, transparent);
          border-radius: 8px; padding: 1rem 1.25rem; margin: 1rem 0; }
  .state { font-weight: 600; text-transform: capitalize; }
  button { padding: .45rem .9rem; border-radius: 6px; border: 1px solid currentColor;
           background: transparent; color: inherit; cursor: pointer; }
  button.primary { background: #2563eb; border-color: #2563eb; color: white; }
  input[type=email] { padding: .45rem; border-radius: 6px; border: 1px solid currentColor;
                      background: transparent; color: inherit; width: 16rem; }
  select { padding: .4rem; }
  .muted { opacity: .7; font-size: .9rem; }
  #msg { min-height: 1.5rem; }
</style>
</head>
<body>
<h1>Tepsijash Cloud</h1>
{{if not .User}}
  <p>Log in with your email — we'll send you a one-time link. Your hosted
  instance is created the moment you pick a plan.</p>
  <form method="post" action="/auth/request-link" id="loginForm" class="card">
    <input type="email" name="email" placeholder="you@example.com" required>
    <button class="primary" type="submit">Send login link</button>
  </form>
{{else}}
  <p class="muted">{{.User.Email}} ·
    <form method="post" action="/auth/logout" style="display:inline">
      <button type="submit">Log out</button>
    </form>
  </p>
  {{if .Instances}}
    {{range .Instances}}
    <div class="card">
      <p><a href="https://{{.Slug}}.{{$.BaseDomain}}">{{.Slug}}.{{$.BaseDomain}}</a>
         — <span class="state">{{.State}}</span> · tier: {{.TierID}}</p>
      <p class="muted">last backup:
        {{if .LastBackup}}{{.LastBackup.Format "2006-01-02 15:04 MST"}}{{else}}never{{end}}</p>
      {{if eq .State "running"}}
        <button onclick="act('{{.ID}}','suspend')">Suspend</button>
        <button onclick="act('{{.ID}}','backup')">Back up now</button>
      {{else if eq .State "suspended"}}
        <button class="primary" onclick="act('{{.ID}}','resume')">Resume</button>
      {{end}}
      <select id="tier-{{.ID}}">
        {{range $.Tiers}}<option value="{{.ID}}">{{.Name}} — {{.CPUs}} CPU / {{.MemoryGB}} GB — ${{.PriceUSDMo}}/mo</option>{{end}}
      </select>
      <button onclick="resize('{{.ID}}')">Change tier</button>
      <button onclick="del('{{.ID}}')">Delete</button>
    </div>
    {{end}}
  {{else}}
    <div class="card">
      <p>Pick a plan and get your own isolated instance in about a minute:</p>
      <select id="newTier">
        {{range .Tiers}}<option value="{{.ID}}">{{.Name}} — {{.CPUs}} CPU / {{.MemoryGB}} GB RAM / {{.DiskGB}} GB disk — ${{.PriceUSDMo}}/mo</option>{{end}}
      </select>
      <button class="primary" onclick="create()">Create my instance</button>
    </div>
  {{end}}
{{end}}
<p id="msg" class="muted"></p>
<script>
async function api(method, path, body) {
  const msg = document.getElementById('msg');
  msg.textContent = 'working…';
  const res = await fetch(path, {method, headers: {'Content-Type': 'application/json'},
                                 body: body ? JSON.stringify(body) : undefined});
  if (!res.ok) {
    const e = await res.json().catch(() => ({error: res.statusText}));
    msg.textContent = e.error || 'request failed';
    return null;
  }
  location.reload();
}
function create()      { api('POST', '/api/instances', {tier_id: document.getElementById('newTier').value}); }
function act(id, verb) { api('POST', '/api/instances/' + id + '/' + verb); }
function resize(id)    { api('POST', '/api/instances/' + id + '/resize', {tier_id: document.getElementById('tier-' + id).value}); }
function del(id) {
  if (confirm('Delete this instance? Data is kept for a grace period, then removed.'))
    api('DELETE', '/api/instances/' + id);
}
const lf = document.getElementById('loginForm');
if (lf) lf.addEventListener('submit', async (e) => {
  e.preventDefault();
  const res = await fetch('/auth/request-link', {method: 'POST', body: new FormData(lf)});
  const out = await res.json().catch(() => ({}));
  document.getElementById('msg').textContent = res.ok ? out.detail : (out.error || 'failed');
});
</script>
</body>
</html>`))

type dashboardData struct {
	User       *store.User
	Instances  []*store.Instance
	Tiers      any
	BaseDomain string
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	data := dashboardData{Tiers: s.cfg.Tiers, BaseDomain: s.cfg.BaseDomain}
	if u := s.auth.UserFromRequest(r); u != nil {
		data.User = u
		instances, err := s.st.InstancesByUser(r.Context(), u.ID)
		if err != nil {
			s.internalError(w, err)
			return
		}
		data.Instances = instances
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := dashboardTmpl.Execute(w, data); err != nil {
		s.log.Error("render dashboard", "err", err)
	}
}
