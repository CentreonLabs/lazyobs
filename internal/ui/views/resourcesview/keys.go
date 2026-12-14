package resourcesview

import (
	"charm.land/bubbles/v2/key"

	"github.com/CentreonLabs/lazyobs/internal/ui/keys"
)

type keyMap struct {
	keys.List
	Details, Close, Filter, Scope, Unhandled, Refresh, Copy, UTC key.Binding
	Submit, Cancel                                               key.Binding
}

func defaultKeys() keyMap {
	return keyMap{
		List:      keys.DefaultList(),
		Details:   key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "show/hide the details")),
		Close:     key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "hide the details / clear the filter")),
		Filter:    key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter by name or output")),
		Scope:     key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "problems only / all resources")),
		Unhandled: key.NewBinding(key.WithKeys("u"), key.WithHelp("u", "unhandled problems only (not acknowledged, not in downtime)")),
		Refresh:   key.NewBinding(key.WithKeys("r", "ctrl+r"), key.WithHelp("r", "refresh")),
		Copy:      key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "copy the output")),
		UTC:       key.NewBinding(key.WithKeys("z"), key.WithHelp("z", "local/UTC time")),

		Submit: key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "apply")),
		Cancel: key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel")),
	}
}

func (k keyMap) help() [][]key.Binding {
	return [][]key.Binding{
		{k.Details, k.Close, k.Filter, k.Scope, k.Unhandled},
		k.Bindings(),
		{k.Refresh, k.Copy, k.UTC},
	}
}
