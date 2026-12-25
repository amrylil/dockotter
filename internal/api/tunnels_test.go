package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/modules/domains"
	"github.com/amrylil/dockpilot/internal/modules/projects"
	"github.com/amrylil/dockpilot/internal/modules/targets"
)

const (
	tunnelPanel = "00000000-0000-4000-8000-000000000000"
	tunnelA     = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	tunnelB     = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	tunnelC     = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
)

var (
	zonePanel = strings.Repeat("0", 32)
	zoneOther = strings.Repeat("e", 32)
)

type cfRecord struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Content string `json:"content"`
}

// fakeCloudflare keeps the rules of several tunnels and the records of several zones.
type fakeCloudflare struct {
	mu      sync.Mutex
	tunnels map[string][]map[string]any
	status  map[string]string
	zones   map[string][]cfRecord
	broken  string // requests whose path contains this fail
	nextID  int
}

func (f *fakeCloudflare) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	reply := func(status int, result any) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"success": status < 400, "result": result})
	}
	if f.broken != "" && strings.Contains(r.URL.Path, f.broken) {
		reply(500, nil)
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	switch parts[0] {
	case "accounts": // accounts/{id}/cfd_tunnel/{id}[/configurations]
		id := parts[3]
		rules, ok := f.tunnels[id]
		switch {
		case !ok:
			reply(404, nil)
		case len(parts) == 4:
			reply(200, map[string]any{"name": "tunnel-" + id[:1], "status": f.status[id]})
		case r.Method == http.MethodPut:
			var body struct {
				Config struct {
					Ingress []map[string]any `json:"ingress"`
				} `json:"config"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.tunnels[id] = body.Config.Ingress
			reply(200, nil)
		default:
			reply(200, map[string]any{"config": map[string]any{"ingress": rules}})
		}
	case "zones": // zones/{id}/dns_records[/{id}]
		zone := parts[1]
		records, ok := f.zones[zone]
		if !ok {
			reply(404, nil)
			return
		}
		var body cfRecord
		_ = json.NewDecoder(r.Body).Decode(&body)
		pos := -1
		if len(parts) == 4 {
			pos = slices.IndexFunc(records, func(rec cfRecord) bool { return rec.ID == parts[3] })
			if pos < 0 {
				reply(404, nil)
				return
			}
		}
		switch r.Method {
		case http.MethodGet:
			found := []cfRecord{}
			for _, rec := range records {
				if rec.Name == r.URL.Query().Get("name") {
					found = append(found, rec)
				}
			}
			reply(200, found)
		case http.MethodPost:
			f.nextID++
			body.ID = fmt.Sprintf("dns-%d", f.nextID)
			f.zones[zone] = append(records, body)
			reply(200, body)
		case http.MethodPut:
			body.ID = parts[3]
			records[pos] = body
			reply(200, body)
		case http.MethodDelete:
			f.zones[zone] = slices.Delete(records, pos, pos+1)
			reply(200, nil)
		}
	}
}

// state renders everything set up on Cloudflare, such as "aaaa:app.x->http://1 | zone0:app.x->aaaa".
func (f *fakeCloudflare) state() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for id, rules := range f.tunnels {
		for _, rule := range rules {
			if host, _ := rule["hostname"].(string); host != "" {
				out = append(out, fmt.Sprintf("%s:%s->%s", id[:4], host, rule["service"]))
			}
		}
	}
	for zone, records := range f.zones {
		for _, rec := range records {
			out = append(out, fmt.Sprintf("zone%s:%s->%s", zone[:1], rec.Name, strings.Split(rec.Content, "-")[0][:4]))
		}
	}
	slices.Sort(out)
	return strings.Join(out, " | ")
}

func (f *fakeCloudflare) breakPath(path string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.broken = path
}

type tunnelEnv struct {
	*testEnv
	t       *testing.T
	cf      *fakeCloudflare
	cookie  *http.Cookie
	project int64
	targets map[string]int64
}

func (e *tunnelEnv) call(method, path string, body any, wantStatus int, out any) string {
	e.t.Helper()
	rec := e.doRequest(e.t, method, path, body, e.cookie)
	if rec.Code != wantStatus {
		e.t.Fatalf("%s %s = %d %s, want %d", method, path, rec.Code, rec.Body.String(), wantStatus)
	}
	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			e.t.Fatalf("decode %s: %v", rec.Body.String(), err)
		}
	}
	return rec.Body.String()
}

func (e *tunnelEnv) target(name string, body map[string]any, wantStatus int) string {
	e.t.Helper()
	return e.call("PUT", fmt.Sprintf("/api/targets/%d", e.targets[name]), body, wantStatus, nil)
}

type domainReply struct {
	Domain    domains.Response `json:"domain"`
	SyncError string           `json:"sync_error"`
}

// attach adds host to a target, or to the panel's own tunnel if target is empty.
func (e *tunnelEnv) attach(host, target string) domainReply {
	e.t.Helper()
	var reply domainReply
	e.call("POST", "/api/domains", e.domain(host, target), 201, &reply)
	return reply
}

func (e *tunnelEnv) domain(host, target string) map[string]any {
	return map[string]any{"project_id": e.project, "target_id": e.targets[target], "hostname": host, "provider": "cloudflare", "target_url": "http://127.0.0.1:3000"}
}

func (e *tunnelEnv) sync(id int64) domainReply {
	e.t.Helper()
	var reply domainReply
	e.call("POST", fmt.Sprintf("/api/domains/%d/sync", id), nil, 200, &reply)
	return reply
}

func (e *tunnelEnv) expect(want ...string) {
	e.t.Helper()
	slices.Sort(want)
	if got := e.cf.state(); got != strings.Join(want, " | ") {
		e.t.Fatalf("Cloudflare holds\n  %s\nwant\n  %s", got, strings.Join(want, " | "))
	}
}

// newTunnelEnv has a project whose primary target is on the panel, and targets A and B on their own servers.
func newTunnelEnv(t *testing.T) *tunnelEnv {
	t.Helper()
	env := setupTestEnv(t)
	e := &tunnelEnv{testEnv: env, t: t, cookie: env.loginAsAdmin(t), targets: map[string]int64{}, cf: &fakeCloudflare{
		tunnels: map[string][]map[string]any{tunnelPanel: nil, tunnelA: nil, tunnelB: nil, tunnelC: nil},
		status:  map[string]string{tunnelPanel: "healthy", tunnelA: "healthy", tunnelB: "inactive"},
		zones:   map[string][]cfRecord{zonePanel: nil, zoneOther: nil},
	}}
	srv := httptest.NewServer(e.cf)
	t.Cleanup(srv.Close)
	e.call("PUT", "/api/domains/providers/cloudflare", map[string]any{
		"enabled": true, "api_token": "tok", "account_id": "acc", "tunnel_id": tunnelPanel, "zone_id": zonePanel, "api_base_url": srv.URL,
	}, 200, nil)
	var proj struct {
		Project projects.Response `json:"project"`
	}
	e.call("POST", "/api/projects", map[string]any{"name": "App", "slug": "app", "deploy_mode": "pull", "work_dir": filepath.Join(env.allowedBase, "app")}, 201, &proj)
	e.project = proj.Project.ID
	list, err := db.ListTargets(t.Context(), env.db, e.project)
	if err != nil {
		t.Fatal(err)
	}
	e.targets["primary"] = list[0].ID
	for _, name := range []string{"A", "B"} {
		node, err := db.CreateNode(t.Context(), env.db, "node-"+name, "hash-"+name, "")
		if err != nil {
			t.Fatal(err)
		}
		var made struct {
			Target targets.Response `json:"target"`
		}
		e.call("POST", fmt.Sprintf("/api/projects/%d/targets", e.project), map[string]any{"name": name, "node_id": node.ID}, 201, &made)
		e.targets[name] = made.Target.ID
	}
	return e
}

func TestDomainsUseTheTunnelOfTheirTarget(t *testing.T) {
	e := newTunnelEnv(t)
	e.target("A", map[string]any{"tunnel_id": strings.ToUpper(tunnelA)}, 200)

	a := e.attach("a.example.com", "A")
	if a.SyncError != "" || a.Domain.Status != "active" || a.Domain.TargetName != "A" {
		t.Fatalf("domain on A = %+v", a)
	}
	e.attach("staging.example.com", "primary") // on the panel's server, so its tunnel works
	e.attach("other.example.com", "")
	panelRules := []string{
		"0000:staging.example.com->http://127.0.0.1:3000", "zone0:staging.example.com->0000",
		"0000:other.example.com->http://127.0.0.1:3000", "zone0:other.example.com->0000",
	}
	e.expect(append(panelRules, "aaaa:a.example.com->http://127.0.0.1:3000", "zone0:a.example.com->aaaa")...)
	if preview := e.call("GET", fmt.Sprintf("/api/domains/%d/preview", a.Domain.ID), nil, 200, nil); !strings.Contains(preview, tunnelA) {
		t.Errorf("preview does not show the target's tunnel: %s", preview)
	}

	// The panel's tunnel would send B's visitors to the panel's server.
	b := e.attach("b.example.com", "B")
	if !strings.Contains(b.SyncError, "target B has no Cloudflare tunnel") || b.Domain.Status != "error" {
		t.Fatalf("domain on a server without a tunnel = %+v", b)
	}
	e.call("DELETE", fmt.Sprintf("/api/domains/%d", b.Domain.ID), nil, 200, nil)

	// A new tunnel and zone take effect on the next sync, which cleans up the old ones.
	e.target("A", map[string]any{"tunnel_id": tunnelC, "zone_id": zoneOther}, 200)
	if d, err := db.GetDomainByID(t.Context(), e.db, a.Domain.ID); err != nil || d.Status != "pending" {
		t.Fatalf("domain after its tunnel changed = %+v, %v; want pending", d, err)
	}
	e.cf.breakPath(tunnelA)
	if got := e.sync(a.Domain.ID); !strings.Contains(got.SyncError, "previous tunnel") || got.Domain.Status != "error" {
		t.Fatalf("sync that cannot clean up = %+v", got)
	}
	e.cf.breakPath("")
	if got := e.sync(a.Domain.ID); got.SyncError != "" {
		t.Fatalf("second sync: %s", got.SyncError)
	}
	moved := append(slices.Clone(panelRules), "cccc:a.example.com->http://127.0.0.1:3000", "zonee:a.example.com->cccc")
	e.expect(moved...)

	// Renaming the target leaves its domains alone.
	e.target("A", map[string]any{"name": "Pemda A"}, 200)
	if d, err := db.GetDomainByID(t.Context(), e.db, a.Domain.ID); err != nil || d.Status != "active" {
		t.Fatalf("domain after a rename = %+v, %v; want active", d, err)
	}
	targetURL := fmt.Sprintf("/api/targets/%d", e.targets["A"])
	if msg := e.call("DELETE", targetURL, nil, 409, nil); !strings.Contains(msg, "still has domains") {
		t.Errorf("deleting a target with domains = %s", msg)
	}

	// Moving a domain to another server, then deleting it.
	domainURL := fmt.Sprintf("/api/domains/%d", a.Domain.ID)
	e.call("PUT", domainURL, e.domain("a.example.com", "primary"), 200, nil)
	e.expect(append(slices.Clone(panelRules), "0000:a.example.com->http://127.0.0.1:3000", "zone0:a.example.com->0000")...)
	e.call("PUT", domainURL, e.domain("renamed.example.com", "A"), 200, nil)
	e.expect(append(slices.Clone(panelRules), "cccc:renamed.example.com->http://127.0.0.1:3000", "zonee:renamed.example.com->cccc")...)
	e.call("DELETE", domainURL, nil, 200, nil)
	e.expect(panelRules...)
	e.call("DELETE", targetURL, nil, 200, nil)
}

func TestTunnelBelongsToOneServer(t *testing.T) {
	e := newTunnelEnv(t)
	e.target("A", map[string]any{"tunnel_id": "tun-1"}, 400)
	e.target("A", map[string]any{"zone_id": "example.com"}, 400)
	if msg := e.target("A", map[string]any{"tunnel_id": tunnelPanel}, 409); !strings.Contains(msg, "panel's own tunnel") {
		t.Errorf("using the panel's tunnel elsewhere = %s", msg)
	}
	e.target("A", map[string]any{"tunnel_id": tunnelA}, 200)
	if msg := e.target("B", map[string]any{"tunnel_id": tunnelA}, 409); !strings.Contains(msg, "used by target A") {
		t.Errorf("sharing a tunnel between servers = %s", msg)
	}
	if msg := e.call("PUT", "/api/domains/providers/cloudflare", map[string]any{"enabled": true, "account_id": "acc", "tunnel_id": strings.ToUpper(tunnelA), "zone_id": zonePanel}, 409, nil); !strings.Contains(msg, "used by target A") {
		t.Errorf("giving the panel a target's tunnel = %s", msg)
	}
	// Another project on the same server shares its tunnel.
	var other struct {
		Project projects.Response `json:"project"`
	}
	a, err := db.GetTargetByID(t.Context(), e.db, e.targets["A"])
	if err != nil {
		t.Fatal(err)
	}
	e.call("POST", "/api/projects", map[string]any{"name": "Two", "slug": "two", "deploy_mode": "pull", "work_dir": filepath.Join(e.allowedBase, "two"), "node_id": a.NodeID}, 201, &other)
	two, err := db.ListTargets(t.Context(), e.db, other.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	e.targets["two"] = two[0].ID
	e.target("two", map[string]any{"tunnel_id": tunnelA}, 200)

	bad := e.domain("x.example.com", "two")
	e.call("POST", "/api/domains", bad, 400, nil) // another project's target
	nginx := e.domain("x.example.com", "A")
	nginx["provider"] = "nginx"
	e.call("POST", "/api/domains", nginx, 400, nil)

	// The tunnel stays behind when a target moves to another server.
	attached := e.attach("a.example.com", "A")
	b, err := db.GetTargetByID(t.Context(), e.db, e.targets["B"])
	if err != nil {
		t.Fatal(err)
	}
	if body := e.target("A", map[string]any{"node_id": b.NodeID, "compose_name": "app-2", "work_dir": filepath.Join(e.allowedBase, "app-2")}, 200); !strings.Contains(body, `"tunnel_id":""`) {
		t.Errorf("target kept its tunnel on another server: %s", body)
	}
	if got := e.sync(attached.Domain.ID); !strings.Contains(got.SyncError, "no Cloudflare tunnel") {
		t.Errorf("sync after the move = %+v", got)
	}
	e.expect("aaaa:a.example.com->http://127.0.0.1:3000", "zone0:a.example.com->aaaa")
	e.call("PUT", fmt.Sprintf("/api/projects/%d", other.Project.ID), map[string]any{"name": "Two", "slug": "two", "deploy_mode": "pull", "work_dir": filepath.Join(e.allowedBase, "two"), "node_id": 1}, 200, nil)
	if moved, err := db.GetTargetByID(t.Context(), e.db, two[0].ID); err != nil || moved.TunnelID != "" {
		t.Errorf("primary target after its project moved = %+v, %v; want no tunnel", moved, err)
	}

	// Deleting the project removes its rules from the tunnel they are on.
	e.call("DELETE", fmt.Sprintf("/api/projects/%d", e.project), nil, 200, nil)
	e.expect()
}

func TestTargetTunnelCheck(t *testing.T) {
	e := newTunnelEnv(t)
	e.target("A", map[string]any{"tunnel_id": tunnelA}, 200)
	check := func(name string, wantOK bool, want string) {
		t.Helper()
		var got struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}
		e.call("POST", fmt.Sprintf("/api/targets/%d/tunnel/test", e.targets[name]), nil, 200, &got)
		if got.OK != wantOK || !strings.Contains(got.Message, want) {
			t.Errorf("tunnel check of %s = %+v, want ok=%v with %q", name, got, wantOK, want)
		}
	}
	check("A", true, "is healthy")
	check("primary", true, "is healthy")
	check("B", false, "no Cloudflare tunnel")
	e.target("B", map[string]any{"tunnel_id": tunnelB}, 200)
	check("B", false, "cloudflared is not connected")
	e.target("A", map[string]any{"zone_id": strings.Repeat("f", 32)}, 200)
	check("A", false, "read dns zone")
	if rec := e.doRequest(t, "POST", fmt.Sprintf("/api/targets/%d/tunnel/test", e.targets["A"]), nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("tunnel check without a session = %d, want 401", rec.Code)
	}
}

// A move that stopped halfway leaves the domain in two places; deleting it clears both.
func TestDeleteAfterUnfinishedMove(t *testing.T) {
	e := newTunnelEnv(t)
	e.target("A", map[string]any{"tunnel_id": tunnelA}, 200)
	d := e.attach("a.example.com", "A").Domain
	e.target("A", map[string]any{"tunnel_id": tunnelC, "zone_id": zoneOther}, 200)
	e.cf.breakPath(tunnelA)
	if got := e.sync(d.ID); got.SyncError == "" {
		t.Fatal("sync succeeded although the previous tunnel cannot be changed")
	}
	e.cf.breakPath("")
	e.call("DELETE", fmt.Sprintf("/api/domains/%d", d.ID), nil, 200, nil)
	e.expect()
}

// Domains set up before targets had tunnels have no recorded tunnel, only a DNS record.
func TestEarlierDomainMovesFromThePanelTunnel(t *testing.T) {
	e := newTunnelEnv(t)
	d := e.attach("a.example.com", "").Domain
	if _, err := e.db.Exec(`UPDATE domains SET applied_tunnel_id = '', applied_zone_id = ''`); err != nil {
		t.Fatal(err)
	}
	e.target("A", map[string]any{"tunnel_id": tunnelA}, 200)
	e.call("PUT", fmt.Sprintf("/api/domains/%d", d.ID), e.domain("a.example.com", "A"), 200, nil)
	e.expect("aaaa:a.example.com->http://127.0.0.1:3000", "zone0:a.example.com->aaaa")
}

func TestFailedDomainLeavesForeignRecordAlone(t *testing.T) {
	e := newTunnelEnv(t)
	e.cf.zones[zonePanel] = []cfRecord{{ID: "theirs", Name: "www.example.com", Content: "elsewhere-1.example.net"}}
	e.cf.breakPath("/configurations")
	got := e.attach("www.example.com", "primary")
	if got.SyncError == "" {
		t.Fatal("sync succeeded although the tunnel cannot be changed")
	}
	e.cf.breakPath("")
	e.call("DELETE", fmt.Sprintf("/api/domains/%d", got.Domain.ID), nil, 200, nil)
	e.expect("zone0:www.example.com->else")
}

// A tunnel's rules are written back whole, so parallel syncs must not drop each other's.
func TestParallelSyncsKeepEveryRule(t *testing.T) {
	e := newTunnelEnv(t)
	e.target("A", map[string]any{"tunnel_id": tunnelA}, 200)
	var want []string
	var wg sync.WaitGroup
	for i := range 8 {
		host := fmt.Sprintf("app%d.example.com", i)
		want = append(want, "aaaa:"+host+"->http://127.0.0.1:3000", "zone0:"+host+"->aaaa")
		wg.Add(1)
		go func() {
			defer wg.Done()
			if rec := e.doRequest(t, "POST", "/api/domains", e.domain(host, "A"), e.cookie); rec.Code != 201 {
				t.Errorf("attach %s = %d %s", host, rec.Code, rec.Body.String())
			}
		}()
	}
	wg.Wait()
	e.expect(want...)
}
