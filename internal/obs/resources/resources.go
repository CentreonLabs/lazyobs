// Package resources is the domain of Centreon Infra Monitoring: hosts and
// services with their status, as a platform checks them.
package resources

import (
	"cmp"
	"context"
	"regexp"
	"strconv"
	"time"
)

// Kind of resource.
type Kind int

// Kinds of resources.
const (
	Host Kind = iota
	Service
)

func (k Kind) String() string {
	if k == Service {
		return "service"
	}
	return "host"
}

// Statuses, as the platform names them.
const (
	StatusOK          = "OK"
	StatusUp          = "UP"
	StatusWarning     = "WARNING"
	StatusCritical    = "CRITICAL"
	StatusUnknown     = "UNKNOWN"
	StatusDown        = "DOWN"
	StatusUnreachable = "UNREACHABLE"
	StatusPending     = "PENDING"
)

// ProblemStatuses are the statuses that need attention.
var ProblemStatuses = []string{StatusDown, StatusUnreachable, StatusCritical, StatusWarning, StatusUnknown}

// Resource is a host or a service.
type Resource struct {
	Kind     Kind
	ID       int64 // of the host, or of the service
	HostID   int64 // the host of a service, the host itself otherwise
	Name     string
	HostName string // the host of a service
	Status   string
	// Severity orders statuses: 1 is the worst (DOWN, CRITICAL), 5 the best.
	Severity int
	Output   string
	// Try and MaxTries count the checks of a problem not confirmed yet;
	// Hard tells a confirmed state, which raises notifications.
	Try, MaxTries int
	Hard          bool
	Acknowledged  bool
	InDowntime    bool
	Flapping      bool
	LastChange    time.Time
	LastCheck     string // as the platform says it: "25s"
	HasGraph      bool
}

// Key identifies a resource across reads.
func (r Resource) Key() string {
	return r.Kind.String() + ":" + strconv.FormatInt(r.HostID, 10) + ":" + strconv.FormatInt(r.ID, 10)
}

// FullName is "host / service", or the host name.
func (r Resource) FullName() string {
	if r.Kind == Service {
		return r.HostName + " / " + r.Name
	}
	return r.Name
}

// Problem tells whether the status needs attention.
func (r Resource) Problem() bool {
	switch r.Status {
	case StatusOK, StatusUp, StatusPending:
		return false
	}
	return true
}

// Handled tells whether someone took care of the problem.
func (r Resource) Handled() bool { return r.Acknowledged || r.InDowntime }

var triesRe = regexp.MustCompile(`^(\d+)/(\d+)\s*\(([SH])\)`)

// ParseTries reads the "1/5 (S)" of the platform.
func ParseTries(s string) (try, maxTries int, hard bool) {
	m := triesRe.FindStringSubmatch(s)
	if m == nil {
		return 0, 0, true
	}
	try, _ = strconv.Atoi(m[1])
	maxTries, _ = strconv.Atoi(m[2])
	return try, maxTries, m[3] == "H"
}

// Compare orders resources worst first: unhandled problems by severity,
// then handled ones, then the others; ties by name.
func Compare(a, b Resource) int {
	rank := func(r Resource) int {
		switch {
		case r.Problem() && !r.Handled():
			return 0
		case r.Problem():
			return 1
		}
		return 2
	}
	return cmp.Or(
		cmp.Compare(rank(a), rank(b)),
		cmp.Compare(a.Severity, b.Severity),
		b.LastChange.Compare(a.LastChange), // the newest problem first
		cmp.Compare(a.FullName(), b.FullName()),
	)
}

// Ack is an acknowledgement.
type Ack struct {
	By      string
	Comment string
	At      time.Time
	Sticky  bool
}

// Downtime silences a resource for a while.
type Downtime struct {
	By, Comment string
	From, To    time.Time
}

// Details is a resource with what the listing leaves out.
type Details struct {
	Resource
	PerformanceData string
	LastCheck       time.Time
	NextCheck       time.Time
	Command         string
	Latency         time.Duration
	ExecutionTime   time.Duration
	Ack             *Ack
	Downtimes       []Downtime
	Groups          []string
	Categories      []string
}

// Scope selects what to read.
type Scope int

// Scopes, from the narrowest.
const (
	Problems Scope = iota // problems, soft ones included
	All
)

// Overview is what a platform reports.
type Overview struct {
	Resources []Resource // worst first
	// Truncated tells that the platform has more resources than were read.
	Truncated bool
	Version   string
}

// Reader reads the resources of a platform.
type Reader interface {
	Resources(ctx context.Context, scope Scope) (Overview, error)
	Details(ctx context.Context, r Resource) (Details, error)
}
