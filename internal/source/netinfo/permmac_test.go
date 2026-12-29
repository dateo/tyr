package netinfo

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dateo/tyr/internal/hostfs"
)

// A bond gives its members its own address; the member's burnt-in one is
// in bonding_slave/perm_hwaddr and is what identifies the port.
func TestBondMemberPermMAC(t *testing.T) {
	root := t.TempDir()
	put := func(p, v string) {
		p = filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(v+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("sys/class/net/ens10f0/address", "26:8c:0e:b7:7c:6a")
	put("sys/class/net/ens10f0/bonding_slave/perm_hwaddr", "26:8c:0e:b7:7c:6a") // the active member: the same
	put("sys/class/net/ens10f1/address", "26:8c:0e:b7:7c:6a")
	put("sys/class/net/ens10f1/bonding_slave/perm_hwaddr", "34:80:0d:5e:aa:11")
	put("sys/class/net/eno1/address", "3c:ec:ef:10:00:01")
	by := map[string]Iface{}
	for _, x := range ReadIfaces(hostfs.New(root)) {
		by[x.Name] = x
	}
	if p := by["ens10f1"].PermMAC; p != "34:80:0d:5e:aa:11" {
		t.Errorf("ens10f1 perm %q", p)
	}
	if p := by["ens10f0"].PermMAC + by["eno1"].PermMAC; p != "" {
		t.Errorf("perm where the address is the port's own: %q", p)
	}
}

func TestParsePermAddr(t *testing.T) {
	if got := ParsePermAddr([]byte("Permanent address: 34:80:0D:5E:AA:11\n")); got != "34:80:0D:5E:AA:11" {
		t.Errorf("%q", got)
	}
	for _, c := range []struct{ perm, mac, want string }{
		{"34:80:0D:5E:AA:11", "26:8c:0e:b7:7c:6a", "34:80:0d:5e:aa:11"},
		{"26:8C:0E:B7:7C:6A", "26:8c:0e:b7:7c:6a", ""},
		{"00:00:00:00:00:00", "26:8c:0e:b7:7c:6a", ""},
		{"", "26:8c:0e:b7:7c:6a", ""},
	} {
		if got := PermMAC(c.perm, c.mac); got != c.want {
			t.Errorf("PermMAC(%q, %q) = %q, want %q", c.perm, c.mac, got, c.want)
		}
	}
}
