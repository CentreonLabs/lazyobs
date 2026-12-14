package remote

import (
	"context"
	"slices"
	"time"

	"github.com/CentreonLabs/lazyobs/internal/api/cim"
	"github.com/CentreonLabs/lazyobs/internal/obs/resources"
)

// ResourcesAPI is the subset of the Centreon Infra Monitoring client used by
// Resources.
type ResourcesAPI interface {
	Resources(ctx context.Context, q cim.ResourceQuery) ([]cim.Resource, cim.Meta, error)
	HostDetails(ctx context.Context, hostID int64) (cim.Details, error)
	ServiceDetails(ctx context.Context, hostID, serviceID int64) (cim.Details, error)
	Version(ctx context.Context) (string, error)
}

// Pages of the listing: the platform accepts large ones, a few are read at
// most, so that a huge platform does not stall the interface.
const (
	resourcePageSize = 1000
	maxResources     = 10000
)

// Resources reads the hosts and services of a Centreon Infra Monitoring
// platform.
type Resources struct {
	api     ResourcesAPI
	version string // of the platform, read once
}

var _ resources.Reader = (*Resources)(nil)

// NewResources returns a resources reader.
func NewResources(c ResourcesAPI) *Resources { return &Resources{api: c} }

// Resources implements resources.Reader. Problems are asked by status, so
// that soft ones are included (the platform's unhandled_problems state only
// counts hard states).
func (r *Resources) Resources(ctx context.Context, scope resources.Scope) (resources.Overview, error) {
	q := cim.ResourceQuery{Types: []string{"host", "service"}, Limit: resourcePageSize}
	if scope == resources.Problems {
		q.Statuses = resources.ProblemStatuses
	}
	var ov resources.Overview
	for q.Page = 1; ; q.Page++ {
		page, meta, err := r.api.Resources(ctx, q)
		if err != nil {
			return resources.Overview{}, err
		}
		for _, p := range page {
			ov.Resources = append(ov.Resources, resource(p))
		}
		if len(page) < resourcePageSize || (meta.Total > 0 && len(ov.Resources) >= meta.Total && !meta.IsApproximate) {
			break
		}
		if len(ov.Resources) >= maxResources {
			ov.Truncated = true
			break
		}
	}
	slices.SortStableFunc(ov.Resources, resources.Compare)
	if r.version == "" {
		r.version, _ = r.api.Version(ctx) // only shown: no version is fine
	}
	ov.Version = r.version
	return ov, nil
}

func resource(p cim.Resource) resources.Resource {
	r := resources.Resource{
		ID: p.ID, HostID: p.ID, Name: p.Name, Status: p.Status.Name, Severity: p.Status.SeverityCode,
		Output: p.Output, Acknowledged: p.Acked, InDowntime: p.Downtime, Flapping: p.Flapping,
		LastCheck: p.LastCheck, HasGraph: p.Links.Endpoints.PerformanceGraph != nil,
	}
	r.Try, r.MaxTries, r.Hard = resources.ParseTries(p.Tries)
	if p.LastStatusChange != nil {
		r.LastChange = *p.LastStatusChange
	}
	if p.Type == "service" && p.Parent != nil {
		r.Kind, r.HostID, r.HostName = resources.Service, p.Parent.ID, p.Parent.Name
	}
	return r
}

// Details implements resources.Reader.
func (r *Resources) Details(ctx context.Context, res resources.Resource) (resources.Details, error) {
	var (
		d   cim.Details
		err error
	)
	if res.Kind == resources.Service {
		d, err = r.api.ServiceDetails(ctx, res.HostID, res.ID)
	} else {
		d, err = r.api.HostDetails(ctx, res.ID)
	}
	if err != nil {
		return resources.Details{}, err
	}
	out := resources.Details{
		Resource:        resource(d.Resource),
		PerformanceData: d.PerformanceData,
		Command:         d.CommandLine,
		Latency:         seconds(d.Latency),
		ExecutionTime:   seconds(d.ExecutionTime),
	}
	// The details of a service lack its host: keep the one of the listing.
	if res.Kind == resources.Service {
		out.Kind, out.HostID, out.HostName = resources.Service, res.HostID, res.HostName
	}
	if d.LastCheckTime != nil {
		out.LastCheck = *d.LastCheckTime
	}
	if d.NextCheck != nil {
		out.NextCheck = *d.NextCheck
	}
	if a := d.Acknowledgement; a != nil {
		out.Ack = &resources.Ack{By: a.Author, Comment: a.Comment, Sticky: a.Sticky}
		if a.EntryTime != nil {
			out.Ack.At = *a.EntryTime
		}
	}
	for _, dt := range d.Downtimes {
		x := resources.Downtime{By: dt.Author, Comment: dt.Comment}
		if dt.StartTime != nil {
			x.From = *dt.StartTime
		}
		if dt.EndTime != nil {
			x.To = *dt.EndTime
		}
		out.Downtimes = append(out.Downtimes, x)
	}
	for _, g := range d.Groups {
		out.Groups = append(out.Groups, g.Name)
	}
	for _, c := range d.Categories {
		out.Categories = append(out.Categories, c.Name)
	}
	return out, nil
}

func seconds(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }
