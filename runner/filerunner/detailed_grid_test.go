//nolint:testpackage // Exercise the file runner with local browser fixtures.
package filerunner

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gosom/scrapemate"
	"github.com/stretchr/testify/require"

	"github.com/gosom/google-maps-scraper/gmaps"
	"github.com/gosom/google-maps-scraper/grid"
	"github.com/gosom/google-maps-scraper/runner"
)

func TestSQLiteDetailedGridBrowserResume(t *testing.T) {
	if os.Getenv("GMAPS_TEST_BROWSER") != "1" {
		t.Skip("set GMAPS_TEST_BROWSER=1 to run with local Playwright and Chromium")
	}

	t.Setenv("SCRAPEMATE_SKIP_PLAYWRIGHT_BROWSER_INSTALL", "1")

	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()

	firstRun, interrupt := context.WithCancel(ctx)
	defer interrupt()

	const cellCount = gridBatchSize + 1

	var visits [cellCount]atomic.Int32

	var interrupted atomic.Bool

	detailPages := map[string]string{}

	for _, id := range []string{"0", "1", strconv.Itoa(gridBatchSize)} {
		place := make([]any, 79)
		place[9] = []any{nil, nil, 35, 33}
		place[11] = "Cafe " + id
		place[78] = "place-" + id
		payload, err := json.Marshal([]any{nil, nil, nil, nil, nil, nil, place})
		require.NoError(t, err)

		value, err := json.Marshal(")]}'" + string(payload))
		require.NoError(t, err)

		detailPages[id] = fmt.Sprintf("<script>window.APP_INITIALIZATION_STATE = [null,null,null,[[null,null,null,null,null,null,%s]]];</script>", value)
	}

	mux := http.NewServeMux()
	server := httptest.NewServer(mux)

	defer server.Close()

	mux.HandleFunc("/search/{cell}", func(w http.ResponseWriter, req *http.Request) {
		id := req.PathValue("cell")

		i, err := strconv.Atoi(id)
		if err != nil || i < 0 || i >= len(visits) {
			http.NotFound(w, req)
			return
		}

		visits[i].Add(1)
		w.Header().Set("Content-Type", "text/html")

		if _, ok := detailPages[id]; ok {
			_, _ = fmt.Fprintf(w, `<div role="feed"><div jsaction=""><a href="%s/maps/place/%d">Cafe</a></div></div>`, server.URL, i)

			return
		}

		_, _ = fmt.Fprint(w, `<div role="feed">No results</div>`)
	})
	mux.HandleFunc("/maps/place/{cell}", func(w http.ResponseWriter, req *http.Request) {
		id := req.PathValue("cell")

		w.Header().Set("Content-Type", "text/html")

		if id == "1" && !interrupted.Swap(true) {
			interrupt()

			_, _ = fmt.Fprint(w, "<p>Interrupted place</p>")

			return
		}

		_, _ = fmt.Fprint(w, detailPages[id])
	})

	cfg := &runner.Config{
		SQLite: true, Resume: true, Concurrency: 1,
		ResultsFile: filepath.Join(t.TempDir(), "results.db"),
		GridBBox:    "34.1,32.999,35.002,33.001",
	}

	box, err := grid.ParseBoundingBox(cfg.GridBBox)
	require.NoError(t, err)
	require.Equal(t, cellCount, grid.EstimateCellCount(box, 1))

	run := func(ctx context.Context, wantCells int) error {
		r := &fileRunner{cfg: cfg}
		require.NoError(t, r.setWriters())

		defer func() { require.NoError(t, r.Close(t.Context())) }()

		require.NoError(t, r.setAppConfig())
		require.True(t, r.usesGridBatches())

		jobs, err := runner.GridSeedJobs("en", strings.NewReader("cafes"), 0, false, box, 1, 15, nil, nil, false,
			runner.WithSeedIDPrefix("input:"), runner.WithGridResumeValidation())
		require.NoError(t, err)

		_, runErr := r.runGridBatches(ctx, func(yield func(scrapemate.IJob) bool) {
			i := 0

			for job := range jobs {
				seed, ok := job.(*gmaps.GmapJob)
				require.True(t, ok)

				seed.URL = fmt.Sprintf("%s/search/%d", server.URL, i)
				i++

				if !yield(seed) {
					return
				}
			}
		})

		var checkpoints, places int

		require.NoError(t, r.sqlite.db.QueryRow("SELECT count(*) FROM completed_searches").Scan(&checkpoints))
		require.Equal(t, wantCells, checkpoints)
		require.NoError(t, r.sqlite.db.QueryRow("SELECT count(*) FROM places").Scan(&places))

		if wantCells == cellCount {
			require.Equal(t, len(detailPages), places)
		} else {
			require.Equal(t, 1, places)
		}

		return runErr
	}

	require.ErrorIs(t, run(firstRun, 1), context.Canceled)
	require.NoError(t, run(ctx, cellCount))
	require.NoError(t, run(ctx, cellCount))

	for i := range visits {
		want := int32(1)
		if i == 1 {
			want = 2
		}

		require.Equalf(t, want, visits[i].Load(), "cell %d", i)
	}
}
