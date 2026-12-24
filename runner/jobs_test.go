package runner_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gosom/scrapemate"
	"github.com/stretchr/testify/require"

	"github.com/gosom/google-maps-scraper/gmaps"
	"github.com/gosom/google-maps-scraper/grid"
	"github.com/gosom/google-maps-scraper/runner"
)

func TestCreateGridSeedJobsRejectsInvalidZoom(t *testing.T) {
	t.Parallel()

	bbox := grid.BoundingBox{
		MinLat: 40.30,
		MinLon: -3.80,
		MaxLat: 40.50,
		MaxLon: -3.60,
	}

	_, err := runner.CreateGridSeedJobs(
		"en",
		strings.NewReader("coffee"),
		10,
		false,
		bbox,
		1.0,
		0,
		nil,
		nil,
		false,
	)
	if err == nil || !strings.Contains(err.Error(), "invalid zoom level") {
		t.Fatalf("expected invalid zoom level error, got %v", err)
	}
}

func TestCreateSeedJobsRejectsEmptyQueryBeforeCustomID(t *testing.T) {
	t.Parallel()

	_, err := runner.CreateSeedJobs(
		false,
		"en",
		strings.NewReader("  #!#my-id\n"),
		10,
		false,
		"",
		15,
		10000,
		nil,
		nil,
		false,
	)
	if err == nil || !strings.Contains(err.Error(), "empty query text") {
		t.Fatalf("expected empty query text error, got %v", err)
	}
}

func TestCreateGridSeedJobsRejectsEmptyQueryBeforeCustomID(t *testing.T) {
	t.Parallel()

	bbox := grid.BoundingBox{
		MinLat: 40.30,
		MinLon: -3.80,
		MaxLat: 40.50,
		MaxLon: -3.60,
	}

	_, err := runner.CreateGridSeedJobs(
		"en",
		strings.NewReader(" #!#my-id\n"),
		10,
		false,
		bbox,
		1.0,
		15,
		nil,
		nil,
		false,
	)
	if err == nil || !strings.Contains(err.Error(), "empty query text") {
		t.Fatalf("expected empty query text error, got %v", err)
	}
}

func TestCreateSeedJobsSkipsCompletedInputs(t *testing.T) {
	t.Parallel()

	jobs, err := runner.CreateSeedJobs(
		false,
		"en",
		strings.NewReader("coffee\ntea\n"),
		10,
		false,
		"",
		15,
		10000,
		nil,
		nil,
		false,
		runner.WithDeterministicSeedIDs(),
		runner.WithCompletedInputSkipper(func(inputID string) bool {
			return strings.HasPrefix(inputID, "resume:")
		}),
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(jobs) != 0 {
		t.Fatalf("expected completed deterministic inputs to be skipped, got %d jobs", len(jobs))
	}
}

func TestCreateSeedJobsAddsCompletionTracker(t *testing.T) {
	t.Parallel()

	tracker := &recordingSeedTracker{}

	jobs, err := runner.CreateSeedJobs(
		false,
		"en",
		strings.NewReader("coffee\n"),
		10,
		false,
		"",
		15,
		10000,
		nil,
		nil,
		false,
		runner.WithCompletionTracker(tracker),
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	job, ok := jobs[0].(*gmaps.GmapJob)
	if !ok {
		t.Fatalf("expected *gmaps.GmapJob, got %T", jobs[0])
	}

	if job.CompletionTracker != tracker {
		t.Fatalf("completion tracker was not attached")
	}
}

type recordingSeedTracker struct{}

func (t *recordingSeedTracker) SeedDiscovered(string, int) error {
	return nil
}

func TestFastSeedJobEmailExtraction(t *testing.T) {
	t.Parallel()

	// Answer CONNECT locally so the restricted email client never needs external DNS or HTTP.
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || r.Host != "93.184.216.34:80" {
			t.Errorf("unexpected proxy request %s %s", r.Method, r.Host)
			return
		}

		conn, rw, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()

		if _, err := fmt.Fprint(conn, "HTTP/1.1 200 OK\r\n\r\n"); err != nil {
			t.Error(err)
			return
		}

		req, err := http.ReadRequest(rw.Reader)
		if err != nil {
			t.Error(err)
			return
		}
		defer req.Body.Close()

		body := `<a href="/contact">Contact</a>`
		if req.URL.Path == "/contact" {
			body = `<a href="mailto:hello@example.org">Email</a>`
		}

		if _, err := fmt.Fprintf(conn, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\n\r\n%s", len(body), body); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(proxy.Close)

	ctx := gmaps.WithEmailProxies(t.Context(), []string{proxy.URL})
	items := make([]any, 1, 4)

	for i, site := range []string{"http://93.184.216.34", "http://127.0.0.1", ""} {
		business := make([]any, 79)
		business[7] = []any{site}
		business[9] = []any{nil, nil, 34.7, 33.0}
		business[11] = fmt.Sprintf("Cafe %d", i)
		business[78] = fmt.Sprintf("place-%d", i)
		item := make([]any, 15)
		item[14] = business
		items = append(items, item)
	}

	body, err := json.Marshal([]any{[]any{nil, items}})
	require.NoError(t, err)

	for _, enabled := range []bool{false, true} {
		jobs, err := runner.CreateSeedJobs(true, "en", strings.NewReader("coffee"),
			1, enabled, "34.7,33.0", 15, 100000, nil, nil, false)
		require.NoError(t, err)
		require.Len(t, jobs, 1)

		data, next, err := jobs[0].Process(ctx, &scrapemate.Response{
			Body: append([]byte(")]}'\n"), body...),
		})
		require.NoError(t, err)
		require.Empty(t, next)

		entries, ok := data.([]*gmaps.Entry)
		require.True(t, ok)
		require.Len(t, entries, 3)

		for _, entry := range entries {
			if enabled && entry.PlaceID == "place-0" {
				require.Equal(t, []string{"hello@example.org"}, entry.Emails)
			} else {
				require.Empty(t, entry.Emails)
			}
		}
	}
}

func TestGridSeedJobsLazy(t *testing.T) {
	t.Parallel()

	box := grid.BoundingBox{MinLat: 40.706, MinLon: -74.052, MaxLat: 40.810, MaxLon: -73.919}
	checked := 0
	jobs, err := runner.GridSeedJobs("en", strings.NewReader("cafes"), 1, false, box, 4, 15, nil, nil, false,
		runner.WithFastGrid(true), runner.WithSeedIDPrefix("input:"), runner.WithCompletedInputSkipper(func(string) bool {
			checked++
			return false
		}))
	require.NoError(t, err)
	require.Zero(t, checked)

	for job := range jobs {
		require.IsType(t, &gmaps.SearchJob{}, job)
		break
	}

	require.Equal(t, 1, checked)
}

func TestFastGridConflictingInputIDs(t *testing.T) {
	t.Parallel()

	const input = "cafes#!#id\nbars#!#id"

	box := grid.BoundingBox{MinLat: 34, MinLon: 32, MaxLat: 35, MaxLon: 33}
	_, err := runner.GridSeedJobs("en", strings.NewReader(input), 1, false, box, 1, 15, nil, nil, false,
		runner.WithFastGrid(false), runner.WithSeedIDPrefix("input:"))
	require.NoError(t, err)

	_, err = runner.GridSeedJobs("en", strings.NewReader(input), 1, false, box, 1, 15, nil, nil, false,
		runner.WithFastGrid(false), runner.WithSeedIDPrefix("input:"), runner.WithGridResumeValidation())
	require.ErrorContains(t, err, "different searches share input ID")
}

func TestFastGridResumeRejectsAmbiguousCellIDs(t *testing.T) {
	t.Parallel()

	box := grid.BoundingBox{MinLat: 34, MinLon: 32, MaxLat: 34.0000004, MaxLon: 32.0000004}
	_, err := runner.GridSeedJobs("en", strings.NewReader("cafes"), 1, false, box, 0.00002, 15, nil, nil, false,
		runner.WithFastGrid(false), runner.WithSeedIDPrefix("input:"), runner.WithGridResumeValidation())
	require.ErrorContains(t, err, "too close for distinct SQLite input IDs")
}
