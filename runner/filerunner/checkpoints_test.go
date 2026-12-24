//nolint:testpackage // Exercise SQLite checkpoints without launching a browser.
package filerunner

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/gosom/scrapemate"
	"github.com/stretchr/testify/require"

	"github.com/gosom/google-maps-scraper/gmaps"
	"github.com/gosom/google-maps-scraper/grid"
	"github.com/gosom/google-maps-scraper/runner"
)

func TestSQLiteResumeAfterInterruption(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "results.db")

	ctx, stop := context.WithCancelCause(t.Context())
	defer stop(nil)

	seeds := func() []scrapemate.IJob {
		jobs, err := runner.CreateSeedJobs(false, "en", strings.NewReader("a\nb\nc\nd\na"), 2,
			false, "", 15, 0, nil, nil, false, runner.WithSeedIDPrefix("input:"))
		require.NoError(t, err)

		return jobs
	}

	w, err := newSQLiteWriter(path)
	require.NoError(t, err)
	pending, err := w.pendingSeeds(ctx, seeds(), stop)
	require.NoError(t, err)
	require.Len(t, pending, 4)

	// A commits, B is interrupted after one of two results, C is empty, D fails.
	a, b := pending[0].GetID(), pending[1].GetID()
	require.NoError(t, w.checkpoints.SeedDiscovered(a, 1))
	require.NoError(t, w.checkpoints.SeedDiscovered(b, 2))
	require.NoError(t, w.write(ctx, []*gmaps.Entry{{ID: a, PlaceID: "one"}, {ID: b, PlaceID: "two"}}))
	require.Error(t, w.write(ctx, &gmaps.Entry{ID: b, Latitude: math.NaN()}))

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(`<div role="feed"></div>`))
	require.NoError(t, err)
	_, _, err = pending[2].Process(ctx, &scrapemate.Response{Document: doc})
	require.NoError(t, err)
	_, _, err = pending[3].Process(ctx, &scrapemate.Response{Document: doc, StatusCode: 429})
	require.Error(t, err)
	require.NoError(t, w.db.Close())

	reopened, err := newSQLiteWriter(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, reopened.db.Close()) })

	left, err := reopened.pendingSeeds(ctx, seeds(), stop)
	require.NoError(t, err)
	require.Len(t, left, 2)
	require.Equal(t, b, left[0].GetID())
	require.Equal(t, pending[3].GetID(), left[1].GetID())
}

func TestSQLiteResumeGrid(t *testing.T) {
	t.Parallel()

	w, err := newSQLiteWriter(filepath.Join(t.TempDir(), "results.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, w.db.Close()) })

	ctx, stop := context.WithCancelCause(t.Context())
	defer stop(nil)

	box := grid.BoundingBox{MinLat: 1, MaxLat: 1.015, MinLon: 2, MaxLon: 2.005}
	w.bounds = &box
	seeds := func(depth int) []scrapemate.IJob {
		jobs, err := runner.CreateGridSeedJobs("en", strings.NewReader("cafes"), depth, false,
			box, 1, 15, nil, nil, false, runner.WithSeedIDPrefix("input:"))
		require.NoError(t, err)

		return jobs
	}

	jobs, err := w.pendingSeeds(ctx, seeds(1), stop)
	require.NoError(t, err)
	require.Len(t, jobs, 2)
	require.NoError(t, w.checkpoints.SeedDiscovered(jobs[0].GetID(), 1))
	require.NoError(t, w.write(ctx, &gmaps.Entry{ID: jobs[0].GetID(), Latitude: 9, Longtitude: 9}))

	var count int
	require.NoError(t, w.db.QueryRow("SELECT count(*) FROM places").Scan(&count))
	require.Zero(t, count)

	left, err := w.pendingSeeds(ctx, seeds(1), stop)
	require.NoError(t, err)
	require.Len(t, left, 1)
	require.Equal(t, jobs[1].GetID(), left[0].GetID())
	require.NoError(t, w.checkpoints.SeedDiscovered(left[0].GetID(), 0))

	left, err = w.pendingSeeds(ctx, seeds(1), stop)
	require.NoError(t, err)
	require.Empty(t, left)
	left, err = w.pendingSeeds(ctx, seeds(2), stop)
	require.NoError(t, err)
	require.Len(t, left, 2)
}

func TestSQLiteResumeCheckpointFailure(t *testing.T) {
	t.Parallel()

	w, err := newSQLiteWriter(filepath.Join(t.TempDir(), "results.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, w.db.Close()) })

	ctx, stop := context.WithCancelCause(t.Context())
	defer stop(nil)

	job := gmaps.NewGmapJob("id", "en", "cafes", 1, false, "", 15)
	_, err = w.pendingSeeds(ctx, []scrapemate.IJob{job}, stop)
	require.NoError(t, err)
	_, err = w.db.Exec("DROP TABLE completed_searches")
	require.NoError(t, err)

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(`<div role="feed"></div>`))
	require.NoError(t, err)
	_, _, err = job.Process(ctx, &scrapemate.Response{Document: doc})
	require.ErrorContains(t, err, "save SQLite checkpoint")
	require.ErrorIs(t, context.Cause(ctx), err)
	require.Contains(t, w.checkpoints.pending, job.ID)
}

func TestSQLiteFastResume(t *testing.T) {
	t.Parallel()

	w, err := newSQLiteWriter(filepath.Join(t.TempDir(), "results.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, w.db.Close()) })

	ctx, stop := context.WithCancelCause(t.Context())
	defer stop(nil)

	w.skipExisting = true
	pending := func(radius float64) []scrapemate.IJob {
		seeds, err := runner.CreateSeedJobs(true, "en", strings.NewReader("cafes#!#test"), 2,
			false, "35,33", 15, radius, nil, nil, false)
		require.NoError(t, err)
		seeds, err = w.pendingSeeds(ctx, seeds, stop)
		require.NoError(t, err)
		w.configureSeeds(seeds, stop, nil)

		return seeds
	}

	// Saving page one followed by a failed page must leave the query retryable.
	jobs := pending(1000)
	first, next, err := jobs[0].Process(ctx, fastPage(t, 0, 20))
	require.NoError(t, err)
	require.Len(t, next, 1)
	require.NoError(t, w.write(ctx, first))
	_, _, err = next[0].Process(ctx, &scrapemate.Response{StatusCode: 429})
	require.Error(t, err)

	jobs = pending(1000)
	require.Len(t, jobs, 1)
	first, next, err = jobs[0].Process(ctx, fastPage(t, 0, 20))
	require.NoError(t, err)
	require.Empty(t, first)
	require.Len(t, next, 1)
	last, next, err := next[0].Process(ctx, fastPage(t, 20, 2))
	require.NoError(t, err)
	require.Empty(t, next)
	require.Len(t, last, 2)
	require.Contains(t, w.checkpoints.pending, "test")
	require.NoError(t, w.write(ctx, last))
	require.Empty(t, pending(1000))

	// A different radius starts a separate search. Delay the first batch's write
	// until the empty final batch has already been processed.
	jobs = pending(2000)
	require.Len(t, jobs, 1)
	first, next, err = jobs[0].Process(ctx, fastPage(t, 22, 20))
	require.NoError(t, err)
	require.Len(t, next, 1)
	_, _, err = next[0].Process(ctx, fastPage(t, 0, 0))
	require.NoError(t, err)
	require.Contains(t, w.checkpoints.pending, "test")
	require.NoError(t, w.write(ctx, first))
	require.Empty(t, pending(2000))

	detailed := gmaps.NewGmapJob("test", "en", "cafes", 2, false, "35,33", 15)
	left, err := w.pendingSeeds(ctx, []scrapemate.IJob{detailed}, stop)
	require.NoError(t, err)
	require.Len(t, left, 1)
}

func fastPage(t *testing.T, offset, count int) *scrapemate.Response {
	t.Helper()

	items := make([]any, 1, count+1)
	for i := range count {
		business := make([]any, 79)
		business[9] = []any{nil, nil, 35, 33}
		business[11] = fmt.Sprintf("Cafe %d", offset+i)
		business[78] = fmt.Sprintf("place-%d", offset+i)
		item := make([]any, 15)
		item[14] = business
		items = append(items, item)
	}

	body, err := json.Marshal([]any{[]any{nil, items}})
	require.NoError(t, err)

	return &scrapemate.Response{StatusCode: 200, Body: append([]byte(")]}'\n"), body...)}
}

func fastGrid(t *testing.T, box grid.BoundingBox, strict bool) []scrapemate.IJob {
	t.Helper()

	jobs, err := runner.CreateGridSeedJobs("en", strings.NewReader("cafes"), 2, false, box, 1, 15, nil, nil, false,
		runner.WithFastGrid(strict), runner.WithSeedIDPrefix("input:"))
	require.NoError(t, err)

	return jobs
}

func TestFastGridOverlap(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	box := grid.BoundingBox{MinLat: 34.993, MaxLat: 35.007, MinLon: 32.999, MaxLon: 33.001}
	jobs := fastGrid(t, box, true)
	require.Len(t, jobs, 2)
	first, _, err := jobs[0].Process(ctx, fastPage(t, 0, 20))
	require.NoError(t, err)
	require.Len(t, first, 20)

	// A page entirely shared with another cell must still advance this search.
	second, next, err := jobs[1].Process(ctx, fastPage(t, 0, 20))
	require.NoError(t, err)
	require.Empty(t, second)
	require.Len(t, next, 1)
	last, _, err := next[0].Process(ctx, fastPage(t, 20, 1))
	require.NoError(t, err)
	require.Len(t, last, 1)
}

func TestFastGridStrict(t *testing.T) {
	t.Parallel()

	// The fixture is within 1 km of the center but south of the box.
	box := grid.BoundingBox{MinLat: 35.001, MaxLat: 35.002, MinLon: 32.999, MaxLon: 33.001}
	loose := fastGrid(t, box, false)[0]
	entries, _, err := loose.Process(t.Context(), fastPage(t, 0, 1))
	require.NoError(t, err)
	require.Len(t, entries, 1)

	strict, ok := fastGrid(t, box, true)[0].(*gmaps.SearchJob)
	require.True(t, ok)

	strict.SkipPlace = func(context.Context, *gmaps.Entry) bool {
		t.Fatal("out-of-bounds result reached place lookup")
		return false
	}
	entries, _, err = strict.Process(t.Context(), fastPage(t, 0, 1))
	require.NoError(t, err)
	require.Empty(t, entries)
}

func TestSQLiteFastGridResume(t *testing.T) {
	t.Parallel()

	w, err := newSQLiteWriter(filepath.Join(t.TempDir(), "results.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, w.db.Close()) })

	ctx, stop := context.WithCancelCause(t.Context())
	defer stop(nil)

	w.skipExisting = true
	box := grid.BoundingBox{MinLat: 34.993, MaxLat: 35.007, MinLon: 32.999, MaxLon: 33.001}
	pending := func(strict bool) []scrapemate.IJob {
		jobs, err := w.pendingSeeds(ctx, fastGrid(t, box, strict), stop)
		require.NoError(t, err)
		w.configureSeeds(jobs, stop, nil)

		return jobs
	}

	jobs := pending(true)
	require.Len(t, jobs, 2)
	first, _, err := jobs[0].Process(ctx, fastPage(t, 0, 1))
	require.NoError(t, err)
	require.NoError(t, w.write(ctx, first))

	remaining := pending(true)
	require.Len(t, remaining, 1)
	require.Equal(t, jobs[1].GetID(), remaining[0].GetID())
	second, _, err := remaining[0].Process(ctx, fastPage(t, 0, 1))
	require.NoError(t, err)
	require.Empty(t, second)
	require.Empty(t, pending(true))
	require.Len(t, pending(false), 2)

	var inputs int
	require.NoError(t, w.db.QueryRow("SELECT COUNT(DISTINCT input_id) FROM place_inputs").Scan(&inputs))
	require.Equal(t, 2, inputs)
}

func TestSQLiteFastGridBatches(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	var requests atomic.Int32

	const pageSize = 20

	firstPage := fastPage(t, 0, pageSize).Body
	lastPage := fastPage(t, pageSize, 1).Body

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		requests.Add(1)

		if strings.Contains(req.URL.Query().Get("pb"), "!8i20!") {
			_, _ = w.Write(lastPage)
			return
		}

		_, _ = w.Write(firstPage)
	}))
	defer server.Close()

	cfg := &runner.Config{
		FastMode: true, SQLite: true, Resume: true, Concurrency: 4,
		ResultsFile: filepath.Join(t.TempDir(), "results.db"),
		GridBBox:    "34.103,32.999,35.902,33.001",
	}

	openRunner := func() *fileRunner {
		r := &fileRunner{cfg: cfg}
		require.NoError(t, r.setWriters())
		require.NoError(t, r.setAppConfig())

		return r
	}

	// The first two batches overlap at the fixture (35,33). The last has a single cell.
	box, err := grid.ParseBoundingBox(cfg.GridBBox)
	require.NoError(t, err)
	require.Equal(t, 2*gridBatchSize+1, grid.EstimateCellCount(box, 1))

	run := func(r *fileRunner, interrupt bool) {
		runCtx, stop := context.WithCancel(ctx)
		defer stop()

		jobs, err := runner.GridSeedJobs("en", strings.NewReader("cafes"), 2, false, box, 1, 15, nil, nil, false,
			runner.WithFastGrid(true), runner.WithSeedIDPrefix("input:"))
		require.NoError(t, err)

		count, err := r.runGridBatches(runCtx, func(yield func(scrapemate.IJob) bool) {
			generated := 0
			for seed := range jobs {
				if generated == gridBatchSize && interrupt {
					// Limit generation to one batch before the first searches finish.
					require.EqualValues(t, 2*gridBatchSize, requests.Load())
					stop()
				}

				job, ok := seed.(*gmaps.SearchJob)
				require.True(t, ok)

				job.URL = server.URL
				generated++

				if !yield(job) {
					return
				}
			}
		})

		if interrupt {
			require.ErrorIs(t, err, context.Canceled)
			require.Equal(t, gridBatchSize, count)
		} else {
			require.NoError(t, err)
			require.Equal(t, 2*gridBatchSize+1, count)
		}
	}

	r := openRunner()
	run(r, true)
	require.EqualValues(t, 2*gridBatchSize, requests.Load())
	require.NoError(t, r.Close(context.Background()))

	r = openRunner()

	t.Cleanup(func() { require.NoError(t, r.Close(context.Background())) })
	run(r, false)
	require.EqualValues(t, 2*(2*gridBatchSize+1), requests.Load())
	run(r, false)
	require.EqualValues(t, 2*(2*gridBatchSize+1), requests.Load())

	var places, inputs, checkpoints int
	require.NoError(t, r.sqlite.db.QueryRow(`SELECT count(*), (SELECT count(*) FROM place_inputs),
		(SELECT count(*) FROM completed_searches) FROM places`).Scan(&places, &inputs, &checkpoints))
	require.Equal(t, pageSize+1, places)
	require.GreaterOrEqual(t, inputs, 2)
	require.Equal(t, 2*gridBatchSize+1, checkpoints)
}

func TestSQLiteFastGridInactivityStopsBatching(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, req *http.Request) {
		select {
		case <-ctx.Done():
		case <-req.Context().Done():
		}
	}))
	defer server.Close()

	r := &fileRunner{cfg: &runner.Config{
		FastMode: true, SQLite: true, Concurrency: 1,
		ResultsFile:              filepath.Join(t.TempDir(), "results.db"),
		GridBBox:                 "34.103,32.999,35.902,33.001",
		ExitOnInactivityDuration: 100 * time.Millisecond,
	}}
	require.NoError(t, r.setWriters())
	t.Cleanup(func() { require.NoError(t, r.Close(t.Context())) })
	require.NoError(t, r.setAppConfig())

	count, err := r.runGridBatches(ctx, func(yield func(scrapemate.IJob) bool) {
		for i := range gridBatchSize + 1 {
			job := gmaps.NewSearchJob(&gmaps.MapSearchParams{Query: "cafes"})
			job.URL = server.URL
			job.ID = fmt.Sprint(i)

			if !yield(job) {
				return
			}
		}
	})
	require.ErrorIs(t, err, scrapemate.ErrInactivityTimeout)
	require.Equal(t, gridBatchSize, count)
}
