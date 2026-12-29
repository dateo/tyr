package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dateo/tyr/internal/hostfs"
	"github.com/dateo/tyr/internal/model"
	"github.com/dateo/tyr/internal/source/kernellog"
)

func roRoot(t *testing.T, files map[string]string) hostfs.FS {
	t.Helper()
	root := t.TempDir()
	for p, c := range files {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return hostfs.New(root)
}

func roRun(f hostfs.FS, klog *kernellog.Log, fss ...model.Filesystem) *model.Storage {
	out := &model.Storage{Filesystems: fss}
	readOnlyFindings(f, out, &out.Header, klog)
	return out
}

func errs(n uint64) *model.FSHealth { return &model.FSHealth{Errors: &n} }

// Kairos mounts / (the active image, ext2) and its state partition read-only
// on purpose: no finding, even with an old error count on the state partition.
func TestReadOnlyByDesignKairos(t *testing.T) {
	f := roRoot(t, map[string]string{
		"etc/os-release":                "NAME=\"Ubuntu\"\nID=ubuntu\nKAIROS_ID=kairos\n",
		"run/initramfs/cos-state/.keep": "",
	})
	out := roRun(f, &kernellog.Log{},
		model.Filesystem{Mountpoint: "/", Source: "/dev/disk/by-label/COS_ACTIVE", FSType: "ext2", ReadOnly: true, Status: model.StatusOK},
		model.Filesystem{Mountpoint: "/run/initramfs/cos-state", Source: "/dev/sda2", FSType: "ext4", ReadOnly: true, Health: errs(2), Status: model.StatusOK})
	if len(out.Findings) != 0 {
		t.Fatalf("findings on a by-design read-only system: %+v", out.Findings)
	}
	for _, fs := range out.Filesystems {
		if fs.Status != model.StatusOK || fs.ReadOnlyCause != "" {
			t.Errorf("%s: %s %q", fs.Mountpoint, fs.Status, fs.ReadOnlyCause)
		}
	}
	// the cOS layout alone tells it, without os-release
	f = roRoot(t, map[string]string{"run/cos/.keep": ""})
	if out := roRun(f, nil, model.Filesystem{Mountpoint: "/", Source: "/dev/loop0", FSType: "ext2", ReadOnly: true}); len(out.Findings) != 0 {
		t.Fatalf("cOS root: %+v", out.Findings)
	}
}

// A read-only mount the admin chose, without any error: no finding.
func TestReadOnlyWithoutEvidence(t *testing.T) {
	f := roRoot(t, map[string]string{"etc/os-release": "ID=ubuntu\n"})
	out := roRun(f, &kernellog.Log{Recent: []kernellog.Entry{{Message: "EXT4-fs (sdb1): mounted filesystem ro with ordered data mode"}}},
		model.Filesystem{Mountpoint: "/srv/archive", Source: "/dev/sdb1", FSType: "ext4", ReadOnly: true, Health: errs(0)})
	if len(out.Findings) != 0 {
		t.Fatalf("%+v", out.Findings)
	}
}

// ext4 remounted read-only after an error in this boot: critical, with the
// kernel's message as the evidence; another device's error does not count.
func TestReadOnlyAfterError(t *testing.T) {
	f := roRoot(t, map[string]string{"etc/os-release": "ID=ubuntu\n"})
	klog := &kernellog.Log{Recent: []kernellog.Entry{
		{Message: "EXT4-fs error (device sdc1): ext4_find_entry:1658: inode #2: comm ls: reading directory lblock 0"},
		{Message: "EXT4-fs error (device sdb1): ext4_journal_check_start:83: comm kworker: Detected aborted journal"},
		{Message: "EXT4-fs (sdb1): Remounting filesystem read-only"},
	}}
	out := roRun(f, klog,
		model.Filesystem{Mountpoint: "/data", Source: "/dev/sdb1", FSType: "ext4", ReadOnly: true},
		model.Filesystem{Mountpoint: "/other", Source: "/dev/sdd1", FSType: "ext4", ReadOnly: true})
	if len(out.Findings) != 1 || out.Findings[0].Status != model.StatusCrit || out.Findings[0].Subject != "/data" ||
		!strings.HasSuffix(out.Findings[0].Message, "after errors: EXT4-fs (sdb1): Remounting filesystem read-only") {
		t.Fatalf("%+v", out.Findings)
	}
	if out.Filesystems[0].Status != model.StatusCrit || out.Filesystems[1].Status == model.StatusCrit {
		t.Errorf("status %s / %s", out.Filesystems[0].Status, out.Filesystems[1].Status)
	}
	// without a kernel message, the filesystem's own error counter is the
	// evidence - where read-only is not the design
	out = roRun(f, nil, model.Filesystem{Mountpoint: "/data", Source: "/dev/sdb1", FSType: "ext4", ReadOnly: true, Health: errs(4)})
	if len(out.Findings) != 1 || !strings.HasSuffix(out.Findings[0].Message, "the filesystem recorded 4 errors") {
		t.Fatalf("%+v", out.Findings)
	}
	// a kernel error on a by-design read-only mount is still a fault
	out = roRun(roRoot(t, map[string]string{"etc/os-release": "ID=kairos\n"}),
		&kernellog.Log{Recent: []kernellog.Entry{{Message: "EXT4-fs error (device sda2): htree_dirblock_to_tree: bad entry"}}},
		model.Filesystem{Mountpoint: "/run/initramfs/cos-state", Source: "/dev/sda2", FSType: "ext4", ReadOnly: true})
	if len(out.Findings) != 1 {
		t.Fatalf("kernel error on cos-state: %+v", out.Findings)
	}
}
