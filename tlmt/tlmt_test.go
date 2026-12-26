package tlmt_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/gosom/google-maps-scraper/tlmt"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestNewEvent(t *testing.T) {
	original := http.DefaultTransport

	t.Cleanup(func() { http.DefaultTransport = original })

	requests := 0
	http.DefaultTransport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		requests++

		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader("192.0.2.1")),
		}, nil
	})

	t.Setenv("DISABLE_TELEMETRY", "1")

	props := map[string]any{"job_count": 3}
	event := tlmt.NewEvent("file_runner", props)

	if requests != 0 || event.AnonymousID != "" || len(event.Properties) != 1 {
		t.Fatalf("opt-out made %d requests and returned %+v", requests, event)
	}

	props["job_count"] = 99

	if event.Name != "file_runner" || event.Properties["job_count"] != 3 {
		t.Fatalf("unexpected event: %+v", event)
	}

	t.Setenv("DISABLE_TELEMETRY", "0")

	first := tlmt.NewEvent("one", map[string]any{"error": "first job"})
	second := tlmt.NewEvent("two", nil)

	if first.AnonymousID == "" || first.AnonymousID != second.AnonymousID {
		t.Fatal("expected a persistent identifier when telemetry is enabled")
	}

	if _, ok := second.Properties["error"]; ok {
		t.Fatal("second event inherited the first job's error")
	}
}
