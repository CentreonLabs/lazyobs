package dashview

import (
	"slices"
	"time"

	"github.com/CentreonLabs/lazyobs/internal/obs"
)

// State is what the dashboards view remembers across sessions.
type State struct {
	Filter    string `json:"filter,omitempty"`
	Dashboard string `json:"dashboard,omitempty"` // open dashboard ID
	// Range is the time range of the open dashboard; its period when zero.
	Range time.Duration `json:"range,omitempty"`
	UTC   bool          `json:"utc,omitempty"`
}

// Snapshot captures the state to save.
func (m *Model) Snapshot() State {
	s := State{Filter: m.filter, UTC: m.utc}
	if m.dash != nil {
		s.Dashboard = m.dash.ID
		if m.rng.Last != defaultRange(m.dash.Period) {
			s.Range = m.rng.Last
		}
	}
	return s
}

// Restore returns a view initialized from a saved state; the dashboard opens
// again once the list is read.
func Restore(opts Options, s State) *Model {
	m := New(opts)
	m.filter, m.utc, m.openID = s.Filter, s.UTC, s.Dashboard
	if slices.Contains(ranges, s.Range) {
		m.rng, m.keepRange = obs.Last(s.Range), true
	}
	return m
}
