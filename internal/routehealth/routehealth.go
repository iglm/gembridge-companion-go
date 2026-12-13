// Package routehealth probes the public GemBridge route with bounded
// retries and classifies failures, so an egress-route cut is never
// mistaken for a hung mission service.
//
// Incident 2026-12-13: from Muse account egress, requests to
// gembridge.lucasmateo.cloud/mcp hung ~10s and ended in "empty reply"
// while the server answered instantly locally and independent nodes
// in five countries got HTTP 401 in under 0.6s. Packet capture on
// the server showed the failing attempts never arrived. The fix on
// the client side is resilience: retry reads with backoff, verify
// claim state before ever re-claiming, and do not restart a healthy
// service for a route failure.
package routehealth

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"strings"
	"time"
)

// Class is the classification of one probe outcome.
type Class string

const (
	ClassOK          Class = "ok"          // any HTTP response: route and service answer
	ClassEmptyReply  Class = "empty_reply" // connection closed with no HTTP response
	ClassTimeout     Class = "timeout"     // no response within the deadline
	ClassDNS         Class = "dns"         // name resolution failed
	ClassTLS         Class = "tls"         // TLS handshake failed
	ClassUnreachable Class = "unreachable" // connect refused/unreachable
	ClassHTTPError   Class = "http_error"  // route answers, service returns 5xx
	ClassOther       Class = "other"
)

// Attempt is one probe try.
type Attempt struct {
	Number     int           `json:"number"`
	Class      Class         `json:"class"`
	StatusCode int           `json:"status_code,omitempty"`
	Latency    time.Duration `json:"latency_ns"`
	Error      string        `json:"error,omitempty"`
}

// Report is the result of a bounded probe series.
type Report struct {
	URL      string    `json:"url"`
	Healthy  bool      `json:"healthy"`
	Attempts []Attempt `json:"attempts"`
	Guidance string    `json:"guidance"`
}

// Options bounds the probe series. Zero values get safe defaults.
type Options struct {
	Attempts int           // default 4
	Timeout  time.Duration // per attempt, default 12s
	BaseWait time.Duration // first backoff, default 2s, doubles each retry
	Client   *http.Client  // injectable for tests
	Sleep    func(time.Duration)
	Jitter   func(time.Duration) time.Duration
}

// Classify maps a transport error to a Class.
func Classify(err error) Class {
	if err == nil {
		return ClassOK
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return ClassDNS
	}
	if errors.Is(err, context.DeadlineExceeded) || isTimeout(err) {
		return ClassTimeout
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "empty reply"), strings.Contains(msg, "eof"),
		strings.Contains(msg, "connection reset"), strings.Contains(msg, "broken pipe"):
		return ClassEmptyReply
	case strings.Contains(msg, "tls"), strings.Contains(msg, "certificate"),
		strings.Contains(msg, "handshake"):
		return ClassTLS
	case strings.Contains(msg, "connection refused"), strings.Contains(msg, "unreachable"),
		strings.Contains(msg, "no route"):
		return ClassUnreachable
	case strings.Contains(msg, "timeout"), strings.Contains(msg, "deadline"):
		return ClassTimeout
	}
	return ClassOther
}

func isTimeout(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

// Backoff returns the wait before retry number n (1-based): base,
// 2*base, 4*base, ... capped at 60s, plus jitter when provided.
func Backoff(base time.Duration, retry int, jitter func(time.Duration) time.Duration) time.Duration {
	if base <= 0 {
		base = 2 * time.Second
	}
	wait := base
	for i := 1; i < retry; i++ {
		wait *= 2
		if wait > 60*time.Second {
			wait = 60 * time.Second
			break
		}
	}
	if jitter != nil {
		wait += jitter(wait)
	}
	return wait
}

// DefaultJitter adds up to 25% random jitter so several workers do
// not retry in lockstep against a recovering route.
func DefaultJitter(wait time.Duration) time.Duration {
	if wait <= 0 {
		return 0
	}
	return time.Duration(rand.Int63n(int64(wait) / 4))
}

// Probe GETs url up to opts.Attempts times. Any HTTP status (401
// included: the MCP endpoint requires auth) proves the route and
// the service answer. It never sends credentials and never claims.
func Probe(ctx context.Context, url string, opts Options) Report {
	if opts.Attempts <= 0 {
		opts.Attempts = 4
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 12 * time.Second
	}
	if opts.BaseWait <= 0 {
		opts.BaseWait = 2 * time.Second
	}
	client := opts.Client
	if client == nil {
		client = &http.Client{}
	}
	sleep := opts.Sleep
	if sleep == nil {
		sleep = time.Sleep
	}
	rep := Report{URL: url}
	for n := 1; n <= opts.Attempts; n++ {
		if n > 1 {
			sleep(Backoff(opts.BaseWait, n-1, opts.Jitter))
		}
		att := probeOnce(ctx, client, url, opts.Timeout)
		att.Number = n
		rep.Attempts = append(rep.Attempts, att)
		if att.Class == ClassOK {
			rep.Healthy = true
			rep.Guidance = "route and service answer; proceed, verifying claim state before any re-claim"
			return rep
		}
		if att.Class == ClassHTTPError {
			rep.Guidance = "route answers but the service returns 5xx: this is a service-side " +
				"failure, not an egress cut; check the service logs before retrying claims, " +
				"and verify claim state before any re-claim"
			return rep
		}
	}
	rep.Guidance = "no HTTP response after retries: treat as route/egress failure, " +
		"not a hung service; do not restart GemBridge blindly and do not re-claim " +
		"blindly - first verify claim state by an independent path (server queue " +
		"or a later successful read), then retry reads with backoff"
	return rep
}

func probeOnce(ctx context.Context, client *http.Client, url string, timeout time.Duration) Attempt {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Attempt{Class: ClassOther, Error: err.Error()}
	}
	start := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(start)
	if err != nil {
		return Attempt{Class: Classify(err), Latency: latency, Error: trimErr(err)}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 500 {
		return Attempt{Class: ClassHTTPError, StatusCode: resp.StatusCode, Latency: latency}
	}
	return Attempt{Class: ClassOK, StatusCode: resp.StatusCode, Latency: latency}
}

func trimErr(err error) string {
	msg := fmt.Sprint(err)
	if len(msg) > 300 {
		return msg[:300]
	}
	return msg
}
