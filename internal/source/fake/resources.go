package fake

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/CentreonLabs/lazyobs/internal/obs/resources"
)

// Resources is a synthetic Centreon Infra Monitoring platform: a small fleet
// whose problems come and go with time, deterministically.
type Resources struct {
	now func() time.Time
	// Latency, when set, delays every call to mimic the network.
	Latency time.Duration
}

var _ resources.Reader = (*Resources)(nil)

// NewResources returns the demo platform; a nil now uses time.Now.
func NewResources(now func() time.Time) *Resources {
	if now == nil {
		now = time.Now
	}
	return &Resources{now: now}
}

type demoHost struct {
	name, address string
	services      []string
}

var demoFleet = []demoHost{
	{"lb-01", "10.0.0.10", []string{"Ping", "CPU", "HTTPS", "Connections"}},
	{"web-01", "10.0.1.11", []string{"Ping", "CPU", "Memory", "Disk-/", "HTTP"}},
	{"web-02", "10.0.1.12", []string{"Ping", "CPU", "Memory", "Disk-/", "HTTP"}},
	{"db-01", "10.0.2.21", []string{"Ping", "CPU", "Memory", "Disk-/var", "MySQL-Connections", "MySQL-Slow-Queries"}},
	{"cache-01", "10.0.2.31", []string{"Ping", "Memory", "Redis"}},
	{"mail-01", "10.0.3.41", []string{"Ping", "SMTP", "Queue"}},
}

// The problems of the demo, each active part of the time: every period, for
// a while. Times are in seconds since the epoch, so all views agree.
type demoProblem struct {
	host, service string
	status        string
	every, during int64
	acked, down   bool // acknowledged, or in downtime
	output        string
}

var demoProblems = []demoProblem{
	{"web-02", "HTTP", resources.StatusCritical, 1200, 300, false, false, "CRITICAL - HTTP/1.1 502 Bad Gateway - 0.042 second response time"},
	{"db-01", "MySQL-Slow-Queries", resources.StatusWarning, 900, 420, false, false, "WARNING: 37 slow queries in the last 5 minutes"},
	{"db-01", "Disk-/var", resources.StatusWarning, 1, 1, false, false, "WARNING: /var usage 86.20% (41.4 GB of 48 GB)"},
	{"cache-01", "", resources.StatusDown, 3600, 600, true, false, "CRITICAL - 10.0.2.31: Host unreachable @ 10.0.2.1"},
	{"mail-01", "Queue", resources.StatusCritical, 1, 1, false, true, "CRITICAL: 1243 messages in the queue"},
	{"web-01", "CPU", resources.StatusWarning, 600, 120, false, false, "WARNING: 4 CPU(s) average usage is 84.25 %"},
}

// active tells whether a problem is on at second sec, and since when.
func (p demoProblem) active(sec int64) (bool, int64) {
	if p.every <= 1 {
		return true, sec - sec%86400 // all day long
	}
	start := sec - sec%p.every
	return sec-start < p.during, start
}

func (r *Resources) fleet() []resources.Resource {
	now := r.now()
	sec := now.Unix()
	var out []resources.Resource
	var id int64 = 100
	for h, host := range demoFleet {
		hostID := int64(h + 1)
		hr := resources.Resource{
			Kind: resources.Host, ID: hostID, HostID: hostID, Name: host.name, Status: resources.StatusUp, Severity: 5,
			Output: fmt.Sprintf("OK - %s: rta 0.%03dms lost 0%%", host.address, 200+h*37), Hard: true, Try: 1, MaxTries: 5,
			LastChange: now.Add(-36 * time.Hour), LastCheck: fmt.Sprintf("%ds", 5+h*7),
		}
		r.apply(&hr, host.name, "", sec)
		out = append(out, hr)
		for _, svc := range host.services {
			id++
			sr := resources.Resource{
				Kind: resources.Service, ID: id, HostID: hostID, Name: svc, HostName: host.name,
				Status: resources.StatusOK, Severity: 5, Output: "OK: " + svc + " is fine", Hard: true, Try: 1, MaxTries: 3,
				LastChange: now.Add(-30 * time.Hour), LastCheck: fmt.Sprintf("%ds", 3+int(id%50)), HasGraph: true,
			}
			r.apply(&sr, host.name, svc, sec)
			out = append(out, sr)
		}
	}
	return out
}

// apply sets the problem of a resource when one is active.
func (r *Resources) apply(res *resources.Resource, host, service string, sec int64) {
	for _, p := range demoProblems {
		if p.host != host || p.service != service {
			continue
		}
		on, since := p.active(sec)
		if !on {
			continue
		}
		res.Status, res.Output, res.Acknowledged, res.InDowntime = p.status, p.output, p.acked, p.down
		res.Severity = map[string]int{resources.StatusDown: 1, resources.StatusCritical: 1, resources.StatusWarning: 2}[p.status]
		res.LastChange = time.Unix(since, 0)
		// A problem is soft for its first minutes, until checked again.
		if sec-since < 120 {
			res.Hard, res.Try = false, 1+int((sec-since)/60)
		} else {
			res.Hard, res.Try = true, res.MaxTries
		}
	}
}

// Resources implements resources.Reader.
func (r *Resources) Resources(ctx context.Context, scope resources.Scope) (resources.Overview, error) {
	if err := wait(ctx, r.Latency); err != nil {
		return resources.Overview{}, err
	}
	all := r.fleet()
	ov := resources.Overview{Version: "26.10.0 (demo)"}
	for _, res := range all {
		if scope == resources.Problems && !res.Problem() {
			continue
		}
		ov.Resources = append(ov.Resources, res)
	}
	slices.SortStableFunc(ov.Resources, resources.Compare)
	return ov, nil
}

// Details implements resources.Reader.
func (r *Resources) Details(ctx context.Context, res resources.Resource) (resources.Details, error) {
	if err := wait(ctx, r.Latency); err != nil {
		return resources.Details{}, err
	}
	for _, x := range r.fleet() {
		if x.Key() != res.Key() {
			continue
		}
		now := r.now()
		d := resources.Details{
			Resource: x, LastCheck: now.Add(-20 * time.Second), NextCheck: now.Add(4*time.Minute + 40*time.Second),
			Latency: 230 * time.Millisecond, ExecutionTime: 85 * time.Millisecond,
		}
		if x.Kind == resources.Service {
			d.Command = fmt.Sprintf("/usr/lib/centreon/plugins/centreon_plugins.pl --hostname=%s --mode=%s", x.HostName, x.Name)
			d.PerformanceData = fmt.Sprintf("'%s'=%d%%;80;90;0;100", x.Name, 12+int(x.ID%60))
			d.Groups = []string{"Demo-Services"}
		} else {
			d.Command = "/usr/lib/centreon/plugins/check_icmp -H " + x.Name
			d.Groups = []string{"Demo-Hosts"}
		}
		if x.Acknowledged {
			d.Ack = &resources.Ack{By: "admin", Comment: "known: the cache cluster is being replaced", At: x.LastChange.Add(time.Minute), Sticky: true}
		}
		if x.InDowntime {
			d.Downtimes = []resources.Downtime{{By: "admin", Comment: "mail relay migration", From: now.Add(-time.Hour), To: now.Add(2 * time.Hour)}}
		}
		return d, nil
	}
	return resources.Details{}, fmt.Errorf("fake: no resource %s", res.Key())
}
