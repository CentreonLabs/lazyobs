// Package dashboards is the dashboards domain: dashboards made of widgets
// (graphs of metrics computed from logs, log lists, text) laid out on a grid.
package dashboards

import (
	"context"
	"time"

	"github.com/CentreonLabs/lazyobs/internal/obs"
)

// GridColumns is the width of the layout grid of the platform.
const GridColumns = 24

// Summary describes a dashboard in a listing.
type Summary struct {
	ID          string
	Name        string
	Description string
	Folder      string // empty at the root
	Tags        []string
	// Period is the default time range, ending now.
	Period time.Duration
}

// Dashboard is a dashboard with its widgets.
type Dashboard struct {
	Summary
	Widgets []Widget
}

// Widget types known to lazyobs; others are shown as unsupported.
const (
	TypeGraph = "metrics-graph"
	TypeLogs  = "log-viewer"
	TypeText  = "generic-text"
)

// Widget is a tile of a dashboard. X, Y, W and H place it on the grid
// (GridColumns wide, rows of arbitrary height).
type Widget struct {
	Type        string
	Title       string
	Description string
	X, Y, W, H  int

	// Queries are the series of a graph.
	Queries []Query
	// Bars draws a graph as bars instead of lines.
	Bars bool
	// LogQuery filters the logs of a log list.
	LogQuery string
	// Text is the content of a text widget, as plain text.
	Text string
}

// Query computes series from the documents of a datasource.
type Query struct {
	Name       string
	Datasource string // e.g. centreon-log
	Op         string // count-doc, sum, avg, min, max
	Field      string // the aggregated field, unless Op is count-doc
	Query      string // Quickwit query filtering the documents
	GroupBy    string // one series per value of this field, when set
}

// Datasource and aggregation names of the platform.
const (
	DatasourceLogs = "centreon-log"
	OpCount        = "count-doc"
)

// Reader reads dashboards and the data of their widgets.
type Reader interface {
	Dashboards(ctx context.Context) ([]Summary, error)
	Dashboard(ctx context.Context, id string) (Dashboard, error)
	// Metrics computes the series of a graph query over [from, to), one
	// point per step.
	Metrics(ctx context.Context, q Query, from, to time.Time, step time.Duration) ([]obs.Series, error)
}

// SeriesName names a series of a query: the query name, the group value
// when the query is grouped, or both.
func SeriesName(q Query, group string) string {
	switch {
	case group == "" && q.Name == "":
		return q.Op
	case group == "":
		return q.Name
	case q.Name == "":
		return group
	}
	return q.Name + " · " + group
}
