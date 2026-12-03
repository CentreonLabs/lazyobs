// Package update tells whether a newer release of lazyobs is out. It only
// looks: installing is up to the user (installing from lazyobs is planned:
// https://github.com/CentreonLabs/lazyobs/issues/8).
package update

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ReleasesURL is where the releases of lazyobs are published.
const ReleasesURL = "https://github.com/CentreonLabs/lazyobs/releases"

// Every is how often lazyobs looks for a new release.
const Every = 24 * time.Hour

const timeout = 10 * time.Second

var releaseRe = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)$`)

// parse reads a release version (v1.2.3); ok is false for anything else,
// such as development builds (dev, v1.2.3-4-gabcdef, v1.2.3-rc1).
func parse(v string) (n [3]int, ok bool) {
	m := releaseRe.FindStringSubmatch(v)
	if m == nil {
		return n, false
	}
	for i := range n {
		n[i], _ = strconv.Atoi(m[i+1])
	}
	return n, true
}

// IsRelease tells whether v is a released version: only those look for
// newer ones.
func IsRelease(v string) bool {
	_, ok := parse(v)
	return ok
}

// Newer tells whether latest is a release after current.
func Newer(current, latest string) bool {
	c, ok1 := parse(current)
	l, ok2 := parse(latest)
	if !ok1 || !ok2 {
		return false
	}
	for i := range c {
		if l[i] != c[i] {
			return l[i] > c[i]
		}
	}
	return false
}

// Latest returns the version of the latest release: where releases/latest
// redirects to. That is a plain page of GitHub, not its API, so it has no
// rate limit; nothing is sent but the request.
func Latest(ctx context.Context, client *http.Client, releasesURL string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, strings.TrimRight(releasesURL, "/")+"/latest", nil)
	if err != nil {
		return "", err
	}
	resp, err := c.Do(req)
	if err != nil {
		return "", fmt.Errorf("update: %w", err)
	}
	_ = resp.Body.Close()
	loc := resp.Header.Get("Location")
	if resp.StatusCode < 300 || resp.StatusCode >= 400 || loc == "" {
		return "", fmt.Errorf("update: unexpected answer %s", resp.Status)
	}
	tag := loc[strings.LastIndex(loc, "/")+1:]
	if !IsRelease(tag) {
		return "", errors.New("update: no release found")
	}
	return tag, nil
}
