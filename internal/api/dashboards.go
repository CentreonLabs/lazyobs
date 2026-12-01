package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
)

// DashboardItem is a dashboard in a listing.
type DashboardItem struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Tags        []string        `json:"tags"`
	Period      json.RawMessage `json:"period"` // see PeriodSeconds
	Parent      *DashboardDir   `json:"parent"`
}

// DashboardDir is the folder of a dashboard.
type DashboardDir struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Dashboard is a dashboard with its widgets.
type Dashboard struct {
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Tags        []string         `json:"tags"`
	Period      json.RawMessage  `json:"period"`
	Content     DashboardContent `json:"content"`
}

// DashboardContent holds the widgets of a dashboard.
type DashboardContent struct {
	Version string            `json:"version"`
	Widgets []DashboardWidget `json:"widgets"`
}

// DashboardWidget is a widget and its place on the 24-column grid.
type DashboardWidget struct {
	Width   int           `json:"width"`
	Height  int           `json:"height"`
	StartX  int           `json:"startX"`
	StartY  int           `json:"startY"`
	Options WidgetOptions `json:"widgetOptions"`
}

// WidgetOptions describe a widget. Options and Queries depend on the widget
// type: Queries is a list of WidgetQuery for graphs and {"query": "..."}
// for log viewers.
type WidgetOptions struct {
	Common struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		WidgetType  string `json:"widgetType"`
	} `json:"common"`
	Options json.RawMessage `json:"options"`
	Queries json.RawMessage `json:"queries"`
}

// WidgetQuery is a query of a graph widget.
type WidgetQuery struct {
	Name       string `json:"name"`
	Datasource struct {
		ID      string `json:"id"`
		Options struct {
			Op      string  `json:"op"`
			Field   *string `json:"field"`
			Query   string  `json:"query"`
			GroupBy *string `json:"group_by"`
		} `json:"options"`
	} `json:"datasource"`
}

// PeriodSeconds reads a dashboard period: a number of seconds ending now
// (ok), or an absolute {start, end} range (not ok).
func PeriodSeconds(raw json.RawMessage) (int, bool) {
	var n json.Number
	if json.Unmarshal(raw, &n) != nil {
		var s string // some periods are numbers in strings
		if json.Unmarshal(raw, &s) != nil {
			return 0, false
		}
		n = json.Number(s)
	}
	v, err := n.Int64()
	if err != nil || v <= 0 {
		return 0, false
	}
	return int(v), true
}

// ListDashboards lists every dashboard of the organization.
func (c *Client) ListDashboards(ctx context.Context) ([]DashboardItem, error) {
	return listAll[DashboardItem](ctx, c, []string{"dashboards"}, nil)
}

// GetDashboard returns a dashboard with its widgets.
func (c *Client) GetDashboard(ctx context.Context, id string) (Dashboard, error) {
	var d Dashboard
	err := c.do(ctx, http.MethodGet, c.orgURL("dashboards", id), nil, &d)
	return d, err
}

// MetricsRequest is the body of POST
// /v1/orgs/{org}/datasources/{datasource}/query/metrics.
type MetricsRequest struct {
	Version         string      `json:"version"`
	Op              string      `json:"op"`
	Field           string      `json:"field,omitempty"`
	Query           string      `json:"query"`
	GroupBy         string      `json:"group_by,omitempty"`
	Period          AlertPeriod `json:"period"`
	IntervalSeconds int         `json:"interval,omitempty"`
}

var datasourceID = regexp.MustCompile(`^[a-z0-9-]{1,64}$`)

// QueryMetrics computes curves from the documents of a datasource (such as
// centreon-log): one per group, or a single one without group.
func (c *Client) QueryMetrics(ctx context.Context, datasource string, req MetricsRequest) ([]MetricsCurve, error) {
	if !datasourceID.MatchString(datasource) {
		return nil, fmt.Errorf("invalid datasource %q", datasource)
	}
	if req.Version == "" {
		req.Version = "1"
	}
	req.Period.Start, req.Period.End = req.Period.Start.UTC(), req.Period.End.UTC()
	var resp struct {
		Curves []MetricsCurve `json:"curves"`
	}
	err := c.do(ctx, http.MethodPost, c.orgURL("datasources", datasource, "query", "metrics"), req, &resp)
	return resp.Curves, err
}
