package storage

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/dateo/tyr/internal/collector/system"
	"github.com/dateo/tyr/internal/hostfs"
	"github.com/dateo/tyr/internal/model"
	"github.com/dateo/tyr/internal/source/crypt"
	"github.com/dateo/tyr/internal/source/kernellog"
)

// A read-only mount is a fault only with evidence. Immutable systems mount
// their root and state partitions read-only on purpose (Kairos: / on the
// active image, /run/initramfs/cos-state), so "ro" alone says nothing. The
// evidence: the kernel reported an error on the filesystem in this boot
// (ext4 "Remounting filesystem read-only", XFS shutting down, btrfs forced
// read-only), or - where read-only is not the design - the filesystem's own
// error counter.

// roFault matches a kernel message about a filesystem failing.
var roFault = regexp.MustCompile(`(?i)\berror\b|corrupt|shutting down|shutdown|forced read-?only|remounting filesystem read-only|aborted journal|aborting journal`)

// roByDesignMount are mountpoints read-only on purpose wherever they appear.
var roByDesignMount = map[string]bool{
	"/run/initramfs/cos-state": true, "/run/initramfs/live": true, "/run/rootfsbase": true,
	"/sysroot": true, "/usr": true,
}

// immutableOS are os-release IDs of systems whose root is read-only by design.
var immutableOS = map[string]bool{"kairos": true, "flatcar": true, "talos": true, "bottlerocket": true}

func readOnlyFindings(f hostfs.FS, out *model.Storage, h *model.Header, klog *kernellog.Log) {
	immutable := immutableSystem(f)
	for i := range out.Filesystems {
		fs := &out.Filesystems[i]
		if !fs.ReadOnly {
			continue
		}
		byDesign := roByDesignMount[fs.Mountpoint] || immutable && fs.Mountpoint == "/"
		cause := kernelFSError(klog, fsNames(f, fs.Source))
		if cause == "" && !byDesign && fs.Health != nil && fs.Health.Errors != nil && *fs.Health.Errors > 0 {
			cause = fmt.Sprintf("the filesystem recorded %d errors", *fs.Health.Errors)
		}
		if cause == "" {
			continue // read-only by design, or by the admin's choice
		}
		fs.ReadOnlyCause = cause
		fs.Status = model.StatusCrit
		h.Find(model.StatusCrit, "fs_read_only", fs.Mountpoint, "mountinfo",
			fmt.Sprintf("%s (%s) is mounted read-only after errors: %s", fs.Mountpoint, fs.FSType, cause))
	}
}

// immutableSystem reports an OS whose root is read-only by design: its
// os-release, or the cOS layout Kairos and Elemental boot from.
func immutableSystem(f hostfs.FS) bool {
	for _, p := range []string{"/etc/os-release", "/usr/lib/os-release"} {
		b, err := f.ReadFile(p)
		if err != nil {
			continue
		}
		kv := system.ParseOSRelease(b)
		if immutableOS[kv["ID"]] || kv["KAIROS_ID"] != "" || kv["ID"] == "fedora" && kv["VARIANT_ID"] == "coreos" {
			return true
		}
		break
	}
	return hostfs.Exists(f, "/run/cos") || hostfs.Exists(f, "/run/initramfs/cos-state")
}

// fsNames are the names the kernel uses for a filesystem's device: the
// kernel name (dm-0, md1, sda2) and the device node's (a mapper name).
func fsNames(f hostfs.FS, source string) []string {
	var names []string
	if d := crypt.DevName(f, source); d != "" {
		names = append(names, d)
	}
	if strings.HasPrefix(source, "/dev/") {
		if b := path.Base(source); b != "" && (len(names) == 0 || b != names[0]) {
			names = append(names, b)
		}
	}
	return names
}

// kernelFSError is the last kernel message of this boot that reports an
// error on one of the device names ("XFS (md1): ...", "EXT4-fs error
// (device sda2)", "BTRFS error (device dm-0)"), or "".
func kernelFSError(l *kernellog.Log, names []string) string {
	if l == nil || len(names) == 0 {
		return ""
	}
	alts := make([]string, len(names))
	for i, n := range names {
		alts[i] = regexp.QuoteMeta(n)
	}
	dev := regexp.MustCompile(`(?i)(?:EXT[234]-fs|XFS|BTRFS|F2FS|JFS|REISERFS)[^(]*\((?:device )?(?:` + strings.Join(alts, "|") + `)\)`)
	last := ""
	for _, e := range l.Recent {
		if dev.MatchString(e.Message) && roFault.MatchString(e.Message) {
			last = strings.TrimSpace(e.Message)
		}
	}
	return last
}
