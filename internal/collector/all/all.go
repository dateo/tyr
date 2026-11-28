// Package all lists the implemented collectors.
package all

import (
	"github.com/dateo/tyr/internal/collector"
	"github.com/dateo/tyr/internal/collector/accel"
	"github.com/dateo/tyr/internal/collector/cpu"
	"github.com/dateo/tyr/internal/collector/events"
	"github.com/dateo/tyr/internal/collector/memory"
	"github.com/dateo/tyr/internal/collector/network"
	"github.com/dateo/tyr/internal/collector/power"
	"github.com/dateo/tyr/internal/collector/storage"
	"github.com/dateo/tyr/internal/collector/system"
	"github.com/dateo/tyr/internal/model"
)

// Collectors returns every implemented collector.
func Collectors() []collector.Collector {
	return []collector.Collector{system.New(), cpu.New(), memory.New(), storage.New(), power.New(), network.New(), accel.New(), events.New()}
}

// Implemented reports whether a module has a collector yet.
func Implemented(id model.ModuleID) bool {
	for _, c := range Collectors() {
		if c.ID() == id {
			return true
		}
	}
	return false
}

// Select returns the collectors for the given modules (System is always
// included because the header and summary need it).
func Select(ids []model.ModuleID) []collector.Collector {
	want := map[model.ModuleID]bool{model.ModSystem: true}
	for _, id := range ids {
		want[id] = true
	}
	var out []collector.Collector
	for _, c := range Collectors() {
		if want[c.ID()] {
			out = append(out, c)
		}
	}
	return out
}
