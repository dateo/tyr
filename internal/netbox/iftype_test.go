package netbox

import (
	"testing"

	"github.com/dateo/tyr/internal/model"
)

// A port whose link is down and that tells no link modes takes the type
// of its sibling on the same card; a transceiver tells the speed of an
// otherwise silent cage; a lone port without anything stays "other".
func TestIfTypesLinkDown(t *testing.T) {
	ql := func(name, addr string, up bool) model.NIC {
		n := model.NIC{Name: name, Kind: "physical", PCIAddress: addr, Vendor: "QLogic Corp.", Model: "FastLinQ QL41000 Series 10/25/40/50GbE Controller"}
		if up {
			n.SpeedMbps, n.MaxSpeedMbps, n.Pluggable = ip(10000), ip(10000), true
		}
		return n
	}
	other := ql("ens2f1", "0000:41:00.1", false)
	other.Model = "another card"
	nics := []model.NIC{
		ql("ens10f0", "0000:c6:00.0", true),
		ql("ens10f1", "0000:c6:00.1", false), // bond member, link down
		ql("ens3f1", "0000:81:00.1", false),  // its sibling is missing
		other,
		ql("ens2f0", "0000:41:00.0", true), // same device, other model: no sibling
		{Name: "ens4f0", Kind: "physical", PCIAddress: "0000:a1:00.0", Pluggable: true,
			Module: &model.Transceiver{Identifier: "SFP28", Type: "25G Base-SR"}},
		{Name: "ens5f0", Kind: "physical", PCIAddress: "0000:a2:00.0", Module: &model.Transceiver{Identifier: "QSFP28"}},
	}
	got := ifTypes(nics)
	for name, want := range map[string]string{
		"ens10f0": "10gbase-x-sfpp", "ens10f1": "10gbase-x-sfpp", "ens3f1": "other", "ens2f1": "other",
		"ens4f0": "25gbase-x-sfp28", "ens5f0": "100gbase-x-qsfp28",
	} {
		if got[name] != want {
			t.Errorf("%s: %s, want %s", name, got[name], want)
		}
	}
	for s, want := range map[string]int{"10G Base-SR SFP+": 10000, "25GBASE-CR": 25000, "1000BASE-SX SFP": 1000, "SFP+": 10000, "QSFP+": 40000, "SFP": 0} {
		if v := transceiverSpeed(s); v != want {
			t.Errorf("transceiverSpeed(%q) = %d, want %d", s, v, want)
		}
	}
}
