package netbox

// Bays by kind, and the nodes of multi-node systems.
//
// The devicetype-library names bays its own way per maker: an HPE DL360
// Gen10 has "PCI-E Slot 1" (position "PCIe1") and "PSU Bay 1" ("PSU1"), a
// Supermicro node "CPU 1" and "P1-DIMMA1". Tyr compares bays by a key per
// kind, so its part lands in the type's bay instead of a second one.
//
// A multi-node system (Supermicro TwinPro, BigTwin) is a parent device
// type, the chassis with device bays "Node A" … and the power supplies, and
// a child type per node. Tyr finds or makes the chassis device by the
// chassis serial number all nodes share, puts the node into its bay and
// the power supplies into the chassis' bays.

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	pcieKey  = regexp.MustCompile(`(?i)^(?:pci-?e\s*(?:slot\s*)?|slot\s*)(\d+)$`)
	psuKey   = regexp.MustCompile(`(?i)^(?:psu|power\s*supply)\s*(?:bay\s*)?(\d+)$`)
	cpuKey   = regexp.MustCompile(`(?i)^(?:cpu|proc(?:essor)?|socket)\s*(\d+)$`)
	dimmKey  = regexp.MustCompile(`(?i)^(?:p(?:roc)?|cpu)\s*(\d+)[\s_-]*dimm[\s_-]*([a-z]*\d+)$`)
	driveKey = regexp.MustCompile(`(?i)^(?:drive|disk|hdd|ssd)\s*(?:bay\s*)?(\d+)$`)
	// the OCP / FlexibleLOM mezzanine: "OCP3", "OCP 3.0 Slot 10", "FlexLOM",
	// "Embedded ALOM / Flexible LOM"; not "Embedded LOM" (onboard)
	ocpKey = regexp.MustCompile(`(?i)\bocp|flex(?:ible)?\s*lom|\balom\b`)
	nodeRe = regexp.MustCompile(`(?i)^\s*(?:node\s*)?([a-h]|[1-8])\s*$`)
	nodeIn = regexp.MustCompile(`(?i)\bnode\s*([a-h]|[1-8])\b`)
)

// bayKey is a bay's identity by kind: "PCI-E Slot 1", "Slot1", "SLOT1" and
// "PCIe1" are "pcie:1"; "PSU Bay 2" and "PSU2" "psu:2"; "CPU 1" and "CPU1"
// "cpu:1"; "P1-DIMM3" and "PROC 1 DIMM 3" "dimm:1:3", "P1-DIMMA1" and
// "CPU1 DIMM A1" "dimm:1:a1"; "Drive3" "drive:3".
// Others compare without case, spaces, dashes and underscores.
func bayKey(name string) string {
	n := strings.TrimSpace(name)
	if n == "" {
		return ""
	}
	if ocpKey.MatchString(n) {
		return "ocp"
	}
	for _, k := range []struct {
		re   *regexp.Regexp
		kind string
	}{{pcieKey, "pcie"}, {psuKey, "psu"}, {cpuKey, "cpu"}, {dimmKey, "dimm"}, {driveKey, "drive"}} {
		if m := k.re.FindStringSubmatch(n); m != nil {
			return strings.ToLower(k.kind + ":" + strings.Join(m[1:], ":"))
		}
	}
	return normBay(n)
}

// bayIndex maps the keys of the bays' names and positions to their ids.
func bayIndex(bays []obj) map[string]int {
	out := map[string]int{}
	for _, b := range bays {
		for _, v := range []string{str(b["position"]), str(b["name"])} { // the name wins
			if k := bayKey(v); k != "" {
				out[k] = id(b["id"])
			}
		}
	}
	return out
}

// nodeKey: "Node A", "A", "node b", "Node 2" → "a", "b", "b"; "" when the
// text names no node.
func nodeKey(s string) string {
	m := nodeRe.FindStringSubmatch(s)
	if m == nil {
		m = nodeIn.FindStringSubmatch(s)
	}
	if m == nil {
		return ""
	}
	k := strings.ToLower(m[1])
	if k[0] >= '1' && k[0] <= '8' {
		k = string(rune('a' + k[0] - '1'))
	}
	return k
}

// choice reads a choice field: {"value": "child"} or "child".
func choice(v any) string {
	if m, ok := v.(obj); ok {
		return str(m["value"])
	}
	return str(v)
}

// chassisPart is the chassis' part number from the BMC's FRU.
func (s *syncer) chassisPart() string {
	if y := s.in.Snap.System; y != nil {
		for _, f := range y.FRUs {
			if p := clean(f.ChassisPart); p != "" {
				return p
			}
		}
	}
	return ""
}

// chassis puts a node of a multi-node system into its chassis: the chassis
// device found by its serial number or made, the node in its device bay.
func (s *syncer) chassis() error {
	if s.devTypeID <= 0 {
		return nil
	}
	dt, err := s.c.First(s.ctx, "/api/dcim/device-types/", q("id", fmt.Sprint(s.devTypeID)))
	if err != nil || dt == nil || choice(dt["subdevice_role"]) != "child" {
		return err
	}
	y := s.in.Snap.System
	serial := ""
	if y != nil {
		serial = clean(y.ChassisSerial)
	}
	if serial == "" {
		return fmt.Errorf("a node of a multi-node system (%s) without a chassis serial number: the chassis is left out", str(dt["model"]))
	}
	if strings.EqualFold(serial, s.serial) {
		return fmt.Errorf("the node's serial number is the chassis' (%s): the nodes cannot be told apart, the chassis is left out", serial)
	}
	found, err := s.c.List(s.ctx, "/api/dcim/devices/", q("serial", serial))
	if err != nil {
		return fmt.Errorf("find chassis %s: %w", serial, err)
	}
	var ch obj
	for _, d := range found {
		if id(d["id"]) != s.devID {
			if ch != nil {
				return fmt.Errorf("%d devices in NetBox have the chassis serial number %s: fix that first", len(found), serial)
			}
			ch = d
		}
	}
	if ch == nil {
		if ch, err = s.createChassis(serial, dt); err != nil || ch == nil {
			return err
		}
	} else {
		s.change("chassis", str(ch["name"]), "unchanged", "found by serial "+serial)
	}
	s.chassisID, s.chassisName = id(ch["id"]), str(ch["name"])
	s.nodeInBay()
	return nil
}

func (s *syncer) createChassis(serial string, node obj) (obj, error) {
	finds, what := chassisFinds(s.cfg.ChassisType, s.chassisPart(), str(node["model"]), str(node["slug"]))
	if len(finds) == 0 {
		return nil, fmt.Errorf("chassis %s: its device type is unknown (no chassis part number in the FRU): set chassis_type", serial)
	}
	var ct obj
	for _, f := range finds {
		o, err := s.c.First(s.ctx, "/api/dcim/device-types/", f)
		if err != nil {
			return nil, fmt.Errorf("chassis device type: %w", err)
		}
		if o != nil && choice(o["subdevice_role"]) == "parent" {
			ct = o
			break
		}
	}
	if ct == nil {
		return nil, fmt.Errorf("chassis %s: no parent device type with %s in NetBox: import the chassis type (…-CHASSIS) from the devicetype-library, "+
			"or write one (subdevice_role parent, a device bay per node), or set chassis_type", serial, what)
	}
	name := firstNonEmpty(s.cfg.ChassisName, serial)
	body := obj{"name": name, "device_type": id(ct["id"]), "site": id(s.dev["site"]), "serial": serial, "status": "active"}
	if s.c.AtLeast(3, 6) {
		body["role"] = id(s.dev["role"])
	} else {
		body["device_role"] = id(s.dev["device_role"])
	}
	if t := id(s.dev["tenant"]); t != 0 {
		body["tenant"] = t
	}
	o, err := s.c.Post(s.ctx, "/api/dcim/devices/", body)
	if err != nil {
		return nil, fmt.Errorf("create chassis %s: %w", name, err)
	}
	if str(o["name"]) == "" {
		o["name"] = name
	}
	s.change("chassis", name, "create", fmt.Sprintf("%s, serial %s", str(ct["model"]), serial))
	return o, nil
}

// chassisFinds are the lookups for a node's chassis type, and what they
// look for: chassis_type (model, slug or part number), else the FRU's
// chassis part number, else named after the node's type - model "<node
// model> Chassis" or slug "<node slug>-chassis", and the library's
// "<series>-CHASSIS" (SYS-220BT-HNTR → SYS-220BT-CHASSIS).
func chassisFinds(chassisType, part, nodeModel, nodeSlug string) ([]map[string][]string, string) {
	if chassisType != "" {
		return []map[string][]string{q("model", chassisType), q("slug", chassisType), q("part_number", chassisType)}, chassisType
	}
	if part != "" {
		return []map[string][]string{q("part_number", part)}, "part number " + part
	}
	var finds []map[string][]string
	names := []string{}
	if nodeModel != "" {
		finds = append(finds, q("model", nodeModel+" Chassis"))
		names = append(names, "model "+nodeModel+" Chassis")
		if i := strings.LastIndexByte(nodeModel, '-'); i > 0 {
			series := nodeModel[:i] + "-CHASSIS"
			finds = append(finds, q("model", series))
			names = append(names, series)
		}
	}
	if nodeSlug != "" {
		finds = append(finds, q("slug", nodeSlug+"-chassis"))
		names = append(names, "slug "+nodeSlug+"-chassis")
	}
	return finds, strings.Join(names, " or ")
}

// nodeInBay installs the node in the chassis' device bay: from --node-bay
// (node_bay), else SMBIOS' "Location In Chassis". Without either it stays
// out of the bay, with a note.
func (s *syncer) nodeInBay() {
	pos := s.cfg.NodeBay
	if pos == "" && s.in.Snap.System != nil {
		pos = s.in.Snap.System.NodePosition
	}
	key := nodeKey(pos)
	if key == "" {
		s.log("  ! %s: the node's position in chassis %s is unknown (SMBIOS: %q): give it with --node-bay \"Node A\" or node_bay; not installed",
			s.rep.Device, s.chassisName, pos)
		return
	}
	label := "Node " + strings.ToUpper(key)
	if s.chassisID < 0 { // a new chassis in a dry run
		s.change("device bay", s.chassisName+" "+label, "update", "install "+s.rep.Device)
		return
	}
	bays, err := s.c.List(s.ctx, "/api/dcim/device-bays/", q("device_id", fmt.Sprint(s.chassisID)))
	if err != nil {
		s.problem("device bays of %s: %v", s.chassisName, err)
		return
	}
	var bay obj
	for _, b := range bays {
		if id(b["installed_device"]) == s.devID && s.devID > 0 && nodeKey(str(b["name"])) != key {
			s.problem("%s is in bay %s of %s, its position says %s: left as it is", s.rep.Device, str(b["name"]), s.chassisName, label)
			return
		}
		if nodeKey(str(b["name"])) == key {
			bay = b
		}
	}
	switch {
	case bay == nil:
		s.problem("chassis %s has no device bay for %s", s.chassisName, label)
	case id(bay["installed_device"]) == s.devID && s.devID > 0:
		s.change("device bay", s.chassisName+" "+str(bay["name"]), "unchanged", s.rep.Device)
	case id(bay["installed_device"]) != 0:
		s.problem("bay %s of %s holds another device (id %d): %s not installed", str(bay["name"]), s.chassisName, id(bay["installed_device"]), s.rep.Device)
	default:
		if _, err := s.c.Patch(s.ctx, "/api/dcim/device-bays/", id(bay["id"]), obj{"installed_device": s.devID}); err != nil {
			s.problem("install %s in %s: %v", s.rep.Device, str(bay["name"]), err)
			return
		}
		s.change("device bay", s.chassisName+" "+str(bay["name"]), "update", "install "+s.rep.Device)
	}
}

// chassisPSUs puts the power supplies into the chassis' bays: the first
// node to report one installs it, the others leave an occupied bay alone.
func (s *syncer) chassisPSUs(psus []part) {
	if len(psus) == 0 {
		return
	}
	if s.chassisID < 0 {
		for _, p := range psus {
			s.change("module", p.model+" in bay "+p.bay+" of "+s.chassisName, "install", p.info())
		}
		return
	}
	bays, err := s.c.List(s.ctx, "/api/dcim/module-bays/", q("device_id", fmt.Sprint(s.chassisID)))
	if err != nil {
		s.problem("module bays of %s: %v", s.chassisName, err)
		return
	}
	mods, err := s.c.List(s.ctx, "/api/dcim/modules/", q("device_id", fmt.Sprint(s.chassisID)))
	if err != nil {
		s.problem("modules of %s: %v", s.chassisName, err)
		return
	}
	full := map[int]bool{}
	for _, m := range mods {
		full[id(m["module_bay"])] = true
	}
	idx := bayIndex(bays)
	for _, p := range psus {
		name := p.model + " in bay " + p.bay + " of " + s.chassisName
		bid, ok := idx[bayKey(p.bay)]
		if !ok {
			s.problem("chassis %s has no module bay for %s", s.chassisName, p.bay)
			continue
		}
		if full[bid] {
			s.change("module", name, "unchanged", "the bay is taken (installed by another node or by hand)")
			continue
		}
		mt, err := s.moduleType(p)
		if err != nil {
			s.problem("module type %s: %v", p.model, err)
			continue
		}
		body := obj{"device": s.chassisID, "module_bay": bid, "module_type": mt, "serial": trunc(p.serial, 50),
			"description": trunc(p.desc, 200), "status": "active", "replicate_components": false}
		if _, err := s.c.Post(s.ctx, "/api/dcim/modules/", body); err != nil {
			s.problem("module %s: %v", name, err)
			continue
		}
		full[bid] = true
		s.change("module", name, "install", p.info())
	}
}
