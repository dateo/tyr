package netbox

import (
	"strings"

	"github.com/dateo/tyr/internal/model"
)

// virtNames names what the collector's virtualization check found
// (sysfs.DetectVirt): the snapshot's "virtualization" field.
var virtNames = map[string]string{
	"kvm": "QEMU/KVM", "vmware": "VMware", "hyperv": "Hyper-V", "oracle": "VirtualBox",
	"xen": "Xen", "amazon": "Amazon EC2", "google": "Google Compute Engine",
	"parallels": "Parallels", "container": "container", "vm": "a hypervisor",
}

// VirtualMachine names the hypervisor when the snapshot is of a virtual
// machine or a container, else "". A virtual machine is no device in NetBox:
// its hypervisor's DMI data ("QEMU", "Standard PC (Q35 + ICH9, 2009)") would
// make a manufacturer and a device type of what is no hardware, and a VM's
// place is virtualization > virtual machines, in its cluster.
//
// It reads the virtualization the collector found and, for snapshots
// without it, the system's DMI vendor and product.
func VirtualMachine(sn *model.Snapshot) string {
	if sn == nil {
		return ""
	}
	if v := strings.ToLower(strings.TrimSpace(sn.Virtualization)); v != "" && v != "none" {
		if n, ok := virtNames[v]; ok {
			return n
		}
		return v
	}
	if sn.System == nil {
		return ""
	}
	vendor := strings.ToLower(sn.System.Vendor)
	product := strings.ToLower(sn.System.Product)
	has := func(s string, subs ...string) bool {
		for _, x := range subs {
			if strings.Contains(s, x) {
				return true
			}
		}
		return false
	}
	switch {
	case has(vendor, "qemu", "bochs") || has(product, "kvm", "qemu", "bochs"):
		return "QEMU/KVM"
	case has(vendor, "vmware"):
		return "VMware"
	case has(vendor, "innotek") || has(product, "virtualbox"):
		return "VirtualBox"
	case has(vendor, "xen"):
		return "Xen"
	case has(vendor, "microsoft") && has(product, "virtual machine"):
		return "Hyper-V"
	case has(product, "openstack nova") || has(vendor, "openstack"):
		return "OpenStack"
	case has(vendor, "cloud hypervisor") || has(product, "cloud hypervisor"):
		return "Cloud Hypervisor"
	case has(vendor, "amazon ec2") && !has(product, "metal"):
		return "Amazon EC2"
	case has(vendor, "google") && has(product, "compute engine"):
		return "Google Compute Engine"
	}
	return ""
}
