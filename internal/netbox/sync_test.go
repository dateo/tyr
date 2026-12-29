package netbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dateo/tyr/internal/accept"
	"github.com/dateo/tyr/internal/collector"
	"github.com/dateo/tyr/internal/collector/all"
	"github.com/dateo/tyr/internal/fixture"
	"github.com/dateo/tyr/internal/model"
)

// fakeNetBox is an in-memory NetBox: list endpoints with equality filters,
// create, change, delete. Related objects are returned nested ({id, name,
// slug}), choice fields as {value}, like NetBox does.
type fakeNetBox struct {
	mu      sync.Mutex
	version string
	objs    map[string]map[int]obj // endpoint -> id -> object
	next    int
	writes  []string
	token   string
}

func newFake(version string) *fakeNetBox {
	return &fakeNetBox{version: version, objs: map[string]map[int]obj{}, next: 100, token: "secret"}
}

var related = map[string]string{"manufacturer": "dcim/manufacturers", "device_type": "dcim/device-types",
	"role": "", "site": "dcim/sites", "tenant": "tenancy/tenants", "device": "dcim/devices",
	"primary_mac_address": "dcim/mac-addresses", "oob_ip": "ipam/ip-addresses",
	"module_bay": "dcim/module-bays", "module_type": "dcim/module-types", "profile": "dcim/module-type-profiles", "module": "dcim/modules",
	"installed_device": "dcim/devices", "lag": "dcim/interfaces", "parent": "dcim/interfaces", "vrf": "ipam/vrfs"}

func (f *fakeNetBox) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Token "+f.token {
		http.Error(w, `{"detail":"Invalid token"}`, http.StatusForbidden)
		return
	}
	p := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/"), "/")
	if p == "status" {
		json.NewEncoder(w).Encode(obj{"netbox-version": f.version})
		return
	}
	parts := strings.Split(p, "/")
	ep := parts[0] + "/" + parts[1]
	if f.objs[ep] == nil {
		f.objs[ep] = map[int]obj{}
	}
	oid := 0
	if len(parts) > 2 {
		oid, _ = strconv.Atoi(parts[2])
	}
	switch r.Method {
	case http.MethodGet:
		var res []any
		for i := 0; i < f.next+1; i++ { // id order
			o, ok := f.objs[ep][i]
			if !ok || !f.match(o, r.URL.Query()) {
				continue
			}
			res = append(res, f.render(ep, o))
		}
		lim, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		total := len(res)
		if lim > 0 && len(res) > lim {
			res = res[:lim]
		}
		if res == nil {
			res = []any{}
		}
		json.NewEncoder(w).Encode(obj{"count": total, "next": nil, "results": res})
	case http.MethodPost, http.MethodPatch:
		var body obj
		json.NewDecoder(r.Body).Decode(&body)
		if r.Method == http.MethodPost {
			if ep == "dcim/devices" {
				for _, o := range f.objs[ep] {
					if o["name"] == body["name"] {
						http.Error(w, `{"name":["Device name must be unique per site."]}`, 400)
						return
					}
				}
			}
			f.next++
			body["id"] = float64(f.next)
			f.objs[ep][f.next] = body
			if ep == "dcim/devices" { // NetBox makes the type's bays with the device: "name|position"
				dev := f.next
				dt := f.objs["dcim/device-types"][id(body["device_type"])]
				for kind, list := range map[string]string{"_module_bays": "dcim/module-bays", "_device_bays": "dcim/device-bays", "_interfaces": "dcim/interfaces"} {
					for _, nb := range strings.Split(str(dt[kind]), ",") {
						if nb == "" {
							continue
						}
						name, pos, _ := strings.Cut(nb, "|")
						if f.objs[list] == nil {
							f.objs[list] = map[int]obj{}
						}
						f.next++
						o := obj{"id": float64(f.next), "device": float64(dev), "name": name}
						if pos != "" {
							o["position"] = pos
						}
						if list == "dcim/interfaces" {
							o["mgmt_only"], o["type"] = true, "1000base-t"
						}
						f.objs[list][f.next] = o
					}
				}
			}
			f.writes = append(f.writes, fmt.Sprintf("POST %s %v", ep, firstNonEmpty(str(body["name"]), str(body["mac_address"]), str(body["address"]), str(body["kind"]))))
			json.NewEncoder(w).Encode(f.render(ep, body))
			return
		}
		o := f.objs[ep][oid]
		if o == nil {
			http.Error(w, "not found", 404)
			return
		}
		keys := make([]string, 0, len(body))
		for k, v := range body {
			o[k] = v
			keys = append(keys, k)
		}
		f.writes = append(f.writes, fmt.Sprintf("PATCH %s %d %s", ep, oid, strings.Join(sortStrings(keys), ",")))
		json.NewEncoder(w).Encode(f.render(ep, o))
	case http.MethodDelete:
		delete(f.objs[ep], oid)
		f.writes = append(f.writes, fmt.Sprintf("DELETE %s %d", ep, oid))
		w.WriteHeader(204)
	}
}

func sortStrings(s []string) []string {
	for i := range s {
		for j := i + 1; j < len(s); j++ {
			if s[j] < s[i] {
				s[i], s[j] = s[j], s[i]
			}
		}
	}
	return s
}

func (f *fakeNetBox) match(o obj, qs map[string][]string) bool {
	for k, vs := range qs {
		if k == "limit" || k == "offset" {
			continue
		}
		key := strings.TrimSuffix(k, "_id")
		v := o[k]
		if key != k {
			v = o[key]
			if key == "assigned_object" {
				v = o["assigned_object_id"]
			}
		}
		got := fmt.Sprint(v)
		if fv, ok := v.(float64); ok {
			got = strconv.Itoa(int(fv))
		}
		if k == "address" {
			got, _, _ = strings.Cut(got, "/")
		}
		if !strings.EqualFold(got, vs[0]) {
			return false
		}
	}
	return true
}

func (f *fakeNetBox) render(ep string, o obj) obj {
	out := obj{}
	for k, v := range o {
		out[k] = v
	}
	for k := range related {
		if n, ok := o[k].(float64); ok {
			out[k] = obj{"id": n}
			if k == "primary_mac_address" {
				out[k] = obj{"id": n, "mac_address": f.objs["dcim/mac-addresses"][int(n)]["mac_address"]}
			}
			if k == "vrf" {
				out[k] = obj{"id": n, "name": f.objs["ipam/vrfs"][int(n)]["name"]}
			}
		}
	}
	if n, ok := o["role"].(float64); ok {
		roles := "dcim/device-roles"
		if ep == "dcim/inventory-items" {
			roles = "dcim/inventory-item-roles"
		}
		out["role"] = obj{"id": n, "name": f.objs[roles][int(n)]["name"]}
	}
	if s, ok := o["status"].(string); ok {
		out["status"] = obj{"value": s}
	}
	if ts, ok := o["tags"].([]any); ok {
		var tags []any
		for _, t := range ts {
			n := t.(float64)
			tags = append(tags, obj{"id": n, "slug": f.objs["extras/tags"][int(n)]["slug"]})
		}
		out["tags"] = tags
	}
	return out
}

func (f *fakeNetBox) all(ep string) []obj {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []obj
	for i := 0; i <= f.next; i++ {
		if o, ok := f.objs[ep][i]; ok {
			out = append(out, o)
		}
	}
	return out
}

func fixtureSnap(t *testing.T, name string) *model.Snapshot {
	t.Helper()
	env, _, err := fixture.Load("../../testdata/fixtures/"+name, collector.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s := collector.Collect(ctx, env, all.Collectors(), nil)
	s.Inventory = model.BuildInventory(s)
	return s
}

func TestSync(t *testing.T) {
	snap := fixtureSnap(t, "server-healthy")
	if snap.System == nil || snap.System.Serial == "" {
		t.Fatal("fixture without serial number")
	}
	fake := newFake("4.3.2")
	srv := httptest.NewServer(fake)
	defer srv.Close()
	cfg := Defaults()
	cfg.CreateDeviceTypes = true
	cfg.URL, cfg.Token, cfg.Site, cfg.Role = srv.URL, "secret", "Lab", "Server"
	cfg.CustomFields = map[string]string{"memory": "{memory_gb} GB"}
	tags := Tags{Rules: []TagRule{{"Big Memory", "memory_gb >= 1"}, {"gpu", "gpus > 100"}, {"tested", `verdict == "PASS"`}}}
	var logs []string
	logf := func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }
	ctx := context.Background()

	// 1: a new device
	rep, err := Sync(ctx, cfg, tags, Input{Snap: snap}, false, logf)
	if err != nil {
		t.Fatalf("%v\n%s", err, strings.Join(logs, "\n"))
	}
	if !rep.Created || rep.DeviceID == 0 || len(rep.Problems) > 0 {
		t.Fatalf("report %+v\n%s", rep, strings.Join(logs, "\n"))
	}
	devs := fake.all("dcim/devices")
	if len(devs) != 1 || devs[0]["serial"] != snap.System.Serial || devs[0]["role"] == nil {
		t.Fatalf("devices %v", devs)
	}
	if cf := devs[0]["custom_fields"].(obj); !strings.HasSuffix(str(cf["memory"]), " GB") {
		t.Errorf("custom fields %v", cf)
	}
	if got := strings.Join(rep.Tags, ","); got != "big-memory" {
		t.Errorf("tags %q, want big-memory", got)
	}
	items := fake.all("dcim/inventory-items")
	if len(items) < 5 {
		t.Fatalf("only %d inventory items", len(items))
	}
	names := map[string]bool{}
	for _, it := range items {
		if names[str(it["name"])] {
			t.Errorf("duplicate item name %s", it["name"])
		}
		names[str(it["name"])] = true
		if it["discovered"] != true || it["role"] == nil {
			t.Errorf("item %v", it)
		}
	}
	ifs := fake.all("dcim/interfaces")
	if len(ifs) == 0 || len(fake.all("dcim/mac-addresses")) == 0 {
		t.Errorf("interfaces %d, MACs %d", len(ifs), len(fake.all("dcim/mac-addresses")))
	}
	if j := fake.all("extras/journal-entries"); len(j) != 1 || !strings.Contains(str(j[0]["comments"]), "Tyr health check") {
		t.Errorf("journal %v", j)
	}

	// 2: again, nothing changed: only a new journal entry
	fake.writes = nil
	logs = nil
	if _, err := Sync(ctx, cfg, tags, Input{Snap: snap}, false, logf); err != nil {
		t.Fatal(err)
	}
	for _, w := range fake.writes {
		if !strings.HasPrefix(w, "POST extras/journal-entries") {
			t.Errorf("second run wrote %s", w)
		}
	}

	// 3: an acceptance test that failed: device failed, tag "tested" stays off, journal danger
	r := &accept.Result{Verdict: accept.Fail, Profile: accept.Profile{Name: "quick"}, Failures: []string{"DIMM P1-A1: uncorrectable error"},
		StartedAt: time.Now().Add(-time.Hour), EndedAt: time.Now()}
	fake.writes = nil
	_, err = Sync(ctx, cfg, tags, Input{Snap: snap, Result: r, ResultDir: "/mnt/results/tyr/x"}, false, logf)
	if err != nil {
		t.Fatal(err)
	}
	dev := fake.all("dcim/devices")[0]
	if dev["status"] != "failed" {
		t.Errorf("status %v, want failed", dev["status"])
	}
	j := fake.all("extras/journal-entries")
	last := j[len(j)-1]
	if last["kind"] != "danger" || !strings.Contains(str(last["comments"]), "uncorrectable") || strings.Contains(str(last["comments"]), "](runs/") {
		t.Errorf("journal %v", last)
	}

	// 4: passed: back to active, tag tested set; another rule's tag stays
	r.Verdict, r.Failures = accept.Pass, nil
	if _, err = Sync(ctx, cfg, tags, Input{Snap: snap, Result: r}, false, logf); err != nil {
		t.Fatal(err)
	}
	dev = fake.all("dcim/devices")[0]
	if dev["status"] != "active" {
		t.Errorf("status %v, want active", dev["status"])
	}
	var slugs []string
	for _, tid := range dev["tags"].([]any) {
		slugs = append(slugs, str(fake.objs["extras/tags"][int(tid.(float64))]["slug"]))
	}
	if got := strings.Join(sortStrings(slugs), ","); got != "big-memory,tested" {
		t.Errorf("tags %s", got)
	}

	// 5: an operator's own tag is kept; a rule removed from the file no longer manages its tag
	fake.mu.Lock()
	fake.next++
	fake.objs["extras/tags"][fake.next] = obj{"id": float64(fake.next), "name": "rack-7", "slug": "rack-7"}
	dev["tags"] = append(dev["tags"].([]any), float64(fake.next))
	fake.mu.Unlock()
	tags.Rules[0].When = "memory_gb > 100000" // big-memory comes off
	if rep, err = Sync(ctx, cfg, tags, Input{Snap: snap, Result: r}, false, logf); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(rep.Tags, ","); got != "rack-7,tested" {
		t.Errorf("tags %s, want rack-7,tested", got)
	}
}

func TestSyncDryRunAndErrors(t *testing.T) {
	snap := fixtureSnap(t, "server-healthy")
	fake := newFake("4.1.0")
	srv := httptest.NewServer(fake)
	defer srv.Close()
	cfg := Defaults()
	cfg.CreateDeviceTypes = true
	cfg.URL, cfg.Token = srv.URL, "secret"
	ctx := context.Background()

	// not in NetBox, no site/role: nothing written
	if _, err := Sync(ctx, cfg, Tags{}, Input{Snap: snap}, false, nil); err == nil || !strings.Contains(err.Error(), "site and role") {
		t.Errorf("err %v", err)
	}
	// dry run: no writes at all
	cfg.Site, cfg.Role = "Lab", "Server"
	rep, err := Sync(ctx, cfg, Tags{Rules: []TagRule{{"x", "cores > 0"}}}, Input{Snap: snap}, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.writes) != 0 {
		t.Errorf("dry run wrote %v", fake.writes)
	}
	// a new device: no lookups by its placeholder id, the whole plan
	if len(rep.Problems) > 0 || rep.DeviceURL != "" {
		t.Errorf("dry run of a new device: problems %v, url %q", rep.Problems, rep.DeviceURL)
	}
	kinds := map[string]int{}
	for _, c := range rep.Changes {
		kinds[c.Object+" "+c.Action]++
	}
	if kinds["device create"] != 1 || kinds["interface create"] == 0 || kinds["inventory item create"] < 5 || kinds["tag set"] != 1 || kinds["journal entry create"] != 1 {
		t.Errorf("plan %v", kinds)
	}
	if !strings.HasPrefix(rep.Summary(), "create ") {
		t.Errorf("summary %q", rep.Summary())
	}
	// the live ISO: no serial, host name tyr-live - never matched by name
	live := *snap
	ys := *snap.System
	ys.Serial = "To Be Filled By O.E.M."
	live.System, live.Hostname = &ys, "tyr-live"
	// (the board's serial number stands in)
	if rep, err := Sync(ctx, cfg, Tags{}, Input{Snap: &live}, true, nil); err != nil || rep.Device != "OM21AS012345" {
		t.Errorf("live ISO without system serial, identified by the board's: %v %v", rep.Device, err)
	}
	// wrong token
	cfg.Token = "wrong"
	if _, err := Sync(ctx, cfg, Tags{}, Input{Snap: snap}, false, nil); err == nil || !strings.Contains(err.Error(), "403") {
		t.Errorf("err %v", err)
	}
	// NetBox before 4.2: the MAC is a field of the interface
	cfg.Token = "secret"
	if _, err := Sync(ctx, cfg, Tags{}, Input{Snap: snap}, false, nil); err != nil {
		t.Fatal(err)
	}
	if len(fake.all("dcim/mac-addresses")) != 0 {
		t.Error("MAC objects on NetBox 4.1")
	}
	withMAC := 0
	for _, i := range fake.all("dcim/interfaces") {
		if str(i["mac_address"]) != "" {
			withMAC++
		}
	}
	if withMAC == 0 {
		t.Error("no interface has a MAC")
	}
}

func TestFacts(t *testing.T) {
	snap := fixtureSnap(t, "server-degraded")
	f := ComputeFacts(snap, nil)
	for _, d := range FactDefs {
		if _, ok := f[d.Name]; !ok {
			t.Errorf("fact %s missing", d.Name)
		}
		if f[d.Name].K != d.Kind {
			t.Errorf("fact %s is %s, defined as %s", d.Name, f[d.Name].K, d.Kind)
		}
	}
	if f["cores"].N == 0 || f["memory_gb"].N == 0 || f["serial"].S == "" || f["status"].S != "CRIT" || f["critical"].N == 0 || f["findings"].S == "" {
		t.Errorf("facts %v", f)
	}
	if f["verdict"].S != "" {
		t.Error("verdict without a test")
	}
	r := &accept.Result{Verdict: accept.Remarks, Profile: accept.Profile{Name: "burnin"}}
	if f := ComputeFacts(snap, r); f["verdict"].S != "REMARKS" || f["profile"].S != "burnin" {
		t.Errorf("verdict %v profile %v", f["verdict"], f["profile"])
	}
}

func TestConfigFiles(t *testing.T) {
	dir := t.TempDir()
	np, tp := Paths(dir)
	c, err := LoadConfig(np)
	if err != nil || c.Enabled() || !c.Inventory || c.Role != "Server" {
		t.Fatalf("defaults %+v %v", c, err)
	}
	c.URL, c.Token, c.Site = "https://netbox.example.com/api/", "tok", "Lab"
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TYR_NETBOX_TOKEN", "")
	c2, err := LoadConfig(np)
	if err != nil || c2.URL != "https://netbox.example.com" || c2.Token != "tok" || c2.Site != "Lab" {
		t.Fatalf("reloaded %+v %v", c2, err)
	}
	t.Setenv("TYR_NETBOX_TOKEN", "env")
	if c3, _ := LoadConfig(np); c3.Token != "env" {
		t.Error("TYR_NETBOX_TOKEN not applied")
	}
	tg := Tags{Path: tp, Rules: []TagRule{{"hw", "cores >= 16"}}}
	if err := tg.Save(); err != nil {
		t.Fatal(err)
	}
	if tg2, err := LoadTags(tp); err != nil || len(tg2.Rules) != 1 {
		t.Fatalf("%+v %v", tg2, err)
	}
	if err := (Tags{Path: tp, Rules: []TagRule{{"hw", "cores >="}}}).Save(); err == nil {
		t.Error("saved a broken rule")
	}
	if err := writeJSON(np, obj{"url": "x", "tokn": "typo"}); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(np); err == nil {
		t.Error("unknown field accepted")
	}
	if tg3, err := LoadTags(dir + "/missing.json"); err != nil || len(tg3.Rules) != 0 {
		t.Error("missing tags file is not empty rules")
	}
}

func TestChoices(t *testing.T) {
	fake := newFake("4.3.2")
	fake.objs["dcim/sites"] = map[int]obj{1: {"id": 1.0, "name": "Lab", "slug": "lab"}, 2: {"id": 2.0, "name": "DC Frankfurt", "slug": "dc-fra", "description": "main"}}
	fake.objs["extras/custom-fields"] = map[int]obj{
		3: {"id": 3.0, "name": "memory", "label": "Memory", "type": obj{"label": "Text"}, "object_types": []any{"dcim.device"}},
		4: {"id": 4.0, "name": "vlan_note", "object_types": []any{"ipam.vlan"}},
		5: {"id": 5.0, "name": "old_style", "content_types": []any{"dcim.device", "dcim.site"}},
	}
	fake.next = 10
	srv := httptest.NewServer(fake)
	defer srv.Close()
	c := NewClient(Config{URL: srv.URL, Token: "secret"}, nil)
	sites, err := c.Choices(context.Background(), "site")
	if err != nil || len(sites) != 2 || sites[0].Name != "DC Frankfurt" || sites[0].Detail != "main" {
		t.Errorf("sites %+v %v", sites, err)
	}
	cfs, err := c.Choices(context.Background(), "custom_field")
	if err != nil || len(cfs) != 2 || cfs[0].Name != "memory" || cfs[0].Detail != "Memory · Text" || cfs[1].Name != "old_style" {
		t.Errorf("custom fields %+v %v", cfs, err)
	}
	if _, err := c.Choices(context.Background(), "nope"); err == nil {
		t.Error("unknown kind accepted")
	}
}

func TestSyncPlatform(t *testing.T) {
	snap := fixtureSnap(t, "server-healthy")
	if snap.System.OS != "Ubuntu 24.04.3 LTS" {
		t.Fatalf("fixture OS %q", snap.System.OS)
	}
	fake := newFake("4.4.0")
	srv := httptest.NewServer(fake)
	defer srv.Close()
	cfg := Defaults()
	cfg.CreateDeviceTypes = true
	cfg.URL, cfg.Token, cfg.Site, cfg.Role = srv.URL, "secret", "Lab", "Server"
	ctx := context.Background()
	platform := func() string {
		dev := fake.all("dcim/devices")[0]
		if dev["platform"] == nil {
			return ""
		}
		return str(fake.objs["dcim/platforms"][id(dev["platform"])]["name"])
	}
	if _, err := Sync(ctx, cfg, Tags{}, Input{Snap: snap}, false, nil); err != nil {
		t.Fatal(err)
	}
	if got := platform(); got != "Ubuntu 24.04.3 LTS" {
		t.Errorf("platform %q", got)
	}
	if n := len(fake.all("dcim/platforms")); n != 1 {
		t.Errorf("%d platforms", n)
	}
	// with the kernel
	cfg.Platform = "{os} · {kernel}"
	Sync(ctx, cfg, Tags{}, Input{Snap: snap}, false, nil)
	if got := platform(); got != "Ubuntu 24.04.3 LTS · 6.8.0-49-generic" {
		t.Errorf("platform with kernel %q", got)
	}
	// from the live ISO: left as it is
	live := *snap
	ys := *snap.System
	ys.OS, ys.LiveSystem = "Debian GNU/Linux 13 (trixie)", true
	live.System = &ys
	cfg.Platform = "{os}"
	var logs []string
	Sync(ctx, cfg, Tags{}, Input{Snap: &live}, false, func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) })
	if got := platform(); got != "Ubuntu 24.04.3 LTS · 6.8.0-49-generic" {
		t.Errorf("live system changed the platform to %q", got)
	}
	if !strings.Contains(strings.Join(logs, "\n"), "live system") {
		t.Error("no note about the live system")
	}
	// off
	cfg.Platform = ""
	before := len(fake.writes)
	Sync(ctx, cfg, Tags{}, Input{Snap: snap}, false, nil)
	for _, w := range fake.writes[before:] {
		if strings.Contains(w, "platform") {
			t.Errorf("platform written with platform off: %s", w)
		}
	}
	f := ComputeFacts(snap, nil)
	if f["os_id"].S != "ubuntu" || f["os_version"].S != "24.04" || f["kernel"].S != "6.8.0-49-generic" || f["live_system"].B {
		t.Errorf("facts %v %v %v %v", f["os_id"], f["os_version"], f["kernel"], f["live_system"])
	}
}

func TestIdentify(t *testing.T) {
	sys := func(serial, board, chassis, uuid string) *model.Snapshot {
		return &model.Snapshot{System: &model.System{Serial: serial, BoardSerial: board, ChassisSerial: chassis, UUID: uuid},
			Network: &model.Network{Interfaces: []model.NIC{
				{Name: "enp3s0", Kind: "physical", MAC: "64:62:66:21:85:29"},
				{Name: "enp1s0", Kind: "physical", MAC: "64:62:66:21:85:27"},
				{Name: "wg0", Kind: "vpn"},
				{Name: "usb0", Kind: "physical", MAC: "02:00:00:00:00:01"}, // locally administered
				{Name: "docker0", Kind: "bridge", MAC: "a2:4e:cd:dd:bb:67"},
				{Name: "ens10f1", Kind: "physical", MAC: "26:8c:0e:b7:7c:6a", PermMAC: "34:80:0d:5e:aa:11"}, // bond member: the bond's random address
			}}}
	}
	for _, c := range []struct {
		snap         *model.Snapshot
		serial, from string
	}{
		{sys("CZ123", "B1", "", ""), "CZ123", "serial"},
		{sys("To Be Filled By O.E.M.", "BRD-7", "", ""), "BRD-7", "board serial"},
		{sys("", "Default string", "CH-9", ""), "CH-9", "chassis serial"},
		{sys("", "", "", "4C4C4544-0042-3510-8051-B4C04F4B4E32"), "4c4c4544-0042-3510-8051-b4c04f4b4e32", "uuid"},
		{sys("", "", "", "03000200-0400-0500-0006-000700080009"), "", ""}, // the AMI default: not unique
	} {
		id := Identify(c.snap)
		if id.Serial != c.serial || id.Source != c.from {
			t.Errorf("serial %q from %q, want %q from %q", id.Serial, id.Source, c.serial, c.from)
		}
		if strings.Join(id.MACs, ",") != "34:80:0D:5E:AA:11,64:62:66:21:85:27,64:62:66:21:85:29" {
			t.Errorf("MACs %v", id.MACs)
		}
	}
}

// A machine without any serial number (a Protectli FW4C) booted from the
// ISO: created under its model and MAC, found again by MAC the next time.
func TestSyncWithoutSerial(t *testing.T) {
	base := fixtureSnap(t, "server-healthy")
	snap := *base
	ys := *base.System
	ys.Serial, ys.BoardSerial, ys.ChassisSerial, ys.UUID, ys.LiveSystem = "", "", "", "03000200-0400-0500-0006-000700080009", true
	snap.System, snap.Hostname = &ys, "tyr-live"
	fake := newFake("4.4.0")
	srv := httptest.NewServer(fake)
	defer srv.Close()
	cfg := Defaults()
	cfg.CreateDeviceTypes = true
	cfg.URL, cfg.Token, cfg.Site, cfg.Role = srv.URL, "secret", "Lab", "Server"
	ctx := context.Background()
	rep, err := Sync(ctx, cfg, Tags{}, Input{Snap: &snap}, false, nil)
	if err != nil || !rep.Created || !strings.HasPrefix(rep.Device, "SYS-120U-TNR-") {
		t.Fatalf("first: %+v %v", rep, err)
	}
	var logs []string
	rep, err = Sync(ctx, cfg, Tags{}, Input{Snap: &snap}, false, func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) })
	if err != nil || rep.Created || len(fake.all("dcim/devices")) != 1 || !strings.Contains(strings.Join(logs, "\n"), "found by MAC address") {
		t.Fatalf("second: %+v %v\n%s", rep, err, strings.Join(logs, "\n"))
	}
	// the MACs on two devices: refused
	fake.mu.Lock()
	fake.next++
	fake.objs["dcim/devices"][fake.next] = obj{"id": float64(fake.next), "name": "other"}
	other := fake.next
	for _, i := range fake.objs["dcim/interfaces"] {
		if i["name"] == "eno1" { // a port whose MAC is part of the identity
			i["device"] = float64(other)
		}
	}
	fake.mu.Unlock()
	if _, err := Sync(ctx, cfg, Tags{}, Input{Snap: &snap}, true, nil); err == nil || !strings.Contains(err.Error(), "on 2 devices") {
		t.Errorf("MACs on two devices: %v", err)
	}
	// nothing at all to go by
	bare := snap
	bare.Network = nil
	if _, err := Sync(ctx, cfg, Tags{}, Input{Snap: &bare}, true, nil); err == nil || !strings.Contains(err.Error(), "cannot tell this machine apart") {
		t.Errorf("no serial, no MAC: %v", err)
	}
}

func TestUnreachable(t *testing.T) {
	cfg := Defaults()
	cfg.CreateDeviceTypes = true
	cfg.URL, cfg.Token = "http://127.0.0.1:1", "x"
	_, err := Sync(context.Background(), cfg, Tags{}, Input{Snap: &model.Snapshot{}}, true, nil)
	if err == nil || !Unreachable(err) {
		t.Errorf("connection refused not unreachable: %v", err)
	}
	if Unreachable(errors.New("no serial number")) || Unreachable(&APIError{Code: 403}) {
		t.Error("data or answer errors counted as unreachable")
	}
}

func TestItemsSkipUSB(t *testing.T) {
	snap := &model.Snapshot{Storage: &model.Storage{Disks: []model.Disk{
		{Name: "nvme0n1", Path: "/dev/nvme0n1", Kind: "nvme", SizeBytes: 1e12, Serial: "N1"},
		{Name: "sda", Path: "/dev/sda", Kind: "usb", Interface: "usb", SizeBytes: 16e9, Serial: "STICK"},
		{Name: "sdb", Path: "/dev/sdb", Kind: "ssd", Interface: "usb", SizeBytes: 0, Serial: "READER"},
	}}}
	snap.Inventory = model.BuildInventory(snap)
	s := &syncer{cfg: Defaults(), in: Input{Snap: snap}}
	var serials []string
	for _, c := range s.items() {
		if c.Category == "disk" {
			serials = append(serials, c.Serial)
		}
	}
	if strings.Join(serials, ",") != "N1" {
		t.Errorf("disks written: %v", serials)
	}
}

func TestSyncBondsAndVLANs(t *testing.T) {
	snap := fixtureSnap(t, "server-healthy")
	nw := *snap.Network
	vid := 100
	nw.Interfaces = []model.NIC{
		{Name: "ens10f0", Kind: "physical", MAC: "26:8c:0e:b7:7c:6a", PermMAC: "34:80:0d:5e:aa:10", Master: "cpe", MTU: 9000},
		{Name: "ens10f1", Kind: "physical", MAC: "26:8c:0e:b7:7c:6a", PermMAC: "34:80:0d:5e:aa:11", Master: "cpe", MTU: 9000},
		{Name: "cpe", Kind: "bond", MAC: "26:8c:0e:b7:7c:6a", MTU: 9000, Members: []string{"ens10f0", "ens10f1"},
			Bond: &model.Bond{Mode: "802.3ad"}, Addresses: []string{"10.20.30.4/24"}},
		{Name: "cpe.100", Kind: "vlan", MTU: 9000, Members: []string{"cpe"}, VLANID: &vid, Addresses: []string{"10.20.100.4/24"}},
		{Name: "cpe.200", Kind: "vlan", Members: []string{"docker0"}},
		{Name: "flannel-wg", Kind: "vpn", VPN: &model.VPN{Type: "WireGuard"}, Addresses: []string{"10.42.4.0/32"}},
		{Name: "wg0", Kind: "vpn", VPN: &model.VPN{Type: "WireGuard"}, Addresses: []string{"10.32.2.69/26"}},
		{Name: "docker0", Kind: "bridge"},
		{Name: "veth1234", Kind: "virtual"},
	}
	snap.Network = &nw
	fake := newFake("4.4.0")
	fake.objs["ipam/vlans"] = map[int]obj{7: {"id": float64(7), "vid": float64(100), "name": "cpe"}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	cfg := Defaults()
	cfg.CreateDeviceTypes = true
	cfg.URL, cfg.Token, cfg.Site, cfg.Role = srv.URL, "secret", "Lab", "Server"
	ctx := context.Background()

	// dry run on a new device: what would be written, in order
	var dry []string
	if _, err := Sync(ctx, cfg, Tags{}, Input{Snap: snap}, true, func(f string, a ...any) { dry = append(dry, fmt.Sprintf(f, a...)) }); err != nil {
		t.Fatal(err)
	}
	out := strings.Join(dry, "\n")
	idx := func(s string) int {
		i := strings.Index(out, s)
		if i < 0 {
			t.Errorf("dry run lacks %q:\n%s", s, out)
		}
		return i
	}
	lag, port, vlan := idx("interface cpe: lag, bond 802.3ad"), idx("LAG cpe"), idx("interface cpe.100: virtual, parent cpe, VLAN 100, tagged")
	ip, vip := idx("would create IP address 10.20.30.4/24: on cpe"), idx("would create IP address 10.20.100.4/24: on cpe.100")
	if !(lag < port && port < vlan && vlan < ip && ip < vip) {
		t.Errorf("order: LAG %d, member %d, VLAN %d, addresses %d %d", lag, port, vlan, ip, vip)
	}

	if _, err := Sync(ctx, cfg, Tags{}, Input{Snap: snap}, false, nil); err != nil {
		t.Fatal(err)
	}
	ifs := map[string]obj{}
	for _, o := range fake.all("dcim/interfaces") {
		ifs[str(o["name"])] = o
	}
	for _, n := range []string{"flannel-wg", "docker0", "veth1234", "cpe.200"} {
		if ifs[n] != nil {
			t.Errorf("%s written", n)
		}
	}
	cpe := ifs["cpe"]
	if cpe == nil || cpe["type"] != "lag" || cpe["description"] != "bond 802.3ad" || id(cpe["mtu"]) != 9000 {
		t.Fatalf("cpe %v", cpe)
	}
	for _, m := range []string{"ens10f0", "ens10f1"} {
		if id(ifs[m]["lag"]) != id(cpe["id"]) {
			t.Errorf("%s lag %v", m, ifs[m]["lag"])
		}
	}
	v := ifs["cpe.100"]
	if v == nil || v["type"] != "virtual" || id(v["parent"]) != id(cpe["id"]) || v["description"] != "VLAN 100" || v["mode"] != "tagged" || !sameIDs(v["tagged_vlans"], []int{7}) {
		t.Fatalf("cpe.100 %v", v)
	}
	if ifs["wg0"] == nil {
		t.Error("wg0 missing")
	}
	on := map[string]string{}
	for _, a := range fake.all("ipam/ip-addresses") {
		for n, o := range ifs {
			if id(a["assigned_object_id"]) == id(o["id"]) {
				on[str(a["address"])] = n
			}
		}
	}
	for ad, n := range map[string]string{"10.20.30.4/24": "cpe", "10.20.100.4/24": "cpe.100", "10.32.2.69/26": "wg0"} {
		if on[ad] != n {
			t.Errorf("%s on %q, want %s", ad, on[ad], n)
		}
	}
	if _, ok := on["10.42.4.0/32"]; ok || len(on) != 3 {
		t.Errorf("addresses %v", on) // the pod network's is no host address
	}
	if n := len(fake.all("ipam/vlans")); n != 1 {
		t.Errorf("%d VLANs", n)
	}

	// a second run changes no interface
	before := len(fake.writes)
	if _, err := Sync(ctx, cfg, Tags{}, Input{Snap: snap}, false, nil); err != nil {
		t.Fatal(err)
	}
	for _, w := range fake.writes[before:] {
		if strings.Contains(w, "dcim/interfaces") || strings.Contains(w, "ipam/ip-addresses") {
			t.Errorf("second run: %s", w)
		}
	}

	// two VLANs with ID 100: not tagged
	fake.objs["ipam/vlans"][8] = obj{"id": float64(8), "vid": float64(100), "name": "other"}
	delete(fake.objs["dcim/interfaces"], id(v["id"]))
	Sync(ctx, cfg, Tags{}, Input{Snap: snap}, false, nil)
	for _, o := range fake.all("dcim/interfaces") {
		if o["name"] == "cpe.100" && (o["mode"] != nil || o["tagged_vlans"] != nil) {
			t.Errorf("ambiguous VLAN tagged: %v", o)
		}
	}
}

func TestHostAddresses(t *testing.T) {
	got := hostAddresses([]string{"10.20.30.4/24", "10.20.30.100/32", "fe80::1/64", "127.0.0.1/8",
		"169.254.1.2/16", "2001:db8::4/64", "2001:db8::100/128", "10.9.9.9/32", "bogus"})
	want := "10.20.30.4/24 2001:db8::4/64"
	if strings.Join(got, " ") != want {
		t.Errorf("got %v, want %s", got, want)
	}
	// a /32 alone is the interface's address, no VIP
	if got := hostAddresses([]string{"10.9.9.9/32"}); len(got) != 1 {
		t.Errorf("lone /32: %v", got)
	}
}

// The IPAM keeps the node addresses in the customer's VRF: Tyr uses what
// NetBox has, in any VRF and with any mask, and never makes a second one.
func TestSyncHostAddressesNoDuplicates(t *testing.T) {
	snap := fixtureSnap(t, "server-healthy")
	nw := *snap.Network
	vid := 100
	nw.Interfaces = []model.NIC{
		{Name: "ens10f0", Kind: "physical", MAC: "34:80:0d:5e:aa:10", Master: "cpe"},
		{Name: "cpe", Kind: "bond", MAC: "34:80:0d:5e:aa:10", Members: []string{"ens10f0"},
			Addresses: []string{"10.20.30.4/24", "10.20.30.100/32", "fe80::1/64"}},
		{Name: "cpe.100", Kind: "vlan", Members: []string{"cpe"}, VLANID: &vid, Addresses: []string{"10.20.100.4/24"}},
		{Name: "ens1f0", Kind: "physical", MAC: "b4:7a:f1:80:07:78", Addresses: []string{"192.168.7.9/24", "10.99.0.1/24"}},
		{Name: "ens1f1", Kind: "physical", MAC: "b4:7a:f1:80:07:79", Addresses: []string{"172.16.0.5/24"}},
	}
	snap.Network = &nw
	fake := newFake("4.4.0")
	fake.objs["ipam/vrfs"] = map[int]obj{5: {"id": float64(5), "name": "opsanio-tiger-lily"},
		6: {"id": float64(6), "name": "a"}, 7: {"id": float64(7), "name": "b"}}
	fake.objs["ipam/ip-addresses"] = map[int]obj{
		// the IPAM's, in the VRF with the segment's mask, not assigned yet
		60: {"id": float64(60), "address": "10.20.30.4/26", "vrf": float64(5), "status": "active"},
		// the same address in the global table and in the VRF
		61: {"id": float64(61), "address": "10.20.100.4/24"},
		62: {"id": float64(62), "address": "10.20.100.4/24", "vrf": float64(5)},
		// on another device
		63: {"id": float64(63), "address": "192.168.7.9/24", "assigned_object_type": "dcim.interface", "assigned_object_id": float64(9)},
		// twice, in other VRFs
		64: {"id": float64(64), "address": "172.16.0.5/24", "vrf": float64(6)},
		65: {"id": float64(65), "address": "172.16.0.5/24", "vrf": float64(7)},
	}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	cfg := Defaults()
	cfg.CreateDeviceTypes = true
	cfg.URL, cfg.Token, cfg.Site, cfg.Role = srv.URL, "secret", "Lab", "Server"
	cfg.VRF = "opsanio-tiger-lily"
	ctx := context.Background()

	var log []string
	rep, err := Sync(ctx, cfg, Tags{}, Input{Snap: snap}, false, func(f string, a ...any) { log = append(log, fmt.Sprintf(f, a...)) })
	if err != nil {
		t.Fatal(err)
	}
	ifs := map[int]string{}
	for _, o := range fake.all("dcim/interfaces") {
		ifs[id(o["id"])] = str(o["name"])
	}
	ips := fake.objs["ipam/ip-addresses"]
	at := func(oid int) string { return ifs[id(ips[oid]["assigned_object_id"])] }
	if at(60) != "cpe" || ips[60]["address"] != "10.20.30.4/26" || id(ips[60]["vrf"]) != 5 {
		t.Errorf("IPAM address: %v", ips[60]) // assigned, mask and VRF kept
	}
	if at(62) != "cpe.100" || ips[61]["assigned_object_id"] != nil {
		t.Errorf("VRF's copy %v, global %v", ips[62], ips[61])
	}
	if id(ips[63]["assigned_object_id"]) != 9 || ips[64]["assigned_object_id"] != nil || ips[65]["assigned_object_id"] != nil {
		t.Error("an address in use elsewhere or ambiguous was touched")
	}
	var made []obj
	for oid, a := range ips {
		if oid > 65 {
			made = append(made, a)
		}
	}
	if len(made) != 1 || made[0]["address"] != "10.99.0.1/24" || id(made[0]["vrf"]) != 5 || made[0]["description"] != "tyr" || ifs[id(made[0]["assigned_object_id"])] != "ens1f0" {
		t.Fatalf("created: %v", made) // only the new one, in the VRF; no VIP, no link-local
	}
	probs := strings.Join(rep.Problems, "\n")
	for _, p := range []string{"192.168.7.9/24 on ens1f0: NetBox has it on another object (dcim.interface 9): duplicate address",
		"172.16.0.5/24 on ens1f1: NetBox has it 2 times (172.16.0.5/24 (VRF a), 172.16.0.5/24 (VRF b))"} {
		if !strings.Contains(probs, p) {
			t.Errorf("problems lack %q:\n%s", p, probs)
		}
	}
	if !strings.Contains(strings.Join(log, "\n"), "update IP address 10.20.100.4/24 (VRF opsanio-tiger-lily): assigned to cpe.100") {
		t.Errorf("log:\n%s", strings.Join(log, "\n"))
	}
	for _, d := range fake.all("dcim/devices") {
		if d["primary_ip4"] != nil {
			t.Error("primary IP set with primary_ip off")
		}
	}

	// the IPAM put one on another interface of the device: it moves back
	var cpe int
	for k, n := range ifs {
		if n == "cpe" {
			cpe = k
		}
	}
	made[0]["assigned_object_id"] = float64(cpe)
	before := len(fake.writes)
	Sync(ctx, cfg, Tags{}, Input{Snap: snap}, false, nil)
	var w []string
	for _, x := range fake.writes[before:] {
		if strings.Contains(x, "ipam/ip-addresses") {
			w = append(w, x)
		}
	}
	if len(w) != 1 || ifs[id(made[0]["assigned_object_id"])] != "ens1f0" {
		t.Errorf("second run: %v, on %s", w, ifs[id(made[0]["assigned_object_id"])])
	}

	// primary_ip: the first address, only while the device has none
	cfg.PrimaryIP = true
	Sync(ctx, cfg, Tags{}, Input{Snap: snap}, false, nil)
	for _, d := range fake.all("dcim/devices") {
		if id(d["primary_ip4"]) != 60 {
			t.Errorf("primary_ip4 %v, want 60", d["primary_ip4"])
		}
	}
}
