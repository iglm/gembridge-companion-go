package routehealth

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestProbeHealthyOn401(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 401, Body: io.NopCloser(strings.NewReader("unauthorized"))}, nil
	})}
	rep := Probe(context.Background(), "https://example.invalid/mcp", Options{Client: client, Sleep: func(time.Duration) {}})
	if !rep.Healthy || len(rep.Attempts) != 1 || rep.Attempts[0].StatusCode != 401 {
		t.Fatalf("expected healthy 401 in one attempt, got %+v", rep)
	}
}

func TestProbeRetriesEmptyReplyThenRecovers(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls < 3 {
			return nil, errors.New("empty reply from server")
		}
		return &http.Response{StatusCode: 401, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	var waits []time.Duration
	rep := Probe(context.Background(), "https://example.invalid/mcp", Options{
		Client: client, Attempts: 4, BaseWait: time.Second,
		Sleep: func(d time.Duration) { waits = append(waits, d) },
	})
	if !rep.Healthy || len(rep.Attempts) != 3 {
		t.Fatalf("expected recovery on third attempt, got %+v", rep)
	}
	if len(waits) != 2 || waits[0] != time.Second || waits[1] != 2*time.Second {
		t.Fatalf("expected backoff 1s,2s got %v", waits)
	}
	if rep.Attempts[0].Class != ClassEmptyReply {
		t.Fatalf("expected empty_reply class, got %s", rep.Attempts[0].Class)
	}
}

func TestProbeAllFailGuidance(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return nil, errors.New("empty reply from server")
	})}
	rep := Probe(context.Background(), "https://example.invalid/mcp", Options{
		Client: client, Attempts: 2, Sleep: func(time.Duration) {},
	})
	if rep.Healthy || !strings.Contains(rep.Guidance, "do not re-claim") {
		t.Fatalf("expected unhealthy with verify-before-reclaim guidance, got %+v", rep)
	}
}

func TestClassifyAndBackoffCap(t *testing.T) {
	if got := Classify(errors.New("dial tcp: connection refused")); got != ClassUnreachable {
		t.Fatalf("classify refused = %s", got)
	}
	if got := Backoff(30*time.Second, 5, nil); got != 60*time.Second {
		t.Fatalf("backoff cap = %v", got)
	}
}

func TestProbeHTTP500IsServiceErrorNotHealthy(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader("down"))}, nil
	})}
	rep := Probe(context.Background(), "https://example.invalid/mcp",
		Options{Client: client, Sleep: func(time.Duration) {}})
	if rep.Healthy {
		t.Fatalf("503 reported healthy: %+v", rep)
	}
	if len(rep.Attempts) != 1 || rep.Attempts[0].Class != ClassHTTPError {
		t.Fatalf("expected one http_error attempt, got %+v", rep.Attempts)
	}
	if !strings.Contains(rep.Guidance, "service-side") {
		t.Fatalf("guidance does not name service failure: %q", rep.Guidance)
	}
}
