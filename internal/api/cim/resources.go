package cim

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"time"
)

// Status is the status of a resource. SeverityCode orders them: 1 is the
// worst (DOWN, CRITICAL), 5 the best (UP, OK).
type Status struct {
	Code         int    `json:"code"`
	Name         string `json:"name"`
	SeverityCode int    `json:"severity_code"`
}

// Parent is the host of a service.
type Parent struct {
	ID     int64   `json:"id"`
	Name   string  `json:"name"`
	Status *Status `json:"status"`
}

// Resource is a host or a service as listed by /monitoring/resources.
type Resource struct {
	ID       int64   `json:"id"`
	Type     string  `json:"type"` // host, service, metaservice
	Name     string  `json:"name"`
	Alias    string  `json:"alias"`
	FQDN     string  `json:"fqdn"`
	Parent   *Parent `json:"parent"`
	Status   Status  `json:"status"`
	Output   string  `json:"information"`
	Tries    string  `json:"tries"` // "1/5 (S)": S soft, H hard
	Acked    bool    `json:"is_acknowledged"`
	Downtime bool    `json:"is_in_downtime"`
	Flapping bool    `json:"is_in_flapping"`
	// LastStatusChange is a date; the listing gives LastCheck and Duration
	// as relative strings ("25s", "3m 36s").
	LastStatusChange *time.Time `json:"last_status_change"`
	LastCheck        string     `json:"last_check"`
	Duration         string     `json:"duration"`
	MonitoringServer string     `json:"monitoring_server_name"`
	Links            struct {
		Endpoints struct {
			PerformanceGraph *string `json:"performance_graph"`
		} `json:"endpoints"`
	} `json:"links"`
}

// Meta is the pagination of a listing.
type Meta struct {
	Page          int  `json:"page"`
	Limit         int  `json:"limit"`
	Total         int  `json:"total"`
	IsApproximate bool `json:"is_approximate"`
}

// ResourceQuery filters /monitoring/resources. Empty fields do not filter.
type ResourceQuery struct {
	Types    []string // host, service, metaservice
	States   []string // unhandled_problems, resources_problems, in_downtime, acknowledged
	Statuses []string // OK, UP, WARNING, DOWN, CRITICAL, UNREACHABLE, UNKNOWN, PENDING
	// Search is a JSON search ({"$or":[{"h.name":{"$rg":"web"}}, ...]}).
	Search      string
	Page, Limit int
}

// jsonList renders a filter as the JSON array the API expects.
func jsonList(v []string) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func (q ResourceQuery) values() url.Values {
	v := url.Values{}
	for name, list := range map[string][]string{"types": q.Types, "states": q.States, "statuses": q.Statuses} {
		if len(list) > 0 {
			v.Set(name, jsonList(list))
		}
	}
	if q.Search != "" {
		v.Set("search", q.Search)
	}
	if q.Page > 0 {
		v.Set("page", strconv.Itoa(q.Page))
	}
	if q.Limit > 0 {
		v.Set("limit", strconv.Itoa(q.Limit))
	}
	return v
}

// Resources lists one page of resources.
func (c *Client) Resources(ctx context.Context, q ResourceQuery) ([]Resource, Meta, error) {
	var resp struct {
		Result []Resource `json:"result"`
		Meta   Meta       `json:"meta"`
	}
	err := c.get(ctx, []string{"monitoring", "resources"}, q.values(), &resp)
	return resp.Result, resp.Meta, err
}

// Acknowledgement of a problem.
type Acknowledgement struct {
	Author    string     `json:"author_name"`
	Comment   string     `json:"comment"`
	EntryTime *time.Time `json:"entry_time"`
	Sticky    bool       `json:"is_sticky"`
}

// Downtime silences a resource for a while.
type Downtime struct {
	Author    string     `json:"author_name"`
	Comment   string     `json:"comment"`
	StartTime *time.Time `json:"start_time"`
	EndTime   *time.Time `json:"end_time"`
}

// Named is a group or a category.
type Named struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Details is a resource with what the listing leaves out.
type Details struct {
	Resource
	PerformanceData string           `json:"performance_data"`
	LastCheckTime   *time.Time       `json:"-"`
	NextCheck       *time.Time       `json:"next_check"`
	CommandLine     string           `json:"command_line"`
	Latency         float64          `json:"latency"`
	ExecutionTime   float64          `json:"execution_time"`
	Acknowledgement *Acknowledgement `json:"acknowledgement"`
	Downtimes       []Downtime       `json:"downtimes"`
	Groups          []Named          `json:"groups"`
	Categories      []Named          `json:"categories"`
}

// UnmarshalJSON reads the details, where last_check is a date.
func (d *Details) UnmarshalJSON(b []byte) error {
	type plain Details
	var p struct {
		plain
		LastCheck *time.Time `json:"last_check"`
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*d = Details(p.plain)
	d.LastCheckTime, d.LastCheck = p.LastCheck, ""
	return nil
}

// HostDetails returns the details of a host.
func (c *Client) HostDetails(ctx context.Context, hostID int64) (Details, error) {
	var d Details
	err := c.get(ctx, []string{"monitoring", "resources", "hosts", strconv.FormatInt(hostID, 10)}, nil, &d)
	return d, err
}

// ServiceDetails returns the details of a service of a host.
func (c *Client) ServiceDetails(ctx context.Context, hostID, serviceID int64) (Details, error) {
	var d Details
	err := c.get(ctx, []string{
		"monitoring", "resources", "hosts", strconv.FormatInt(hostID, 10), "services", strconv.FormatInt(serviceID, 10),
	}, nil, &d)
	return d, err
}

// Version returns the version of the platform (no authentication needed,
// but the token is sent anyway).
func (c *Client) Version(ctx context.Context) (string, error) {
	var v struct {
		Web struct {
			Version string `json:"version"`
		} `json:"web"`
	}
	err := c.get(ctx, []string{"platform", "versions"}, nil, &v)
	return v.Web.Version, err
}
