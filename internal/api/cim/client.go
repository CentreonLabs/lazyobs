// Package cim is the HTTP client of the Centreon Infra Monitoring REST API
// (v2, /api/latest), for the platforms lazyobs opens as "infra" contexts.
// Verified facts about the API are in CLAUDE.md.
package cim

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/CentreonLabs/lazyobs/internal/secret"
	"github.com/CentreonLabs/lazyobs/internal/version"
)

const (
	tokenHeader      = "X-AUTH-TOKEN" //nolint:gosec // header name, not a credential
	defaultTimeout   = 30 * time.Second
	maxResponseBytes = 64 << 20
	maxErrorBytes    = 4 << 10
	// webPath is where the web interface lives when the URL has no path.
	webPath = "/centreon"
)

// Client talks to one Centreon platform.
type Client struct {
	api       *url.URL // the web interface + /api/latest
	token     secret.String
	http      *http.Client
	userAgent string
}

// Options configures a client.
type Options struct {
	// CAFile is a PEM bundle trusted besides the system certificates.
	CAFile string
	// HTTP replaces the HTTP client (tests).
	HTTP *http.Client
}

// New returns a client for the platform whose web interface is at webURL
// (https://centreon.example.com/centreon; /centreon is assumed without a
// path).
func New(webURL string, token secret.String, o Options) (*Client, error) {
	u, err := url.Parse(strings.TrimRight(webURL, "/"))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return nil, fmt.Errorf("cim: invalid URL %q: give the address of the Centreon web interface, e.g. https://centreon.example.com/centreon", webURL)
	}
	if u.Path == "" {
		u.Path = webPath
	}
	if token.IsZero() {
		return nil, errors.New("cim: missing API token")
	}
	h := o.HTTP
	if h == nil {
		h = &http.Client{Timeout: defaultTimeout}
		if o.CAFile != "" {
			t, err := withCA(o.CAFile)
			if err != nil {
				return nil, err
			}
			h.Transport = t
		}
	}
	return &Client{api: u.JoinPath("api", "latest"), token: token, http: h, userAgent: "lazyobs/" + version.Version}, nil
}

// withCA trusts the certificates of a PEM file besides the system ones.
func withCA(path string) (*http.Transport, error) {
	pem, err := os.ReadFile(path) //nolint:gosec // path chosen by the user
	if err != nil {
		return nil, fmt.Errorf("cim: ca-file: %w", err)
	}
	pool, err := x509.SystemCertPool()
	if err != nil || pool == nil {
		pool = x509.NewCertPool()
	}
	if !pool.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("cim: ca-file %s holds no PEM certificate", path)
	}
	t := http.DefaultTransport.(*http.Transport).Clone() //nolint:forcetypeassert // the standard transport
	t.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	return t, nil
}

// Error is a non-2xx answer of the platform.
type Error struct {
	StatusCode int
	Message    string
}

func (e *Error) Error() string {
	msg := e.Message
	if msg == "" {
		msg = http.StatusText(e.StatusCode)
	}
	if hint := e.hint(); hint != "" {
		return fmt.Sprintf("cim: %d %s (%s)", e.StatusCode, msg, hint)
	}
	return fmt.Sprintf("cim: %d %s", e.StatusCode, msg)
}

func (e *Error) hint() string {
	switch e.StatusCode {
	case http.StatusUnauthorized:
		return "the API token is missing, invalid, revoked or expired"
	case http.StatusForbidden:
		return "the user of the API token is not allowed to do this"
	case http.StatusNotFound:
		return "not found: check the URL of the platform (the web interface, e.g. https://host/centreon)"
	}
	return ""
}

// StatusCode returns the HTTP status of err if it is (or wraps) an *Error, or 0.
func StatusCode(err error) int {
	var e *Error
	if errors.As(err, &e) {
		return e.StatusCode
	}
	return 0
}

// get reads endpoint (relative to /api/latest) with query into out.
func (c *Client) get(ctx context.Context, path []string, query url.Values, out any) error {
	u := c.api.JoinPath(path...)
	u.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return fmt.Errorf("cim: build request: %w", err)
	}
	req.Header.Set(tokenHeader, c.token.Reveal())
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("cim: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBytes))
		var body struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(b, &body)
		return &Error{StatusCode: resp.StatusCode, Message: body.Message}
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(out); err != nil {
		return fmt.Errorf("cim: decode %s: %w", u.Path, err)
	}
	return nil
}
