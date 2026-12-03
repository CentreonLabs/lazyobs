package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, tc := range []struct {
		current, latest string
		want            bool
	}{
		{"v0.3.0", "v0.4.0", true},
		{"v0.3.9", "v0.10.0", true}, // numbers, not strings
		{"v1.0.0", "v0.9.9", false},
		{"v0.3.0", "v0.3.0", false},
		{"dev", "v9.9.9", false},
		{"v0.2.0-1-gcc353a6", "v0.3.0", false}, // a local build
		{"v0.3.0", "v0.4.0-rc1", false},
	} {
		if got := Newer(tc.current, tc.latest); got != tc.want {
			t.Errorf("Newer(%s, %s) = %v", tc.current, tc.latest, got)
		}
	}
}

func TestLatest(t *testing.T) {
	var method string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		switch r.URL.Path {
		case "/releases/latest":
			http.Redirect(w, r, "/releases/tag/v0.4.2", http.StatusFound)
		case "/none/latest":
			http.Redirect(w, r, "/none", http.StatusFound) // no release yet
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	got, err := Latest(context.Background(), srv.Client(), srv.URL+"/releases")
	if err != nil || got != "v0.4.2" || method != http.MethodHead {
		t.Fatalf("got %q, %v (%s)", got, err, method)
	}
	if _, err := Latest(context.Background(), srv.Client(), srv.URL+"/none"); err == nil {
		t.Error("no release: error expected")
	}
	if _, err := Latest(context.Background(), srv.Client(), srv.URL+"/missing"); err == nil {
		t.Error("404: error expected")
	}
}
