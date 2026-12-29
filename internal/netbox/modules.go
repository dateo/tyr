package netbox

// Field-replaceable parts as NetBox modules, as NetBox recommends from 4.3
// on ("Modeling servers", docs/best-practices/modeling-servers.md):
// processors, memory, drives, expansion cards (NICs, RAID/HBA in a slot)
// and power supplies are modules in the device's module bays; their module
// types carry a module type profile (CPU, Memory, Hard disk, Expansion
// card) with its attributes. Inventory items are deprecated since 4.3:
// those Tyr wrote for a part that is now a module are deleted.

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/dateo/tyr/internal/model"
	"github.com/dateo/tyr/internal/source/pci"
)

// part is one component written as a module.
type part struct {
	cat     string // the inventory category it replaces: cpu, dimm, disk, raid_drive, nic, raid_controller, psu
	bay     string // module bay name
	profile string // module type profile; "" none (required attributes unknown)
	vendor  string // manufacturer, as NetBox keeps it
	model   string
	partNo  string
	serial  string
	desc    string
	attrs   obj
	failed  bool
	ports   []string // an expansion card's interfaces, in port order
	key     string   // a card's PCI bus:device ("3b:00") or a controller's inventory location
}

func (p part) info() string {
	var out []string
	for _, v := range []string{p.vendor, p.model, p.profile} {
		if v != "" {
			out = append(out, v)
		}
	}
	if p.serial != "" {
		out = append(out, "S/N "+p.serial)
	}
	if p.desc != "" {
		out = append(out, p.desc)
	}
	if p.failed {
		out = append(out, "FAILED")
	}
	return strings.Join(out, " · ")
}

// modulesOn: modules are written (NetBox 4.3+, the option on).
func (s *syncer) modulesOn() bool { return s.cfg.Modules && s.c != nil && s.c.AtLeast(4, 3) }

// isUSBNIC: the BMC's host interface (iLO/iDRAC "Virtual NIC" over USB)
// and other USB network adapters - not a port of the server.
func isUSBNIC(n model.NIC) bool {
	switch n.Driver {
	case "cdc_ether", "rndis_host", "cdc_ncm", "r8152", "ax88179_178a", "asix":
		return true
	}
	return false
}

var (
	ghzRe      = regexp.MustCompile(`(?i)@\s*([\d.]+)\s*GHz`)
	cpuNoise   = regexp.MustCompile(`(?i)\((r|tm)\)|\bcpu\b|\bprocessor\b|@.*$`)
	spaces     = regexp.MustCompile(`\s+`)
	digits     = regexp.MustCompile(`\d+`)
	bareDIMM   = regexp.MustCompile(`(?i)^\s*dimm[\s_-]*([a-z]+\d+)\s*$`)
	bankSocket = regexp.MustCompile(`(?i)^\s*p(\d+)_`)
	aiomPart   = regexp.MustCompile(`(?i)^AOC-A`) // Supermicro AIOM (OCP 3.0) cards: AOC-ATG-i2TM, AOC-A25G-…
	hpeDIMM    = regexp.MustCompile(`(?i)^\s*proc(?:essor)?\s*(\d+)\s*dimm\s*(\d+)\s*$`)
	slotRe     = regexp.MustCompile(`(?i)\bslot\s*(\d+)`)
	bayRe      = regexp.MustCompile(`(?i)\bbay\s*(\d+)`)
	sizeTB     = regexp.MustCompile(`(?i)([\d.]+)\s*(TB|GB)`)
	memClasses = map[string]bool{"DDR3": true, "DDR4": true, "DDR5": true}
)

// cpuModel: "Intel(R) Xeon(R) Gold 6430 CPU @ 2.10GHz" → "Xeon Gold 6430",
// the name the devicetype-library uses.
func cpuModel(v string) string {
	m := strings.TrimSpace(spaces.ReplaceAllString(cpuNoise.ReplaceAllString(v, " "), " "))
	for _, pre := range []string{"Intel ", "AMD "} {
		m = strings.TrimPrefix(m, pre)
	}
	return m
}

func cpuGHz(name string, base, max *float64) float64 {
	if m := ghzRe.FindStringSubmatch(name); m != nil {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			return v
		}
	}
	for _, p := range []*float64{base, max} {
		if p != nil && *p > 0 {
			return math.Round(*p/10) / 100
		}
	}
	return 0
}

// dimmBay: "PROC 1 DIMM 3" → "P1-DIMM3"; a Supermicro "DIMMA1" with bank
// "P0_Node0_Channel0_Dimm0" (socket 0) → "P1-DIMMA1", as its library types
// name the bay; others with their spaces as dashes.
func dimmBay(loc, bank string) string {
	if m := hpeDIMM.FindStringSubmatch(loc); m != nil {
		return "P" + m[1] + "-DIMM" + m[2]
	}
	if m := bareDIMM.FindStringSubmatch(loc); m != nil {
		if b := bankSocket.FindStringSubmatch(bank); b != nil {
			n, _ := strconv.Atoi(b[1])
			return fmt.Sprintf("P%d-DIMM%s", n+1, strings.ToUpper(m[1]))
		}
	}
	return trunc(strings.Trim(spaces.ReplaceAllString(strings.TrimSpace(loc), "-"), "-"), 64)
}

// slotBay: the firmware's slot name as a bay: "3" → "Slot3", "Slot 3" → "Slot3".
func slotBay(name string) string {
	name = strings.TrimSpace(name)
	if _, err := strconv.Atoi(name); err == nil {
		return "Slot" + name
	}
	if m := slotRe.FindStringSubmatch(name); m != nil {
		return "Slot" + m[1]
	}
	return trunc(spaces.ReplaceAllString(name, ""), 64)
}

func lastNumber(s string) int {
	all := digits.FindAllString(s, -1)
	if len(all) == 0 {
		return -1
	}
	n, _ := strconv.Atoi(all[len(all)-1])
	return n
}

func diskType(kind, iface, media string) string {
	switch strings.ToLower(firstNonEmpty(kind, media)) {
	case "nvme":
		return "NVME"
	case "ssd":
		return "SSD"
	case "hdd":
		return "HD"
	}
	if strings.EqualFold(iface, "nvme") {
		return "NVME"
	}
	return ""
}

func gbOf(text string) int {
	m := sizeTB.FindStringSubmatch(text)
	if m == nil {
		return 0
	}
	v, _ := strconv.ParseFloat(m[1], 64)
	if strings.EqualFold(m[2], "TB") {
		v *= 1000
	}
	return int(math.Round(v))
}

// partVendor is a part's manufacturer: its own (or the one its model tells,
// e.g. Samsung for MZ7KH960HAJR), else the system's - an OEM part such as
// an HPE drive "MK000960GWXFH" reports none. "" when neither is known.
func (s *syncer) partVendor(vendor, model string) string {
	if v := Manufacturer(vendor, model); v != "" {
		return v
	}
	if y := s.in.Snap.System; y != nil {
		return Manufacturer(y.Vendor, "")
	}
	return ""
}

// ocpCard tells whether the card in a numbered slot ("10" on a DL325
// Gen10 Plus) sits in the OCP / FlexibleLOM mezzanine: the BMC's device
// inventory lists it (by serial, else by the slot's number) at such a
// location ("OCP 3.0 Slot 10"). Without that evidence the slot stays a
// bay of its own.
func (s *syncer) ocpCard(slot, serial string) bool {
	y := s.in.Snap.System
	if y == nil {
		return false
	}
	n := lastNumber(slot)
	for _, d := range y.Devices {
		if !ocpKey.MatchString(d.Location) {
			continue
		}
		if serial != "" && strings.EqualFold(clean(d.Serial), serial) {
			return true
		}
		if serial == "" || clean(d.Serial) == "" {
			if n >= 0 && lastNumber(d.Location) == n {
				return true
			}
		}
	}
	return false
}

// parts lists the components written as modules (cached: estimate, items
// and modules all need it).
func (s *syncer) parts() []part {
	if s.partsDone {
		return s.partList
	}
	s.partsDone = true
	snap := s.in.Snap
	var out []part
	if x := snap.CPU; x != nil {
		for i, k := range x.Sockets {
			if k.Populated != nil && !*k.Populated {
				continue
			}
			name := firstNonEmpty(strings.TrimSpace(k.Version), x.Model)
			a := obj{}
			if x.Arch != "" {
				a["architecture"] = x.Arch
			}
			if g := cpuGHz(name, x.BaseFreqMHz, k.MaxSpeedMHz); g > 0 {
				a["speed"] = g
			}
			desc := ""
			if k.Cores != nil {
				a["cores"] = *k.Cores
				if k.Threads != nil {
					desc = fmt.Sprintf("%d cores / %d threads", *k.Cores, *k.Threads)
				}
			}
			out = append(out, part{cat: "cpu", bay: fmt.Sprintf("CPU%d", i+1), profile: "CPU",
				vendor: s.partVendor(x.Vendor, name), model: firstNonEmpty(cpuModel(name), "CPU"),
				partNo: clean(k.PartNumber), serial: clean(k.Serial), desc: desc, attrs: a, failed: k.Status == model.StatusCrit})
		}
	}
	if x := snap.Memory; x != nil {
		for _, d := range x.DIMMs {
			if !d.Populated || d.SizeBytes == 0 {
				continue
			}
			size := int(d.SizeBytes >> 30)
			class := strings.ToUpper(strings.TrimSpace(d.Type))
			p := part{cat: "dimm", bay: dimmBay(d.Locator, d.BankLocator), partNo: clean(d.PartNumber), serial: clean(d.Serial),
				failed: d.Status == model.StatusCrit}
			p.model = firstNonEmpty(p.partNo, strings.TrimSpace(fmt.Sprintf("%dGB %s %s", size, d.Type, d.FormFactor)))
			p.vendor = s.partVendor(d.Manufacturer, p.model)
			if memClasses[class] { // the profile requires class and size
				p.profile, p.attrs = "Memory", obj{"class": class, "size": size}
				if d.SpeedMTs != nil && *d.SpeedMTs > 0 {
					p.attrs["data_rate"] = *d.SpeedMTs
				}
				if d.ECC != nil {
					p.attrs["ecc"] = *d.ECC
				}
			}
			p.desc = strings.TrimSpace(fmt.Sprintf("%d GB %s", size, d.Type))
			out = append(out, p)
		}
	}
	out = append(out, s.driveParts()...)
	out = append(out, s.cardParts()...)
	if y := snap.System; y != nil {
		for i, p := range y.PSUs {
			if !p.Present {
				continue
			}
			n := lastNumber(p.Location)
			if n < 0 {
				n = i + 1
			}
			desc := ""
			if p.MaxWatts != nil {
				desc = fmt.Sprintf("%.0f W", *p.MaxWatts)
			}
			mdl := firstNonEmpty(strings.TrimSpace(p.Model), strings.TrimSpace(p.Name), strings.TrimSpace("Power supply "+desc))
			// No profile: "Power supply" requires the input current and
			// voltage, which SMBIOS does not tell.
			out = append(out, part{cat: "psu", bay: fmt.Sprintf("PSU%d", n), vendor: s.partVendor(p.Manufacturer, mdl),
				model: mdl, serial: clean(p.Serial), desc: desc, failed: snap.PSUStatus(p) == model.StatusCrit})
		}
	}
	s.partList = out
	return out
}

// driveParts: the drives the host sees (no USB, no remote volumes, no
// empty readers) and those only a RAID controller sees. The bay number comes
// from the controller's slot ("252:3", "1I:1:3") or the disk's location
// ("… bay 3"); drives without one follow in serial number order.
func (s *syncer) driveParts() []part {
	st := s.in.Snap.Storage
	if st == nil {
		return nil
	}
	slotOf, ctrlOf := map[string]string{}, map[string]string{}
	for _, c := range st.Controllers {
		for _, p := range c.PDs {
			if k := strings.ToUpper(strings.TrimSpace(p.Serial)); k != "" {
				slotOf[k], ctrlOf[k] = p.Slot, c.Model
			}
		}
	}
	type drive struct {
		p    part
		slot string
	}
	var ds []drive
	seen := map[string]bool{}
	for _, d := range st.Disks {
		if d.Remote != nil || d.Kind == "usb" || d.Interface == "usb" || d.Kind == "virtual" || d.SizeBytes == 0 {
			continue
		}
		key := strings.ToUpper(strings.TrimSpace(d.Serial))
		seen[key] = true
		t := diskType(d.Kind, d.Interface, "")
		a := obj{"size": int(math.Round(float64(d.SizeBytes) / 1e9))}
		if t != "" {
			a["type"] = t
		}
		if t == "HD" && d.RotationRPM != nil && *d.RotationRPM > 0 {
			a["speed"] = *d.RotationRPM
		}
		slot := slotOf[key]
		if slot == "" {
			if m := bayRe.FindStringSubmatch(d.Location); m != nil {
				slot = m[1]
			}
		}
		mdl := firstNonEmpty(strings.TrimSpace(d.Model), "Disk")
		ds = append(ds, drive{p: part{cat: "disk", profile: "Hard disk", vendor: s.partVendor(d.Vendor, mdl),
			model: mdl, serial: clean(d.Serial), attrs: a, failed: d.Status == model.StatusCrit,
			desc: diskDesc(d, t, a["size"].(int), ctrlOf[key])}, slot: slot})
	}
	for _, c := range st.Controllers {
		for _, p := range c.PDs {
			key := strings.ToUpper(strings.TrimSpace(p.Serial))
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			gb := int(math.Round(float64(p.SizeBytes) / 1e9))
			if gb == 0 {
				gb = gbOf(p.SizeText)
			}
			if gb == 0 {
				continue
			}
			t := diskType("", p.Interface, p.Media)
			a := obj{"size": gb}
			if t != "" {
				a["type"] = t
			}
			mdl := firstNonEmpty(strings.TrimSpace(p.Model), "Disk")
			f := driveFacts{controller: c.Model, health: p.State, firmware: p.Firmware, temp: p.TempCelsius,
				hours: p.PowerOnHours, life: p.LifeLeftPercent, status: p.Status, predicted: p.FailurePredicted}
			ds = append(ds, drive{p: part{cat: "raid_drive", profile: "Hard disk", vendor: s.partVendor("", mdl),
				model: mdl, serial: clean(p.Serial), attrs: a, failed: p.Status == model.StatusCrit,
				desc: f.desc(gb, t)}, slot: p.Slot})
		}
	}
	used := map[string]bool{}
	var rest []int
	for i := range ds {
		n := lastNumber(ds[i].slot)
		if n < 0 {
			rest = append(rest, i)
			continue
		}
		name := fmt.Sprintf("Drive%d", n)
		if used[strings.ToLower(name)] { // two cages with a bay 3: the full slot
			name = trunc("Drive-"+strings.NewReplacer(":", "-", " ", "").Replace(ds[i].slot), 64)
		}
		used[strings.ToLower(name)] = true
		ds[i].p.bay = name
	}
	sort.SliceStable(rest, func(a, b int) bool { return ds[rest[a]].p.serial < ds[rest[b]].p.serial })
	n := 0
	for _, i := range rest {
		for used[strings.ToLower(fmt.Sprintf("drive%d", n))] {
			n++
		}
		ds[i].p.bay = fmt.Sprintf("Drive%d", n)
		used[strings.ToLower(ds[i].p.bay)] = true
	}
	out := make([]part, 0, len(ds))
	for _, d := range ds {
		out = append(out, d.p)
	}
	return out
}

// driveFacts is what the module description of a drive tells beside its
// size and type: "960 GB SSD | Controller: … | Health: OK | Firmware: … |
// Life: 87% | Power-on: 12345h | Temp: 31C | Status: OK", and
// "FAILURE PREDICTED" when SMART or the controller predicts a failure.
// Other tools (anketa) read these fields; they are updated on every run.
type driveFacts struct {
	controller, health, firmware string
	temp                         *float64
	hours                        *uint64
	life                         *float64 // percent of the rated endurance left
	status                       model.Status
	predicted                    bool
}

func diskDesc(d model.Disk, typ string, gb int, ctrl string) string {
	f := driveFacts{controller: ctrl, firmware: d.Firmware, temp: d.TempCelsius, status: d.Status}
	if f.controller == "" { // "controller (driver) · port · bay"
		f.controller, _, _ = strings.Cut(d.Location, " · ")
	}
	if m := d.SMART; m != nil {
		f.hours = m.PowerOnHours
		if m.WearPercentUsed != nil {
			left := math.Max(0, 100-*m.WearPercentUsed)
			f.life = &left
		}
		switch {
		case m.Passed != nil && !*m.Passed:
			f.health, f.predicted = "FAILED", true
		case m.SelfTestFailed:
			f.health = "self-test failed"
		case m.Passed != nil:
			f.health = "OK"
		}
	}
	return f.desc(gb, typ)
}

// desc keeps to NetBox's 200 characters: the least important fields go
// first (temperature, power-on hours, firmware, controller …).
func (f driveFacts) desc(gb int, typ string) string {
	type field struct {
		text string
		rank int // lower: kept longer
	}
	var fs []field
	add := func(rank int, label, v string) {
		if v = strings.TrimSpace(v); v != "" {
			fs = append(fs, field{label + ": " + strings.ReplaceAll(v, "|", "/"), rank})
		}
	}
	add(4, "Controller", f.controller)
	add(1, "Health", f.health)
	add(5, "Firmware", f.firmware)
	if f.life != nil {
		add(3, "Life", fmt.Sprintf("%.0f%%", *f.life))
	}
	if f.hours != nil {
		add(6, "Power-on", fmt.Sprintf("%dh", *f.hours))
	}
	if f.temp != nil {
		add(7, "Temp", fmt.Sprintf("%.0fC", *f.temp))
	}
	if f.status != model.StatusUnknown {
		add(2, "Status", f.status.String())
	}
	if f.predicted {
		fs = append(fs, field{"FAILURE PREDICTED", 0})
	}
	head := strings.TrimSpace(fmt.Sprintf("%d GB %s", gb, typ))
	for drop := 8; ; drop-- {
		parts := []string{head}
		for _, x := range fs {
			if x.rank < drop {
				parts = append(parts, x.text)
			}
		}
		if out := strings.Join(parts, " | "); len([]rune(out)) <= 200 || drop == 0 {
			return trunc(out, 200)
		}
	}
}

// cardParts: network cards and RAID controllers/HBAs in a PCIe slot. A
// network card is one with a physical slot or its own serial number (VPD);
// onboard ports stay interfaces of the device.
func (s *syncer) cardParts() []part {
	var out []part
	if nw := s.in.Snap.Network; nw != nil {
		byCard := map[string][]model.NIC{}
		var order []string
		for _, n := range nw.Interfaces {
			if n.Kind != "physical" || n.PCIAddress == "" || isUSBNIC(n) {
				continue
			}
			k := strings.TrimPrefix(pci.SlotKey(n.PCIAddress), "0000:")
			if byCard[k] == nil {
				order = append(order, k)
			}
			byCard[k] = append(byCard[k], n)
		}
		for _, k := range order {
			ports := byCard[k]
			sort.Slice(ports, func(a, b int) bool { return ports[a].PCIAddress < ports[b].PCIAddress })
			var slot, serial, partNo string
			width := 0
			for _, n := range ports {
				slot = firstNonEmpty(slot, n.PCISlot)
				serial = firstNonEmpty(serial, clean(n.Serial))
				partNo = firstNonEmpty(partNo, clean(n.PartNumber))
				width = max(width, n.PCIeWidth)
			}
			aiom := aiomPart.MatchString(partNo)
			if slot == "" && serial == "" && !aiom {
				continue // onboard
			}
			bay := "PCIe-" + k
			if slot != "" {
				bay = slotBay(slot)
				if s.ocpCard(slot, serial) {
					bay = "OCP"
				}
			}
			if aiom { // in the OCP slot, which the firmware often does not name
				bay = "OCP"
			}
			p := part{cat: "nic", bay: bay, profile: "Expansion card", key: k, serial: serial, partNo: partNo,
				model: firstNonEmpty(strings.TrimSpace(ports[0].Model), "Network card"), attrs: obj{}}
			p.vendor = s.partVendor(ports[0].Vendor, p.model)
			if width > 0 {
				p.attrs["connector_type"] = fmt.Sprintf("PCIe x%d", width)
			}
			var speeds []string
			for _, n := range ports {
				p.ports = append(p.ports, n.Name)
				p.failed = p.failed || n.Status == model.StatusCrit
				if n.MaxSpeedMbps != nil && *n.MaxSpeedMbps > 0 {
					speeds = append(speeds, fmt.Sprintf("%dG", *n.MaxSpeedMbps/1000))
				}
			}
			p.desc = fmt.Sprintf("%d ports", len(ports))
			if len(speeds) > 0 {
				p.desc += " " + speeds[0]
			}
			out = append(out, p)
		}
	}
	if st := s.in.Snap.Storage; st != nil {
		for _, c := range st.Controllers {
			m := slotRe.FindStringSubmatch(c.Location)
			if m == nil {
				continue // embedded: stays an inventory item
			}
			mdl := firstNonEmpty(strings.TrimSpace(c.Model), "Storage controller")
			out = append(out, part{cat: "raid_controller", bay: "Slot" + m[1], profile: "Expansion card", model: mdl,
				vendor: s.partVendor("", mdl), serial: clean(c.Serial), attrs: obj{},
				key: strings.TrimSpace(fmt.Sprintf("controller %d %s", c.Index, c.Location)), failed: c.Status == model.StatusCrit})
		}
	}
	return out
}

// moduled reports whether an inventory component is written as a module
// (and so is no inventory item).
func (s *syncer) moduled(c model.Component) bool {
	if !s.modulesOn() {
		return false
	}
	switch c.Category {
	case "cpu", "dimm", "psu":
		return true
	case "disk", "raid_drive":
		k := strings.ToUpper(clean(c.Serial))
		for _, p := range s.parts() {
			if (p.cat == "disk" || p.cat == "raid_drive") && k != "" && strings.EqualFold(p.serial, k) {
				return true
			}
		}
	case "nic", "raid_controller":
		loc := strings.TrimSpace(c.Location)
		if c.Category == "nic" { // "3b:00" (a card's ports merged) or "ens1f0 3b:00.0"
			if i := strings.LastIndexByte(loc, ' '); i >= 0 {
				loc = loc[i+1:]
			}
			loc = pci.SlotKey(loc)
		}
		for _, p := range s.parts() {
			if p.cat == c.Category && p.key == loc {
				return true
			}
		}
	}
	return false
}

// normBay compares bay names without case, spaces, dashes and
// underscores ("CPU-1" is "cpu1"); bayKey also knows the kinds of bays.
func normBay(s string) string {
	return strings.ToLower(strings.NewReplacer(" ", "", "-", "", "_", "").Replace(s))
}

func (s *syncer) profile(name string) int {
	if name == "" {
		return 0
	}
	if v, ok := s.profiles[name]; ok {
		return v
	}
	o, err := s.c.First(s.ctx, "/api/dcim/module-type-profiles/", q("name", name))
	v := 0
	if err != nil {
		s.problem("module type profile %s: %v", name, err)
	} else if o == nil {
		s.log("  module type profile %s is not in NetBox: module types without it", name)
	} else {
		v = id(o["id"])
	}
	s.profiles[name] = v
	return v
}

// moduleType finds a module type by manufacturer and model, else creates it
// with its profile and attributes. An existing type is left as it is: it may
// come from the devicetype-library, and other devices share it.
func (s *syncer) moduleType(p part) (int, error) {
	mid, err := s.manufacturer(p.vendor)
	if err != nil {
		return 0, err
	}
	key := fmt.Sprintf("%d|%s", mid, strings.ToLower(p.model))
	if v, ok := s.mtypes[key]; ok {
		return v, nil
	}
	o, err := s.c.First(s.ctx, "/api/dcim/module-types/", q("manufacturer_id", fmt.Sprint(mid), "model", p.model))
	if err != nil {
		return 0, err
	}
	if o != nil {
		s.mtypes[key] = id(o["id"])
		return id(o["id"]), nil
	}
	body := obj{"manufacturer": mid, "model": trunc(p.model, 100)}
	if p.partNo != "" {
		body["part_number"] = trunc(p.partNo, 50)
	}
	detail := p.vendor
	if pid := s.profile(p.profile); pid != 0 {
		body["profile"] = pid
		if len(p.attrs) > 0 {
			body["attributes"] = p.attrs
		}
		detail += ", profile " + p.profile + attrText(p.attrs)
	}
	o, err = s.c.Post(s.ctx, "/api/dcim/module-types/", body)
	if err != nil {
		return 0, err
	}
	s.change("module type", p.model, "create", detail)
	s.mtypes[key] = id(o["id"])
	return id(o["id"]), nil
}

func attrText(a obj) string {
	if len(a) == 0 {
		return ""
	}
	keys := make([]string, 0, len(a))
	for k := range a {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s %v", k, a[k]))
	}
	return " (" + strings.Join(parts, ", ") + ")"
}

// modules writes the parts: each in its bay (made when the device type
// has none of that name), its module type found or made; then the cards'
// ports onto their module.
func (s *syncer) modules() error {
	parts := s.parts()
	if s.chassisID != 0 { // a node: its power supplies are the chassis'
		var own, psus []part
		for _, p := range parts {
			if p.cat == "psu" {
				psus = append(psus, p)
			} else {
				own = append(own, p)
			}
		}
		s.chassisPSUs(psus)
		parts = own
	}
	if len(parts) == 0 {
		return nil
	}
	var bays, mods []obj
	if !s.newDevice() {
		var err error
		if bays, err = s.c.List(s.ctx, "/api/dcim/module-bays/", q("device_id", fmt.Sprint(s.devID))); err != nil {
			return err
		}
		if mods, err = s.c.List(s.ctx, "/api/dcim/modules/", q("device_id", fmt.Sprint(s.devID))); err != nil {
			return err
		}
	} else if s.devTypeID > 0 {
		// a dry run for a device not made yet: NetBox will make its bays
		// from the type's templates, so match against those
		tpl, err := s.c.List(s.ctx, "/api/dcim/module-bay-templates/", q("device_type_id", fmt.Sprint(s.devTypeID)))
		if err != nil {
			return err
		}
		for _, t := range tpl {
			bays = append(bays, obj{"id": float64(s.c.madeUpID()), "name": t["name"], "position": t["position"]})
		}
	}
	bayID := bayIndex(bays) // by kind: "PCI-E Slot 1" is Slot1, "PSU Bay 2" PSU2
	nameOf := map[int]string{}
	for _, b := range bays {
		nameOf[id(b["id"])] = str(b["name"])
	}
	inBay, bySerial := map[int]obj{}, map[string]obj{}
	for _, m := range mods {
		inBay[id(m["module_bay"])] = m
		if sn := strings.ToUpper(str(m["serial"])); sn != "" {
			bySerial[sn] = m
		}
	}
	taken := map[int]bool{}
	var installed, failed int
	for _, p := range parts {
		bid, ok := bayID[bayKey(p.bay)]
		if !ok {
			o, err := s.c.Post(s.ctx, "/api/dcim/module-bays/", obj{"device": s.devID, "name": p.bay, "position": p.bay})
			if err != nil {
				s.problem("module bay %s: %v", p.bay, err)
				s.modFailed[p.cat] = true
				continue
			}
			bid = id(o["id"])
			bayID[bayKey(p.bay)] = bid
			s.change("module bay", p.bay, "create", "")
		}
		mt, err := s.moduleType(p)
		if err != nil {
			s.problem("module type %s: %v", p.model, err)
			s.modFailed[p.cat] = true
			continue
		}
		body := obj{"module_bay": bid, "module_type": mt, "serial": trunc(p.serial, 50), "description": trunc(p.desc, 200)}
		if s.cfg.MarkFailed && p.failed {
			body["status"] = "failed"
			failed++
		}
		cur := inBay[bid]
		if cur == nil && p.serial != "" { // moved from another bay
			if m := bySerial[strings.ToUpper(p.serial)]; m != nil && !taken[id(m["id"])] {
				cur = m
			}
		}
		if cur != nil && taken[id(cur["id"])] {
			cur = nil
		}
		name := p.model + " in bay " + p.bay
		if n := nameOf[bid]; n != "" && n != p.bay {
			name = p.model + " in bay " + n + " (" + p.bay + ")"
		}
		var mid int
		if cur == nil {
			if _, ok := body["status"]; !ok {
				body["status"] = "active"
			}
			body["device"], body["replicate_components"] = s.devID, false
			o, err := s.c.Post(s.ctx, "/api/dcim/modules/", body)
			if err != nil {
				s.problem("module %s: %v", name, err)
				s.modFailed[p.cat] = true
				continue
			}
			mid = id(o["id"])
			installed++
			s.change("module", name, "install", p.info())
		} else {
			mid = id(cur["id"])
			if s.cfg.MarkFailed && !p.failed && str(nested(cur, "status", "value")) == "failed" {
				body["status"] = "active"
			}
			if ch := changes(cur, body); len(ch) > 0 {
				if _, err := s.c.Patch(s.ctx, "/api/dcim/modules/", mid, ch); err != nil {
					s.problem("module %s: %v", name, err)
					s.modFailed[p.cat] = true
					continue
				}
				s.change("module", name, "update", describeChanges(ch))
			} else {
				s.change("module", name, "unchanged", p.info())
			}
		}
		taken[mid] = true
		if len(p.ports) > 0 && s.cfg.Interfaces {
			s.portsOnModule(p, mid)
		}
	}
	s.log("modules: %d parts, %d installed%s", len(parts), installed,
		map[bool]string{true: fmt.Sprintf(", %d marked failed", failed)}[failed > 0])
	return nil
}

// portsOnModule puts a card's interfaces on its module, labelled
// "<bay>-port<N>"; the names stay the kernel's.
func (s *syncer) portsOnModule(p part, mid int) {
	for i, port := range p.ports {
		iid, ok := s.ifaceIDs[port]
		if !ok {
			continue
		}
		want := obj{"module": mid, "label": trunc(fmt.Sprintf("%s-port%d", p.bay, i+1), 64)}
		ch := want
		if cur := s.ifaces[port]; cur != nil {
			ch = changes(cur, want)
		}
		if len(ch) == 0 {
			continue
		}
		if _, err := s.c.Patch(s.ctx, "/api/dcim/interfaces/", iid, ch); err != nil {
			s.problem("interface %s on module %s: %v", port, p.bay, err)
			continue
		}
		s.change("interface", port, "update", "on the module in bay "+p.bay+", label "+str(want["label"]))
	}
}

// dropModuledItems deletes the inventory items Tyr wrote (discovered, of
// Tyr's roles) for parts that are modules now - only for categories whose
// modules were all written. It returns the items that are left.
func (s *syncer) dropModuledItems(existing []obj) []obj {
	if !s.modulesOn() || len(s.parts()) == 0 {
		return existing
	}
	left := make([]obj, 0, len(existing))
	roleCat := map[string]string{}
	for _, c := range []string{"cpu", "dimm", "psu", "disk", "raid_drive", "nic", "raid_controller"} {
		roleCat[roleName(c)] = c
	}
	have := map[string]bool{}
	for _, p := range s.parts() {
		have[p.cat] = true
	}
	removed := 0
	for _, e := range existing {
		cat, ok := roleCat[str(nested(e, "role", "name"))]
		if !ok || e["discovered"] != true || s.modFailed[cat] || !have[cat] ||
			!s.moduled(model.Component{Category: cat, Serial: str(e["serial"]), Location: str(e["label"])}) {
			left = append(left, e)
			continue
		}
		if err := s.c.Delete(s.ctx, "/api/dcim/inventory-items/", id(e["id"])); err != nil {
			s.problem("remove inventory item %s: %v", str(e["name"]), err)
			left = append(left, e)
			continue
		}
		removed++
		s.change("inventory item", str(e["name"]), "delete", "now a module")
	}
	if removed > 0 {
		s.log("inventory items: %d replaced by modules", removed)
	}
	return left
}
