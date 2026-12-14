package resourcesview

import "github.com/CentreonLabs/lazyobs/internal/obs/resources"

// State is what the resources view remembers across sessions.
type State struct {
	All           bool   `json:"all,omitempty"` // all resources, not only problems
	UnhandledOnly bool   `json:"unhandledOnly,omitempty"`
	Filter        string `json:"filter,omitempty"`
	Details       bool   `json:"details,omitempty"`
	Resource      string `json:"resource,omitempty"` // selected resource key
	UTC           bool   `json:"utc,omitempty"`
}

// Snapshot captures the state to save.
func (m *Model) Snapshot() State {
	return State{
		All: m.scope == resources.All, UnhandledOnly: m.unhandledOnly, Filter: m.filter,
		Details: m.detailOpen, Resource: m.Selected().Key(), UTC: m.utc,
	}
}

// Restore returns a view initialized from a saved state.
func Restore(opts Options, s State) *Model {
	m := New(opts)
	if s.All {
		m.scope = resources.All
	}
	m.unhandledOnly, m.filter, m.detailOpen, m.utc, m.restoreKey = s.UnhandledOnly, s.Filter, s.Details, s.UTC, s.Resource
	return m
}
