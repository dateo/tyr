package netbox

import (
	"context"
	"fmt"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/dateo/tyr/internal/model"
)

func ip(v int) *int { return &v }

// hpeBox is a 2-socket HPE ProLiant with 4 DIMMs, two SAS SSDs behind the
// embedded Smart Array (bays 1I:1:1, 1I:1:2), an NVMe drive without a bay,
// a dual-port 10G SFP+ card in slot 1, two onboard ports, the iLO's USB
// virtual NIC and two power supplies.
func hpeBox() *model.Snapshot {
	yes := true
	temp, hours, wear := 31.0, uint64(12345), 13.0
	sock := func(n int) model.CPUSocket {
		return model.CPUSocket{ID: n - 1, Designation: fmt.Sprintf("Proc %d", n), Populated: &yes,
			Version: "Intel(R) Xeon(R) Gold 6230 CPU @ 2.10GHz", Cores: ip(20), Threads: ip(40), Serial: fmt.Sprintf("CPU-SN-%d", n)}
	}
	dimm := func(p, d int) model.DIMM {
		return model.DIMM{Locator: fmt.Sprintf("PROC %d DIMM %d", p, d), Populated: true, SizeBytes: 32 << 30, Type: "DDR4",
			FormFactor: "RDIMM", SpeedMTs: ip(2933), ECC: &yes, Manufacturer: "HPE", PartNumber: "P00924-B21", Serial: fmt.Sprintf("D%d%d", p, d)}
	}
	sfp := func(name, addr, mac string) model.NIC {
		return model.NIC{Name: name, Kind: "physical", MAC: mac, PCIAddress: addr, PCISlot: "1", PCIeWidth: 8, Vendor: "Intel Corporation",
			Model: "Ethernet Controller X710 for 10GbE SFP+", Serial: "CARD-SN-1", PartNumber: "P08443-B21", MaxSpeedMbps: ip(10000),
			SpeedMbps: ip(10000), Pluggable: true, Driver: "i40e"}
	}
	snap := &model.Snapshot{
		Hostname: "srv01",
		System: &model.System{Vendor: "HPE", Product: "ProLiant DL380 Gen10", Serial: "CZ2D1234", SKU: "868703-B21",
			PSUs: []model.PSUFRU{
				{Location: "PSU 1", Manufacturer: "HPE", Model: "865414-B21", Serial: "PSU-SN-1", MaxWatts: new(float64), Present: true},
				{Location: "PSU 2", Manufacturer: "HPE", Model: "865414-B21", Serial: "PSU-SN-2", Present: true},
			}},
		CPU: &model.CPU{Vendor: "GenuineIntel", Model: "Intel(R) Xeon(R) Gold 6230 CPU @ 2.10GHz", Arch: "x86_64",
			Sockets: []model.CPUSocket{sock(1), sock(2)}},
		Memory: &model.Memory{DIMMs: []model.DIMM{dimm(1, 1), dimm(1, 3), dimm(2, 1), dimm(2, 3)}},
		Storage: &model.Storage{
			Disks: []model.Disk{
				{Name: "sda", Path: "/dev/sda", Model: "MZ7KH960HAJR", Serial: "SSD-1", SizeBytes: 960e9, Kind: "ssd", Interface: "sas",
					Firmware: "HXM7904Q", TempCelsius: &temp, SMART: &model.SMART{Passed: &yes, PowerOnHours: &hours, WearPercentUsed: &wear}},
				{Name: "sdb", Path: "/dev/sdb", Model: "MZ7KH960HAJR", Serial: "SSD-2", SizeBytes: 960e9, Kind: "ssd", Interface: "sas"},
				{Name: "nvme0n1", Path: "/dev/nvme0n1", Model: "SAMSUNG MZQL21T9HCJR", Serial: "NVME-1", SizeBytes: 1920e9, Kind: "nvme", Interface: "nvme"},
				{Name: "sdc", Path: "/dev/sdc", Model: "Cruzer", Serial: "STICK", SizeBytes: 16e9, Kind: "usb", Interface: "usb"},
			},
			Controllers: []model.RAIDController{{Index: 0, Model: "HPE Smart Array P408i-a SR Gen10", Location: "Embedded RAID", Serial: "CTRL-1",
				PDs: []model.PhysicalDrive{{Slot: "1I:1:1", Serial: "SSD-1"}, {Slot: "1I:1:2", Serial: "SSD-2"}}}},
		},
		Network: &model.Network{
			Interfaces: []model.NIC{
				{Name: "eno1", Kind: "physical", MAC: "94:40:c9:00:00:01", PCIAddress: "0000:02:00.0", Vendor: "Broadcom Inc.", Model: "NetXtreme BCM5719", SpeedMbps: ip(1000), MaxSpeedMbps: ip(1000)},
				{Name: "eno2", Kind: "physical", MAC: "94:40:c9:00:00:02", PCIAddress: "0000:02:00.1", Vendor: "Broadcom Inc.", Model: "NetXtreme BCM5719", SpeedMbps: ip(1000), MaxSpeedMbps: ip(1000)},
				sfp("ens1f1", "0000:3b:00.1", "3c:fd:fe:00:00:02"),
				sfp("ens1f0", "0000:3b:00.0", "3c:fd:fe:00:00:01"),
				{Name: "usb0", Kind: "physical", MAC: "16:7d:da:00:00:01", Driver: "cdc_ether"},
			},
			BMC: &model.BMCLan{IP: "10.0.0.5", Netmask: "255.255.255.0", MAC: "94:40:c9:00:00:ff"},
		},
	}
	*snap.System.PSUs[0].MaxWatts = 800
	snap.Inventory = model.BuildInventory(snap)
	return snap
}

// seeded is a NetBox 4.7 with the module type profiles NetBox ships, HPE
// and the chassis' device type (from the devicetype-library, without
// module bays: Tyr makes them).
func seeded() *fakeNetBox {
	f := newFake("4.7.0")
	f.objs["dcim/module-type-profiles"] = map[int]obj{
		1: {"id": 1.0, "name": "CPU"}, 2: {"id": 2.0, "name": "Memory"}, 3: {"id": 3.0, "name": "Hard disk"},
		4: {"id": 4.0, "name": "Expansion card"}, 5: {"id": 5.0, "name": "Power supply"},
	}
	f.objs["dcim/manufacturers"] = map[int]obj{6: {"id": 6.0, "name": "HPE", "slug": "hpe"}}
	f.objs["dcim/device-types"] = map[int]obj{7: {"id": 7.0, "manufacturer": 6.0, "model": "ProLiant DL380 Gen10", "slug": "hpe-proliant-dl380-gen10"}}
	f.next = 10
	return f
}

func names(objs []obj, key string) []string {
	var out []string
	for _, o := range objs {
		out = append(out, str(o[key]))
	}
	sort.Strings(out)
	return out
}

func TestSyncModules(t *testing.T) {
	fake := seeded()
	srv := httptest.NewServer(fake)
	defer srv.Close()
	cfg := Defaults()
	cfg.URL, cfg.Token, cfg.Site, cfg.Role = srv.URL, "secret", "opsanio-pool", "Server"
	ctx := context.Background()
	var logs []string
	logf := func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }
	snap := hpeBox()

	rep, err := Sync(ctx, cfg, Tags{}, Input{Snap: snap}, false, logf)
	if err != nil || len(rep.Problems) > 0 {
		t.Fatalf("%v %v\n%s", err, rep.Problems, strings.Join(logs, "\n"))
	}
	if n := len(fake.all("dcim/device-types")); n != 1 {
		t.Errorf("%d device types: the library's must be used", n)
	}
	if got, want := strings.Join(names(fake.all("dcim/module-bays"), "name"), ","),
		"CPU1,CPU2,Drive0,Drive1,Drive2,P1-DIMM1,P1-DIMM3,P2-DIMM1,P2-DIMM3,PSU1,PSU2,Slot1"; got != want {
		t.Errorf("bays %s, want %s", got, want)
	}
	if n := len(fake.all("dcim/modules")); n != 12 {
		t.Errorf("%d modules, want 12", n)
	}
	types := map[string]obj{}
	for _, mt := range fake.all("dcim/module-types") {
		types[str(mt["model"])] = mt
	}
	if len(types) != 6 {
		t.Errorf("module types %v", names(fake.all("dcim/module-types"), "model"))
	}
	cpu := types["Xeon Gold 6230"]
	if cpu == nil || id(cpu["profile"]) != 1 {
		t.Fatalf("CPU module type %v", cpu)
	}
	if a := cpu["attributes"].(obj); a["architecture"] != "x86_64" || a["speed"] != 2.1 || a["cores"] != 20.0 {
		t.Errorf("CPU attributes %v", a)
	}
	if a := types["P00924-B21"]["attributes"].(obj); a["class"] != "DDR4" || a["size"] != 32.0 || a["data_rate"] != 2933.0 || a["ecc"] != true {
		t.Errorf("memory attributes %v", a)
	}
	for _, m := range fake.all("dcim/modules") {
		if m["serial"] == "SSD-1" && m["description"] != "960 GB SSD | Controller: HPE Smart Array P408i-a SR Gen10 | Health: OK | Firmware: HXM7904Q | Life: 87% | Power-on: 12345h | Temp: 31C | Status: OK" {
			t.Errorf("drive description %q", m["description"])
		}
	}
	if a := types["SAMSUNG MZQL21T9HCJR"]["attributes"].(obj); a["type"] != "NVME" || a["size"] != 1920.0 {
		t.Errorf("NVMe attributes %v", a)
	}
	if a := types["Ethernet Controller X710 for 10GbE SFP+"]; id(a["profile"]) != 4 || a["attributes"].(obj)["connector_type"] != "PCIe x8" {
		t.Errorf("NIC card type %v", a)
	}
	if p := types["865414-B21"]; p == nil || p["profile"] != nil {
		t.Errorf("PSU type without profile (input current and voltage unknown): %v", p)
	}
	ifs := map[string]obj{}
	for _, i := range fake.all("dcim/interfaces") {
		ifs[str(i["name"])] = i
	}
	card := 0
	for _, m := range fake.all("dcim/modules") {
		if m["serial"] == "CARD-SN-1" {
			card = id(m["id"])
		}
	}
	if i := ifs["ens1f0"]; i == nil || id(i["module"]) != card || i["label"] != "Slot1-port1" || i["type"] != "10gbase-x-sfpp" {
		t.Errorf("ens1f0 %v (card module %d)", i, card)
	}
	if i := ifs["ens1f1"]; i == nil || i["label"] != "Slot1-port2" {
		t.Errorf("ens1f1 %v", i)
	}
	if i := ifs["eno1"]; i == nil || i["module"] != nil {
		t.Errorf("onboard eno1 %v", i)
	}
	if ifs["usb0"] != nil {
		t.Error("the iLO's USB virtual NIC written as a port")
	}
	if i := ifs["iLO"]; i == nil || i["mgmt_only"] != true {
		t.Errorf("BMC interface %v", ifs)
	}
	for _, it := range fake.all("dcim/inventory-items") {
		r := str(fake.objs["dcim/inventory-item-roles"][id(it["role"])]["name"])
		switch r {
		case "CPU", "Memory", "Power supply", "Disk", "RAID drive":
			t.Errorf("inventory item %s (%s) for a part that is a module", it["name"], r)
		case "NIC":
			if it["label"] == "3b:00" {
				t.Errorf("inventory item for the NIC card: %v", it)
			}
		}
	}
	if !strings.Contains(strings.Join(logs, "\n"), "install module Xeon Gold 6230 in bay CPU1") {
		t.Errorf("log without the module:\n%s", strings.Join(logs, "\n"))
	}

	// again: nothing to change
	fake.writes = nil
	if rep, err := Sync(ctx, cfg, Tags{}, Input{Snap: snap}, false, nil); err != nil || len(rep.Problems) > 0 {
		t.Fatal(err, rep.Problems)
	}
	for _, w := range fake.writes {
		if !strings.HasPrefix(w, "POST extras/journal-entries") {
			t.Errorf("second run wrote %s", w)
		}
	}

	// a DIMM fails: its module is marked failed, the others stay; a drive
	// that SMART gives up on says so in its description (updated)
	bad := hpeBox()
	bad.Memory.DIMMs[1].Status = model.StatusCrit
	no := false
	bad.Storage.Disks[1].SMART = &model.SMART{Passed: &no}
	bad.Inventory = model.BuildInventory(bad)
	if _, err := Sync(ctx, cfg, Tags{}, Input{Snap: bad}, false, nil); err != nil {
		t.Fatal(err)
	}
	for _, m := range fake.all("dcim/modules") {
		if want := map[bool]string{true: "failed", false: "active"}[m["serial"] == "D13"]; m["status"] != want {
			t.Errorf("module %s status %v, want %s", m["serial"], m["status"], want)
		}
		if m["serial"] == "SSD-2" && (!strings.Contains(str(m["description"]), "FAILURE PREDICTED") || !strings.Contains(str(m["description"]), "Health: FAILED")) {
			t.Errorf("failing drive description %q", m["description"])
		}
	}
}

func TestSyncModulesDryRun(t *testing.T) {
	fake := seeded()
	srv := httptest.NewServer(fake)
	defer srv.Close()
	cfg := Defaults()
	cfg.URL, cfg.Token, cfg.Site, cfg.Role = srv.URL, "secret", "opsanio-pool", "Server"
	var logs []string
	rep, err := Sync(context.Background(), cfg, Tags{}, Input{Snap: hpeBox()}, true, func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) })
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.writes) != 0 {
		t.Errorf("dry run wrote %v", fake.writes)
	}
	kinds := map[string]int{}
	for _, c := range rep.Changes {
		kinds[c.Object+" "+c.Action]++
	}
	if kinds["module install"] != 12 || kinds["module type create"] != 6 || kinds["module bay create"] != 12 {
		t.Errorf("plan %v", kinds)
	}
	all := strings.Join(logs, "\n")
	for _, want := range []string{"would install module Xeon Gold 6230 in bay CPU1", "would create module type Xeon Gold 6230: HPE"} {
		if !strings.Contains(all, want) && !strings.Contains(all, strings.Replace(want, ": HPE", ": Intel", 1)) {
			t.Errorf("dry run log without %q:\n%s", want, all)
		}
	}
}

func TestSyncDeviceTypeFromLibrary(t *testing.T) {
	fake := newFake("4.7.0")
	srv := httptest.NewServer(fake)
	defer srv.Close()
	cfg := Defaults()
	cfg.URL, cfg.Token, cfg.Site, cfg.Role = srv.URL, "secret", "opsanio-pool", "Server"
	_, err := Sync(context.Background(), cfg, Tags{}, Input{Snap: hpeBox()}, false, nil)
	if err == nil || !strings.Contains(err.Error(), "devicetype-library") || !strings.Contains(err.Error(), "ProLiant DL380 Gen10") {
		t.Fatalf("err %v", err)
	}
	if len(fake.all("dcim/devices")) != 0 || len(fake.all("dcim/device-types")) != 0 {
		t.Error("device or device type written without create_device_types")
	}
	// with the option: a minimal type with the SKU as part number
	cfg.CreateDeviceTypes = true
	if _, err := Sync(context.Background(), cfg, Tags{}, Input{Snap: hpeBox()}, false, nil); err != nil {
		t.Fatal(err)
	}
	dt := fake.all("dcim/device-types")
	if len(dt) != 1 || dt[0]["part_number"] != "868703-B21" || dt[0]["u_height"] != nil {
		t.Errorf("device type %v", dt)
	}
	// found by its part number too (the library's model name differs)
	fake2 := newFake("4.7.0")
	fake2.objs["dcim/manufacturers"] = map[int]obj{1: {"id": 1.0, "name": "HPE", "slug": "hpe"}}
	fake2.objs["dcim/device-types"] = map[int]obj{2: {"id": 2.0, "manufacturer": 1.0, "model": "ProLiant DL380 Gen10 (8SFF)", "slug": "hpe-dl380-g10-8sff", "part_number": "868703-B21"}}
	fake2.next = 10
	srv2 := httptest.NewServer(fake2)
	defer srv2.Close()
	cfg.URL, cfg.CreateDeviceTypes = srv2.URL, false
	if _, err := Sync(context.Background(), cfg, Tags{}, Input{Snap: hpeBox()}, false, nil); err != nil {
		t.Fatal(err)
	}
	if d := fake2.all("dcim/devices"); len(d) != 1 || id(d[0]["device_type"]) != 2 {
		t.Errorf("device %v", d)
	}
}

// A device made by hand before it had a serial number, with an IPMI
// interface from its type: adopted, given the serial, the BMC interface
// renamed iLO; inventory items an older Tyr wrote for CPUs and DIMMs go.
func TestSyncAdoptAndReplaceItems(t *testing.T) {
	fake := seeded()
	fake.objs["dcim/devices"] = map[int]obj{20: {"id": 20.0, "name": "srv01", "serial": "", "device_type": 7.0}}
	fake.objs["dcim/interfaces"] = map[int]obj{21: {"id": 21.0, "device": 20.0, "name": "IPMI", "mgmt_only": true, "type": "1000base-t"}}
	fake.objs["dcim/inventory-item-roles"] = map[int]obj{22: {"id": 22.0, "name": "CPU"}, 23: {"id": 23.0, "name": "Mainboard"}}
	fake.objs["dcim/inventory-items"] = map[int]obj{
		24: {"id": 24.0, "device": 20.0, "name": "CPU Proc 1", "role": 22.0, "discovered": true},
		25: {"id": 25.0, "device": 20.0, "name": "CPU by hand", "role": 22.0, "discovered": false},
		26: {"id": 26.0, "device": 20.0, "name": "Mainboard", "role": 23.0, "discovered": true},
	}
	fake.next = 30
	srv := httptest.NewServer(fake)
	defer srv.Close()
	cfg := Defaults()
	cfg.URL, cfg.Token, cfg.Site, cfg.Role = srv.URL, "secret", "opsanio-pool", "Server"
	rep, err := Sync(context.Background(), cfg, Tags{}, Input{Snap: hpeBox()}, false, nil)
	if err != nil || rep.Created || rep.DeviceID != 20 {
		t.Fatalf("%+v %v", rep, err)
	}
	if d := fake.all("dcim/devices"); len(d) != 1 || d[0]["serial"] != "CZ2D1234" {
		t.Errorf("devices %v", d)
	}
	if i := fake.objs["dcim/interfaces"][21]; i["name"] != "iLO" {
		t.Errorf("BMC interface %v", i)
	}
	items := fake.objs["dcim/inventory-items"]
	if items[24] != nil {
		t.Error("Tyr's CPU item kept although the CPU is a module now")
	}
	if items[25] == nil {
		t.Error("an item made by hand was deleted")
	}
	if items[26] == nil {
		t.Error("the mainboard item (no module) was deleted")
	}
}

func TestDriveDescLimit(t *testing.T) {
	life, hours, temp := 50.0, uint64(1), 30.0
	f := driveFacts{controller: strings.Repeat("C", 120), health: "OK", firmware: strings.Repeat("F", 40), life: &life, hours: &hours, temp: &temp, predicted: true}
	d := f.desc(960, "SSD")
	if len([]rune(d)) > 200 || !strings.Contains(d, "FAILURE PREDICTED") || !strings.Contains(d, "Life: 50%") || strings.Contains(d, "Temp:") {
		t.Errorf("desc %q", d)
	}
}

func TestBayNames(t *testing.T) {
	for in, want := range map[string]string{"PROC 1 DIMM 3": "P1-DIMM3", "Processor 2 DIMM 12": "P2-DIMM12", "DIMM_A1": "DIMM_A1", "CPU1 DIMM A1": "CPU1-DIMM-A1"} {
		if got := dimmBay(in); got != want {
			t.Errorf("dimmBay(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"1": "Slot1", "Slot 3": "Slot3", "PCIe Slot 4": "Slot4", "OCP 3.0": "OCP3.0"} {
		if got := slotBay(in); got != want {
			t.Errorf("slotBay(%q) = %q, want %q", in, got, want)
		}
	}
	if got := cpuModel("AMD EPYC 7543 32-Core Processor"); got != "EPYC 7543 32-Core" {
		t.Errorf("cpuModel %q", got)
	}
	if bmcName(&model.System{Vendor: "Dell Inc."}) != "iDRAC" || bmcName(&model.System{Vendor: "Lenovo"}) != "BMC" || bmcName(&model.System{Vendor: "HPE"}) != "iLO" {
		t.Error("bmcName")
	}
	if ifType(model.NIC{SpeedMbps: ip(10000), MaxSpeedMbps: ip(10000), Pluggable: true}) != "10gbase-x-sfpp" ||
		ifType(model.NIC{SpeedMbps: ip(10000), MaxSpeedMbps: ip(10000)}) != "10gbase-t" {
		t.Error("ifType for an empty SFP+ cage")
	}
}
