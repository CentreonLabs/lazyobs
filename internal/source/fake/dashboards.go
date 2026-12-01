package fake

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"time"

	"github.com/CentreonLabs/lazyobs/internal/obs"
	"github.com/CentreonLabs/lazyobs/internal/obs/dashboards"
)

// Dashboards is a synthetic dashboards source whose graphs are computed from
// the demo logs.
type Dashboards struct {
	logs *Logs
	// Latency, when set, delays every call to mimic the network.
	Latency time.Duration
}

var _ dashboards.Reader = (*Dashboards)(nil)

// NewDashboards returns demo dashboards over logs.
func NewDashboards(logs *Logs) *Dashboards { return &Dashboards{logs: logs} }

// graph is a demo graph, 4 grid rows high.
func graph(title string, x, y, w int, bars bool, qs ...dashboards.Query) dashboards.Widget {
	return dashboards.Widget{Type: dashboards.TypeGraph, Title: title, X: x, Y: y, W: w, H: 4, Bars: bars, Queries: qs}
}

func count(name, query, groupBy string) dashboards.Query {
	return dashboards.Query{Name: name, Datasource: dashboards.DatasourceLogs, Op: dashboards.OpCount, Query: query, GroupBy: groupBy}
}

func logList(title, query string, x, y, w, h int) dashboards.Widget {
	return dashboards.Widget{Type: dashboards.TypeLogs, Title: title, LogQuery: query, X: x, Y: y, W: w, H: h}
}

var demoDashboards = []dashboards.Dashboard{
	{
		Summary: dashboards.Summary{ID: "demo-shop", Name: "Shop overview", Folder: "Demo", Description: "Every service of the demo shop", Period: time.Hour},
		Widgets: []dashboards.Widget{
			{
				Type: dashboards.TypeText, Title: "About", X: 0, Y: 0, W: 8, H: 4,
				Text: "Demo shop\nFive services behind an API gateway.\n• an incident every 20 minutes\n• errors peak during incidents",
			},
			graph("Logs by service", 8, 0, 16, false, count("", "*", "service_name")),
			graph("Errors", 0, 4, 12, true, count("errors", "severity_text:ERROR", ""), count("fatal", "severity_text:FATAL", "")),
			logList("Latest errors", "severity_text:ERROR", 12, 4, 12, 4),
		},
	},
	{
		Summary: dashboards.Summary{ID: "demo-checkout", Name: "Checkout", Folder: "Demo", Description: "Cart and payment", Period: 3 * time.Hour},
		Widgets: []dashboards.Widget{
			graph("Checkout logs by level", 0, 0, 12, false, count("", "service_name:checkout", "severity_text")),
			graph("HTTP status codes", 12, 0, 12, true, count("", "service_name:checkout", "attributes.http.status_code")),
			logList("Checkout logs", "service_name:checkout", 0, 4, 24, 5),
		},
	},
	{
		Summary: dashboards.Summary{ID: "demo-auth", Name: "Authentication", Description: "Logins and tokens", Period: 24 * time.Hour},
		Widgets: []dashboards.Widget{
			graph("Auth activity", 0, 0, 24, false, count("logs", "service_name:auth", ""), count("warnings", "service_name:auth AND severity_text:WARN", "")),
			logList("Auth warnings", "service_name:auth AND severity_text:WARN", 0, 4, 24, 4),
		},
	},
}

// Dashboards implements dashboards.Reader.
func (d *Dashboards) Dashboards(ctx context.Context) ([]dashboards.Summary, error) {
	if err := wait(ctx, d.Latency); err != nil {
		return nil, err
	}
	out := make([]dashboards.Summary, 0, len(demoDashboards))
	for _, db := range demoDashboards {
		out = append(out, db.Summary)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Folder < out[j].Folder })
	return out, nil
}

// errNoDashboard is returned for an unknown dashboard ID.
var errNoDashboard = errors.New("dashboard not found")

// Dashboard implements dashboards.Reader.
func (d *Dashboards) Dashboard(ctx context.Context, id string) (dashboards.Dashboard, error) {
	if err := wait(ctx, d.Latency); err != nil {
		return dashboards.Dashboard{}, err
	}
	for _, db := range demoDashboards {
		if db.ID == id {
			return db, nil
		}
	}
	return dashboards.Dashboard{}, fmt.Errorf("%w: %s", errNoDashboard, id)
}

// maxMetricSeconds bounds the seconds generated per call; longer ranges are
// estimated from evenly spread samples.
const maxMetricSeconds = 4 * 3600

// Metrics implements dashboards.Reader over the demo logs, like the
// platform's aggregations: count-doc, or sum, avg, min, max of a field.
func (d *Dashboards) Metrics(ctx context.Context, q dashboards.Query, from, to time.Time, step time.Duration) ([]obs.Series, error) {
	if err := wait(ctx, d.Latency); err != nil {
		return nil, err
	}
	if q.Datasource != "" && q.Datasource != dashboards.DatasourceLogs {
		return nil, fmt.Errorf("fake: unsupported datasource %q", q.Datasource)
	}
	f, err := parseFilter(q.Query)
	if err != nil {
		return nil, err
	}
	op := q.Op
	switch op {
	case "", dashboards.OpCount:
		op = dashboards.OpCount
	case "sum", "avg", "min", "max":
	default:
		return nil, fmt.Errorf("fake: unsupported aggregation %q", q.Op)
	}
	step = max(step, time.Second).Truncate(time.Second)
	start := from.Truncate(step) // buckets are aligned, like the platform's
	n := int(to.Sub(start)/step) + 1
	first, last := start.Unix(), ceilSecond(to)
	stride := max((last-first)/maxMetricSeconds, 1)

	type acc struct{ sum, min, max, n float64 }
	groups := map[string][]acc{}
	for sec := first; sec < last; sec += stride {
		i := int((sec - first) / int64(step/time.Second))
		for _, r := range d.logs.recordsAt(sec) {
			if !f.match(r) {
				continue
			}
			group := ""
			if q.GroupBy != "" {
				v, ok := fieldValue(r, q.GroupBy)
				if !ok {
					continue
				}
				group = v
			}
			v := 1.0
			if op != dashboards.OpCount {
				s, ok := fieldValue(r, q.Field)
				if !ok {
					continue
				}
				if v, err = strconv.ParseFloat(s, 64); err != nil {
					continue
				}
			}
			if groups[group] == nil {
				groups[group] = make([]acc, n)
				for j := range groups[group] {
					groups[group][j].min, groups[group][j].max = math.Inf(1), math.Inf(-1)
				}
			}
			a := &groups[group][i]
			a.sum += v * float64(stride)
			a.n += float64(stride)
			a.min, a.max = min(a.min, v), max(a.max, v)
		}
	}

	names := make([]string, 0, len(groups))
	for g := range groups {
		names = append(names, g)
	}
	sort.Strings(names)
	series := make([]obs.Series, 0, len(names))
	for _, g := range names {
		s := obs.Series{Name: dashboards.SeriesName(q, g)}
		if q.GroupBy != "" {
			s.Labels = map[string]string{q.GroupBy: g}
		}
		for i, a := range groups[g] {
			var v float64
			switch {
			case op == dashboards.OpCount, op == "sum":
				v = a.sum
			case a.n == 0:
			case op == "avg":
				v = a.sum / a.n
			case op == "min":
				v = a.min
			case op == "max":
				v = a.max
			}
			s.Points = append(s.Points, obs.Point{Time: start.Add(time.Duration(i) * step), Value: v})
		}
		series = append(series, s)
	}
	return series, nil
}
