package dashview

import (
	"charm.land/bubbles/v2/key"

	"github.com/CentreonLabs/lazyobs/internal/ui/keys"
)

type keyMap struct {
	keys.List
	Open, Back, Filter, Next, Prev, Range, Refresh, Copy, UTC key.Binding
	Submit, Cancel                                            key.Binding
}

func defaultKeys() keyMap {
	return keyMap{
		List:    keys.DefaultList(),
		Open:    key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "open the dashboard / the logs of a widget")),
		Back:    key.NewBinding(key.WithKeys("esc", "backspace"), key.WithHelp("esc", "back to the list / clear the filter")),
		Filter:  key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter dashboards by name")),
		Next:    key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab/j", "next widget")),
		Prev:    key.NewBinding(key.WithKeys("shift+tab"), key.WithHelp("shift+tab/k", "previous widget")),
		Range:   key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "time range: 15m, 1h, 3h, 6h, 12h, 24h, 7d")),
		Refresh: key.NewBinding(key.WithKeys("r", "ctrl+r"), key.WithHelp("r", "refresh")),
		Copy:    key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "copy the widget query")),
		UTC:     key.NewBinding(key.WithKeys("z"), key.WithHelp("z", "local/UTC time")),

		Submit: key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "apply")),
		Cancel: key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel")),
	}
}

func (k keyMap) help() [][]key.Binding {
	return [][]key.Binding{
		{k.Open, k.Back, k.Filter, k.Next, k.Prev},
		k.Bindings(),
		{k.Range, k.Refresh, k.Copy, k.UTC},
	}
}
