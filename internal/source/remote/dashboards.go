package remote

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/CentreonLabs/lazyobs/internal/api"
	"github.com/CentreonLabs/lazyobs/internal/obs"
	"github.com/CentreonLabs/lazyobs/internal/obs/dashboards"
)

// DashboardsAPI is the subset of the API client used by Dashboards.
type DashboardsAPI interface {
	ListDashboards(ctx context.Context) ([]api.DashboardItem, error)
	GetDashboard(ctx context.Context, id string) (api.Dashboard, error)
	QueryMetrics(ctx context.Context, datasource string, req api.MetricsRequest) ([]api.MetricsCurve, error)
}

// Dashboards reads the dashboards of the platform.
type Dashboards struct{ api DashboardsAPI }

var _ dashboards.Reader = (*Dashboards)(nil)

// NewDashboards returns a dashboards reader.
func NewDashboards(c DashboardsAPI) *Dashboards { return &Dashboards{api: c} }

// defaultPeriod is the range of dashboards whose period is absolute.
const defaultPeriod = time.Hour

// Dashboards implements dashboards.Reader, sorted by folder then name.
func (d *Dashboards) Dashboards(ctx context.Context) ([]dashboards.Summary, error) {
	items, err := d.api.ListDashboards(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]dashboards.Summary, 0, len(items))
	for _, it := range items {
		s := dashboards.Summary{
			ID: it.ID, Name: strings.TrimSpace(it.Name), Description: it.Description, Tags: it.Tags,
			Period: period(it.Period),
		}
		if it.Parent != nil {
			s.Folder = it.Parent.Name
		}
		out = append(out, s)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Folder != out[j].Folder {
			return out[i].Folder < out[j].Folder
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func period(raw json.RawMessage) time.Duration {
	if s, ok := api.PeriodSeconds(raw); ok {
		return time.Duration(s) * time.Second
	}
	return defaultPeriod
}

// Dashboard implements dashboards.Reader.
func (d *Dashboards) Dashboard(ctx context.Context, id string) (dashboards.Dashboard, error) {
	raw, err := d.api.GetDashboard(ctx, id)
	if err != nil {
		return dashboards.Dashboard{}, err
	}
	out := dashboards.Dashboard{Summary: dashboards.Summary{
		ID: raw.ID, Name: strings.TrimSpace(raw.Name), Description: raw.Description, Tags: raw.Tags, Period: period(raw.Period),
	}}
	for _, w := range raw.Content.Widgets {
		out.Widgets = append(out.Widgets, widget(w))
	}
	return out, nil
}

// widget converts a widget; parts that cannot be read are left empty, so
// the widget still shows (with what it lacks).
func widget(w api.DashboardWidget) dashboards.Widget {
	c := w.Options.Common
	out := dashboards.Widget{
		Type: c.WidgetType, Title: c.Title, Description: c.Description,
		X: w.StartX, Y: w.StartY, W: w.Width, H: w.Height,
	}
	switch c.WidgetType {
	case dashboards.TypeGraph:
		var qs []api.WidgetQuery
		_ = json.Unmarshal(w.Options.Queries, &qs)
		for _, q := range qs {
			o := q.Datasource.Options
			out.Queries = append(out.Queries, dashboards.Query{
				Name: q.Name, Datasource: q.Datasource.ID, Op: o.Op, Field: deref(o.Field), Query: o.Query, GroupBy: deref(o.GroupBy),
			})
		}
		var opts struct {
			DisplayType string `json:"displayType"`
		}
		_ = json.Unmarshal(w.Options.Options, &opts)
		out.Bars = opts.DisplayType == "bar"
	case dashboards.TypeLogs:
		var q struct {
			Query string `json:"query"`
		}
		_ = json.Unmarshal(w.Options.Queries, &q)
		out.LogQuery = q.Query
	case dashboards.TypeText:
		var opts struct {
			Text string `json:"text"`
		}
		_ = json.Unmarshal(w.Options.Options, &opts)
		out.Text = richText(opts.Text)
	}
	return out
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// lexicalNode is a node of the rich text editor's document.
type lexicalNode struct {
	Type     string        `json:"type"`
	Text     string        `json:"text"`
	Children []lexicalNode `json:"children"`
}

// richText turns the editor's JSON document into plain text, one line per
// paragraph, heading or list item. Text that is not such a document is
// returned as is.
func richText(s string) string {
	var doc struct {
		Root *lexicalNode `json:"root"`
	}
	if json.Unmarshal([]byte(s), &doc) != nil || doc.Root == nil {
		return strings.TrimSpace(s)
	}
	var b strings.Builder
	var walk func(n lexicalNode)
	walk = func(n lexicalNode) {
		switch n.Type {
		case "text":
			b.WriteString(n.Text)
			return
		case "linebreak":
			b.WriteByte('\n')
			return
		case "listitem":
			b.WriteString("• ")
		}
		for _, c := range n.Children {
			walk(c)
		}
		switch n.Type {
		case "paragraph", "heading", "quote", "listitem", "code":
			b.WriteByte('\n')
		}
	}
	walk(*doc.Root)
	return strings.TrimSpace(b.String())
}

// Metrics implements dashboards.Reader.
func (d *Dashboards) Metrics(ctx context.Context, q dashboards.Query, from, to time.Time, step time.Duration) ([]obs.Series, error) {
	op := q.Op
	if op == "" {
		op = dashboards.OpCount
	}
	req := api.MetricsRequest{
		Op: op, Query: q.Query, GroupBy: q.GroupBy,
		Period: api.AlertPeriod{Start: from, End: to}, IntervalSeconds: max(int(step/time.Second), 1),
	}
	if op != dashboards.OpCount {
		req.Field = q.Field
	}
	ds := q.Datasource
	if ds == "" {
		ds = dashboards.DatasourceLogs
	}
	curves, err := d.api.QueryMetrics(ctx, ds, req)
	if err != nil {
		return nil, err
	}
	out := make([]obs.Series, 0, len(curves))
	for _, c := range curves {
		group := curveGroup(c.Attributes)
		s := obs.Series{Name: dashboards.SeriesName(q, group)}
		if group != "" && q.GroupBy != "" {
			s.Labels = map[string]string{q.GroupBy: group}
		}
		for i, ms := range c.Times {
			if i < len(c.Data) {
				s.Points = append(s.Points, obs.Point{Time: time.UnixMilli(ms), Value: c.Data[i]})
			}
		}
		out = append(out, s)
	}
	return out, nil
}

// curveGroup reads the group of a curve from its [[field, value]] attributes.
func curveGroup(raw json.RawMessage) string {
	var pairs [][]any
	if len(raw) == 0 || json.Unmarshal(raw, &pairs) != nil {
		return ""
	}
	var vals []string
	for _, p := range pairs {
		if len(p) == 2 {
			vals = append(vals, fmt.Sprint(p[1]))
		}
	}
	return strings.Join(vals, ", ")
}
