package storage

import (
	"testing"

	"github.com/dateo/tyr/internal/check"
	"github.com/dateo/tyr/internal/model"
)

// An idle (FREE) session of a Longhorn volume is info, not critical; a FREE
// session with I/O errors, or one that is not Longhorn's, stays critical.
func TestIdleLonghornSessionIsInfo(t *testing.T) {
	cases := []struct {
		name   string
		d      model.Disk
		code   string
		status model.Status
	}{
		{"idle longhorn", model.Disk{Name: "sdh", Remote: &model.RemoteDisk{Transport: "iscsi", State: "FREE", Longhorn: "pvc-1"}}, "iscsi_idle", model.StatusOK},
		{"longhorn with errors", model.Disk{Name: "sdl", KernelErrors: 3, Remote: &model.RemoteDisk{Transport: "iscsi", State: "FREE", Longhorn: "pvc-2"}}, "iscsi_session", model.StatusCrit},
		{"failed longhorn", model.Disk{Name: "sdm", Remote: &model.RemoteDisk{Transport: "iscsi", State: "FAILED", Longhorn: "pvc-3"}}, "iscsi_session", model.StatusCrit},
		{"free san", model.Disk{Name: "sdn", Remote: &model.RemoteDisk{Transport: "iscsi", State: "FREE", Target: "iqn.x"}}, "iscsi_session", model.StatusCrit},
	}
	for _, c := range cases {
		var h model.Header
		d := c.d
		diskFindings(&h, &d, check.DefaultDefaults())
		found := false
		for _, f := range h.Findings {
			if f.Code == c.code {
				found = true
				if f.Status != c.status {
					t.Errorf("%s: %s is %v, want %v", c.name, c.code, f.Status, c.status)
				}
			}
		}
		if !found {
			t.Errorf("%s: no %s in %+v", c.name, c.code, h.Findings)
		}
		if c.status == model.StatusOK && d.Status != model.StatusOK {
			t.Errorf("%s: disk status %v", c.name, d.Status)
		}
	}
}
