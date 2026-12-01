// Command lazyobs-seed fills an organization with the demo data of
// `lazyobs --demo` (linked logs and traces) through the OTLP ingestion
// endpoint. It is a development tool: ingested data cannot be deleted and
// stays until the end of the retention period.
//
// With --follow it then keeps sending the new demo data every 10 seconds,
// like a live source, until --until (a time such as 18:00) or Ctrl+C.
//
// The token comes from the lazyobs configuration (current context, or
// --context) or LAZYOBS_TOKEN; the organization is the token's.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/CentreonLabs/lazyobs/internal/config"
	"github.com/CentreonLabs/lazyobs/internal/seed"
)

func main() { os.Exit(run()) }

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	var (
		since    = flag.Duration("since", time.Hour, "seed the data of this period, ending now")
		batch    = flag.Duration("batch", 5*time.Minute, "period of data sent per request")
		seedVal  = flag.Uint64("seed", 2026, "random seed of the demo data")
		endpoint = flag.String("endpoint", seed.DefaultEndpoint, "OTLP/HTTP base URL")
		ctxName  = flag.String("context", "", "lazyobs configuration context holding the token")
		dryRun   = flag.Bool("dry-run", false, "generate and count the data without sending it")
		fromVal  = flag.String("from", "", "start of the data instead of --since: RFC 3339, e.g. 2026-12-01T08:33:12Z")
		follow   = flag.Bool("follow", false, "then keep sending the new data every 10 s, until --until or Ctrl+C")
		untilVal = flag.String("until", "", "with --follow, when to stop: a time today (18:00) or RFC 3339")
	)
	flag.Parse()

	now := time.Now()
	to := now.Truncate(time.Second)
	from := to.Add(-*since)
	if *fromVal != "" {
		t, err := time.Parse(time.RFC3339, *fromVal)
		if err != nil || !t.Before(now) {
			fmt.Fprintf(os.Stderr, "lazyobs-seed: --from must be a past RFC 3339 time: %q\n", *fromVal)
			return 2
		}
		from = t
	}
	until := time.Time{}
	if *follow {
		var err error
		if until, err = parseUntil(*untilVal, now); err != nil {
			fmt.Fprintln(os.Stderr, "lazyobs-seed:", err)
			return 2
		}
	}
	opts := seed.Options{Seed: *seedVal, From: from, To: to, Batch: *batch, Progress: os.Stdout}
	if *dryRun {
		opts.Exporter = discard{}
	} else {
		r, err := config.Resolve(ctx, config.Overrides{Context: *ctxName}, config.OSEnv)
		if err != nil {
			fmt.Fprintln(os.Stderr, "lazyobs-seed:", err)
			return 1
		}
		if r.Token.IsZero() {
			fmt.Fprintln(os.Stderr, "lazyobs-seed: no token configured")
			return 1
		}
		fmt.Printf("seeding demo data from %s for org %q (context %q) into %s\n", from.Format(time.RFC3339), r.Org, r.Context, *endpoint)
		opts.Exporter = &seed.Sender{Endpoint: *endpoint, Token: r.Token, Retries: 8}
	}
	tot, err := seed.Run(ctx, opts)
	if err == nil && *follow {
		fmt.Printf("following until %s (Ctrl+C to stop)\n", until.Format(time.RFC3339))
		opts.From = opts.To
		var more seed.Totals
		more, err = seed.Follow(ctx, opts, followEvery, until, nil, nil)
		tot.Logs, tot.Traces, tot.Spans = tot.Logs+more.Logs, tot.Traces+more.Traces, tot.Spans+more.Spans
		if errors.Is(err, context.Canceled) {
			err = nil // Ctrl+C
		}
	}
	fmt.Printf("sent %d logs, %d traces, %d spans\n", tot.Logs, tot.Traces, tot.Spans)
	if err != nil {
		fmt.Fprintln(os.Stderr, "lazyobs-seed:", err)
		return 1
	}
	return 0
}

// followEvery is the pace of --follow, the polling period of live mode.
const followEvery = 10 * time.Second

// parseUntil reads the end of --follow: a time today ("18:00", local) or an
// RFC 3339 time, in the future; empty means in 8 hours.
func parseUntil(v string, now time.Time) (time.Time, error) {
	if v == "" {
		return now.Add(8 * time.Hour), nil
	}
	if t, err := time.ParseInLocation("15:04", v, time.Local); err == nil {
		t = time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, time.Local)
		if !t.After(now) {
			return time.Time{}, fmt.Errorf("--until %s is already past today", v)
		}
		return t, nil
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return time.Time{}, fmt.Errorf("--until must be a time today (18:00) or RFC 3339: %q", v)
	}
	if !t.After(now) {
		return time.Time{}, fmt.Errorf("--until %s is already past", v)
	}
	return t, nil
}

type discard struct{}

func (discard) Logs(context.Context, map[string]any) error   { return nil }
func (discard) Traces(context.Context, map[string]any) error { return nil }
