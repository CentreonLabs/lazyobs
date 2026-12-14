package resources

import (
	"slices"
	"testing"
	"time"
)

func TestParseTries(t *testing.T) {
	for _, tc := range []struct {
		in       string
		try, max int
		hard     bool
	}{
		{"1/5 (S)", 1, 5, false},
		{"3/3 (H)", 3, 3, true},
		{"", 0, 0, true},
		{"weird", 0, 0, true},
	} {
		try, maxTries, hard := ParseTries(tc.in)
		if try != tc.try || maxTries != tc.max || hard != tc.hard {
			t.Errorf("%q: %d %d %v", tc.in, try, maxTries, hard)
		}
	}
}

func TestCompare(t *testing.T) {
	now := time.Now()
	rs := []Resource{
		{Name: "ok", Status: StatusOK, Severity: 5},
		{Name: "acked-down", Status: StatusDown, Severity: 1, Acknowledged: true},
		{Name: "warning", Status: StatusWarning, Severity: 2},
		{Kind: Service, HostName: "h", Name: "critical-old", Status: StatusCritical, Severity: 1, LastChange: now.Add(-time.Hour)},
		{Kind: Service, HostName: "h", Name: "critical-new", Status: StatusCritical, Severity: 1, LastChange: now},
		{Name: "pending", Status: StatusPending, Severity: 4},
	}
	slices.SortFunc(rs, Compare)
	var got []string
	for _, r := range rs {
		got = append(got, r.Name)
	}
	want := []string{"critical-new", "critical-old", "warning", "acked-down", "pending", "ok"}
	if !slices.Equal(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
	if (Resource{Status: StatusPending}).Problem() || !(Resource{Status: StatusUnknown}).Problem() {
		t.Error("problem")
	}
	if k := (Resource{Kind: Service, HostID: 14, ID: 29}).Key(); k != "service:14:29" {
		t.Errorf("key = %s", k)
	}
}
