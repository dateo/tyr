package netbox

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dateo/tyr/internal/model"
)

func TestVirtualMachine(t *testing.T) {
	for _, c := range []struct {
		virt, vendor, product, want string
	}{
		{"kvm", "QEMU", "Standard PC (Q35 + ICH9, 2009)", "QEMU/KVM"},
		{"none", "Supermicro", "AS -2115GT-HNTR", ""},
		{"", "HPE", "ProLiant DL325 Gen10 Plus", ""},
		{"", "QEMU", "Ubuntu 24.04 PC (Q35 + ICH9, 2009)", "QEMU/KVM"}, // a snapshot without the field
		{"", "VMware, Inc.", "VMware7,1", "VMware"},
		{"", "Microsoft Corporation", "Virtual Machine", "Hyper-V"},
		{"", "Microsoft Corporation", "Surface Laptop", ""},
		{"", "OpenStack Foundation", "OpenStack Nova", "OpenStack"},
		{"", "Amazon EC2", "m5.metal", ""},
		{"vmware", "", "", "VMware"},
		{"container", "Dell Inc.", "PowerEdge R650", "container"},
		{"vm", "", "", "a hypervisor"},
	} {
		sn := &model.Snapshot{Virtualization: c.virt, System: &model.System{Vendor: c.vendor, Product: c.product}}
		if got := VirtualMachine(sn); got != c.want {
			t.Errorf("%q %q %q: %q, want %q", c.virt, c.vendor, c.product, got, c.want)
		}
	}
	if VirtualMachine(nil) != "" || VirtualMachine(&model.Snapshot{}) != "" {
		t.Error("an empty snapshot is no VM")
	}
}

// A virtual machine is left out before NetBox is asked anything: no
// manufacturer "QEMU", no device type; --allow-vm writes it as before.
func TestSyncSkipsVirtualMachine(t *testing.T) {
	snap := fixtureSnap(t, "server-healthy")
	snap.Hostname = "opsanio-degustator-gun-a0-opsanio-001"
	snap.Virtualization = "kvm"
	snap.System.Vendor, snap.System.Product = "QEMU", "Ubuntu 24.04 PC (Q35 + ICH9, 2009)"

	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Error(w, "no", http.StatusTeapot)
	}))
	defer srv.Close()
	cfg := Defaults()
	cfg.URL, cfg.Token, cfg.Site, cfg.Role = srv.URL, "secret", "Lab", "Server"
	for _, dry := range []bool{true, false} {
		var logs []string
		logf := func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }
		rep, err := Sync(context.Background(), cfg, Tags{}, Input{Snap: snap}, dry, logf)
		if err != nil || rep == nil || rep.Skipped != "virtual machine (QEMU/KVM)" || rep.DryRun != dry {
			t.Fatalf("dry %v: %+v, %v", dry, rep, err)
		}
		want := "opsanio-degustator-gun-a0-opsanio-001 is a virtual machine (QEMU/KVM): not a device - nothing written"
		if len(logs) != 1 || logs[0] != want {
			t.Fatalf("dry %v: log %q", dry, logs)
		}
	}
	if calls != 0 {
		t.Fatalf("a VM reached NetBox (%d requests)", calls)
	}

	fake := newFake("4.3.2")
	fsrv := httptest.NewServer(fake)
	defer fsrv.Close()
	cfg.URL, cfg.AllowVM, cfg.CreateDeviceTypes = fsrv.URL, true, true
	var logs []string
	rep, err := Sync(context.Background(), cfg, Tags{}, Input{Snap: snap}, false, func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) })
	if err != nil || rep.Skipped != "" || !rep.Created {
		t.Fatalf("allow_vm: %+v, %v\n%s", rep, err, strings.Join(logs, "\n"))
	}
}
