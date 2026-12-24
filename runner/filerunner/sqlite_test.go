//nolint:testpackage // Exercise the file runner's result channel without a browser.
package filerunner

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/gosom/scrapemate"
	"github.com/stretchr/testify/require"

	"github.com/gosom/google-maps-scraper/exiter"
	"github.com/gosom/google-maps-scraper/gmaps"
	"github.com/gosom/google-maps-scraper/runner"
)

type sqliteCompletionMonitor struct {
	exiter.Exiter
	onCompleted func()
}

func (m sqliteCompletionMonitor) IncrPlacesCompleted(int) {
	m.onCompleted()
}

func TestSQLiteDetailedCompletionFollowsEnrichedWrite(t *testing.T) {
	t.Parallel()

	ctx, stop := context.WithCancelCause(t.Context())
	defer stop(nil)

	w, err := newSQLiteWriter(filepath.Join(t.TempDir(), "results.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, w.db.Close()) })

	seed := gmaps.NewGmapJob("cell", "en", "cafes", 1, true, "35,33", 15)
	seeds, err := w.pendingSeeds(ctx, []scrapemate.IJob{seed}, stop)
	require.NoError(t, err)

	completed := 0
	monitor := sqliteCompletionMonitor{
		Exiter: exiter.New(),
		onCompleted: func() {
			var places, checkpoints int

			var email string

			require.NoError(t, w.db.QueryRow("SELECT count(*) FROM places").Scan(&places))
			require.NoError(t, w.db.QueryRow("SELECT count(*) FROM completed_searches").Scan(&checkpoints))
			require.Equal(t, 1, places)
			require.Equal(t, 1, checkpoints)
			require.NoError(t, w.db.QueryRow("SELECT json_extract(data, '$.emails[0]') FROM places").Scan(&email))
			require.Equal(t, "cafe@example.com", email)

			completed++
		},
	}
	w.configureSeeds(seeds, stop, monitor)

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(
		`<div role="feed"><div jsaction=""><a href="https://www.google.com/maps/place/Cafe">Cafe</a></div></div>`))
	require.NoError(t, err)
	_, children, err := seed.Process(ctx, &scrapemate.Response{Document: doc})
	require.NoError(t, err)
	require.Len(t, children, 1)

	placeData := make([]any, 79)
	placeData[7] = []any{"https://example.com"}
	placeData[11] = "Cafe"
	placeData[78] = "test-cafe"
	payload, err := json.Marshal([]any{nil, nil, nil, nil, nil, nil, placeData})
	require.NoError(t, err)

	_, enrichment, err := children[0].Process(ctx, &scrapemate.Response{Meta: map[string]any{"json": payload}})
	require.NoError(t, err)
	require.Len(t, enrichment, 1)
	require.False(t, children[0].UseInResults())

	interrupted, cancel := context.WithCancel(gmaps.WithRetryInterruptedEnrichment(ctx))
	cancel()

	partial, next, err := enrichment[0].Process(interrupted, &scrapemate.Response{Error: interrupted.Err()})
	require.ErrorIs(t, err, context.Canceled)
	require.Nil(t, partial)
	require.Empty(t, next)
	require.Contains(t, w.checkpoints.pending, seed.ID)
	require.Zero(t, completed)

	result, _, err := enrichment[0].Process(ctx, &scrapemate.Response{
		URL: "https://example.com", Body: []byte(`<a href="mailto:cafe@example.com">Contact</a>`),
	})
	require.NoError(t, err)
	require.Zero(t, completed)

	in := make(chan scrapemate.Result, 1)
	in <- scrapemate.Result{Job: enrichment[0], Data: result}

	close(in)
	require.NoError(t, w.Run(ctx, in))
	require.Equal(t, 1, completed)
}

func sqliteResults(t *testing.T, path string, fast bool, data any) {
	t.Helper()

	r := &fileRunner{cfg: &runner.Config{SQLite: true, ResultsFile: path, FastMode: fast}}
	require.NoError(t, r.setWriters())

	in := make(chan scrapemate.Result, 1)
	in <- scrapemate.Result{Data: data}

	close(in)

	require.NoError(t, r.writers[0].Run(t.Context(), in))
	require.NoError(t, r.Close(t.Context()))
}

func TestSQLiteReopen(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "places.db")
	sqliteResults(t, path, false, &gmaps.Entry{ID: "one", Cid: "42", Title: "Original"})

	entry := &gmaps.Entry{
		ID: "two", Cid: "42", PlaceID: "clinic", DataID: "data", Title: "Updated",
		Link:    "https://www.google.com/maps?cid=42&g_ep=old",
		WebSite: "https://example.com", Latitude: 35.1, Longtitude: 33.2,
		CompleteAddress: gmaps.Address{City: "Nicosia", Country: "CY"},
		ReviewRating:    4.5, ReviewCount: 12, Emails: []string{"test@example.com"},
	}
	sqliteResults(t, path, true, []*gmaps.Entry{entry, entry})

	db, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })

	var data string

	err = db.QueryRow(`SELECT data FROM places WHERE id = 1 AND google_place_id = 'clinic'
		AND title = 'Updated' AND city = 'Nicosia' AND country = 'CY' AND website = 'https://example.com'
		AND latitude = 35.1 AND longitude = 33.2 AND rating = 4.5 AND review_count = 12`).Scan(&data)
	require.NoError(t, err)

	raw, err := json.Marshal(entry)
	require.NoError(t, err)
	require.JSONEq(t, string(raw), data)

	var places, identities, inputs int

	err = db.QueryRow(`SELECT count(*), (SELECT count(*) FROM place_identities),
		(SELECT count(*) FROM place_inputs) FROM places`).Scan(&places, &identities, &inputs)
	require.NoError(t, err)
	require.Equal(t, 1, places)
	require.Equal(t, 4, identities)
	require.Equal(t, 2, inputs)
}

func TestSQLiteIdentityMatching(t *testing.T) {
	t.Parallel()

	w, err := newSQLiteWriter(filepath.Join(t.TempDir(), "results.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, w.db.Close()) })

	const link = "https://www.google.com/maps/place/test?g_ep="

	require.NoError(t, w.write(t.Context(), []*gmaps.Entry{
		{PlaceID: "A", Cid: "1", Link: link + "old"},
		{PlaceID: "B", Cid: "1", Link: link + "old"},
		{PlaceID: "B", Title: "Branch"},
		{Link: link + "new", Title: "First"},
		{PlaceID: "A", Title: "Original"},
		{Title: "Unknown"}, {Title: "Unknown"},
	}))

	var count int
	require.NoError(t, w.db.QueryRow("SELECT count(*) FROM places").Scan(&count))
	require.Equal(t, 4, count)

	var title string
	require.NoError(t, w.db.QueryRow(`SELECT title FROM places WHERE google_place_id = 'B'`).Scan(&title))
	require.Equal(t, "Branch", title)
}

func TestSQLiteBatchRollback(t *testing.T) {
	t.Parallel()

	w, err := newSQLiteWriter(filepath.Join(t.TempDir(), "results.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, w.db.Close()) })

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	w.stop = cancel

	in := make(chan scrapemate.Result, 2)
	in <- scrapemate.Result{Data: []*gmaps.Entry{{ID: "input", PlaceID: "first"}, {Latitude: math.NaN()}}}

	in <- scrapemate.Result{Data: &gmaps.Entry{PlaceID: "later"}}

	close(in)
	require.ErrorContains(t, w.Run(ctx, in), "NaN")
	require.ErrorIs(t, ctx.Err(), context.Canceled)
	require.Empty(t, in)

	var count int
	require.NoError(t, w.db.QueryRow(`SELECT (SELECT count(*) FROM places) +
		(SELECT count(*) FROM place_identities) + (SELECT count(*) FROM place_inputs)`).Scan(&count))
	require.Zero(t, count)
}

func TestSQLiteStrictGridFlushOnShutdown(t *testing.T) {
	t.Parallel()

	r := &fileRunner{cfg: &runner.Config{SQLite: true, ResultsFile: filepath.Join(t.TempDir(), "results.db"), GridBBox: "1,2,3,4"}}
	require.NoError(t, r.setWriters())
	t.Cleanup(func() { require.NoError(t, r.Close(t.Context())) })
	require.NoError(t, r.filterGridWriters())

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	in := make(chan scrapemate.Result, 2)
	in <- scrapemate.Result{Data: &gmaps.Entry{Title: "outside", Latitude: 5, Longtitude: 6}}

	in <- scrapemate.Result{Data: &gmaps.Entry{Title: "inside", Latitude: 2, Longtitude: 3}}

	close(in)
	require.NoError(t, r.writers[0].Run(ctx, in))

	var title string
	require.NoError(t, r.sqlite.db.QueryRow("SELECT group_concat(title) FROM places").Scan(&title))
	require.Equal(t, "inside", title)
}

func TestSQLiteOutputValidation(t *testing.T) {
	t.Parallel()

	for _, cfg := range []*runner.Config{
		{ResultsFile: "stdout"}, {ResultsFile: ":memory:"}, {},
		{ResultsFile: "out", JSON: true},
		{ResultsFile: "out", CustomWriter: "plugin"}, {ResultsFile: "out", LeadsDBAPIKey: "key"},
	} {
		cfg.SQLite, cfg.RunMode = true, runner.RunModeFile
		_, err := New(cfg)
		require.ErrorContains(t, err, "-sqlite")
	}

	path := filepath.Join(t.TempDir(), "existing.csv")
	require.NoError(t, os.WriteFile(path, []byte("existing results\n"), 0o600))
	_, err := newSQLiteWriter(path)
	require.ErrorContains(t, err, "initialize SQLite")
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "existing results\n", string(raw))
}

func TestSQLiteInputIDs(t *testing.T) {
	t.Parallel()

	const query = "dentists in Denver CO"

	r := &fileRunner{cfg: &runner.Config{SQLite: true}}
	jobs, err := runner.CreateSeedJobs(true, "en", strings.NewReader(query+"\ncoffee#!#resume:custom"),
		1, false, "39.74,-104.99", 15, 10000, nil, nil, false, r.seedJobOptions()...)
	require.NoError(t, err)
	require.Len(t, jobs, 2)

	const digest = "cb6818b162072dd7d5a590a57172cabde677c7b2f3de023fdf76b20541d2a58a"
	require.Equal(t, "input:"+digest, jobs[0].GetID())
	require.Equal(t, "resume:custom", jobs[1].GetID())

	path := filepath.Join(t.TempDir(), "places.db")
	sqliteResults(t, path, true, []*gmaps.Entry{
		{ID: "resume:" + digest, PlaceID: "A"},
		{ID: "resume:custom", PlaceID: "B"},
	})

	w, err := newSQLiteWriter(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, w.db.Close()) })

	for i, place := range []string{"A", "B"} {
		var input, saved string

		err := w.db.QueryRow(`SELECT input_id, data ->> '$.input_id' FROM places
			JOIN place_inputs ON places.id = place_inputs.place_id WHERE google_place_id = ?`, place).Scan(&input, &saved)
		require.NoError(t, err)
		require.Equal(t, jobs[i].GetID(), input)
		require.Equal(t, input, saved)
	}

	require.NoError(t, w.write(t.Context(), &gmaps.Entry{ID: jobs[0].GetID(), PlaceID: "A"}))

	var count int

	require.NoError(t, w.db.QueryRow("SELECT count(*) FROM place_inputs").Scan(&count))
	require.Equal(t, 2, count)
}

func TestSkipExistingRequiresSQLite(t *testing.T) {
	t.Parallel()

	_, err := New(&runner.Config{RunMode: runner.RunModeFile, SkipExisting: true})
	require.ErrorContains(t, err, "-skip-existing requires -sqlite")
}

func TestSQLiteSkipExisting(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "places.db")
	saved := &gmaps.Entry{ID: "original", PlaceID: "clinic", Title: "Original", Emails: []string{"info@example.org"}}
	sqliteResults(t, path, false, saved)

	w, err := newSQLiteWriter(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, w.db.Close()) })

	w.skipExisting = true

	ctx, stop := context.WithCancelCause(t.Context())
	defer stop(nil)

	detailed := gmaps.NewGmapJob("detailed", "en", "dentists", 1, true, "", 15)
	fast := gmaps.NewSearchJob(&gmaps.MapSearchParams{Query: "dentists"})
	w.configureSeeds([]scrapemate.IJob{detailed, fast}, stop, nil)

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(`<div role="feed">
		<div jsaction=""><a href="https://www.google.com/maps/place/NewName/data=!1s0x1:0x2!19sclinic?g_ep=x"></a></div>
		<div jsaction=""><a href="https://www.google.com/maps/place/Other/data=!19sother"></a></div></div>`))
	require.NoError(t, err)
	_, next, err := detailed.Process(ctx, &scrapemate.Response{Document: doc})
	require.NoError(t, err)
	require.Len(t, next, 1)
	require.Contains(t, next[0].GetURL(), "Other")

	require.True(t, fast.SkipPlace(ctx, &gmaps.Entry{ID: "fast", PlaceID: "clinic"}))
	require.False(t, fast.SkipPlace(ctx, &gmaps.Entry{ID: "fast", PlaceID: "other"}))
	require.NoError(t, ctx.Err())

	// A second job that was already in flight must not overwrite the saved data.
	require.NoError(t, w.write(ctx, &gmaps.Entry{ID: "late", PlaceID: "clinic", Title: "Updated"}))

	var data string
	require.NoError(t, w.db.QueryRow("SELECT data FROM places").Scan(&data))

	raw, err := json.Marshal(saved)
	require.NoError(t, err)
	require.JSONEq(t, string(raw), data)

	var inputs string
	require.NoError(t, w.db.QueryRow("SELECT group_concat(input_id ORDER BY input_id) FROM place_inputs").Scan(&inputs))
	require.Equal(t, "detailed,fast,late,original", inputs)

	require.NoError(t, w.db.Close())
	require.True(t, fast.SkipPlace(ctx, saved))
	require.ErrorContains(t, context.Cause(ctx), "check SQLite place")
}

func TestSQLiteSkipExistingStrictGrid(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "grid.db")
	sqliteResults(t, path, false, &gmaps.Entry{ID: "original", PlaceID: "outside", Latitude: 5, Longtitude: 6})

	// A fast search finds the place inside the box, but -skip-existing keeps its stored coordinates.
	r, err := New(&runner.Config{
		RunMode: runner.RunModeFile, InputFile: "stdin", Concurrency: 1,
		SQLite: true, ResultsFile: path, SkipExisting: true,
		FastMode: true, GridStrict: true, GridBBox: "1,2,3,4",
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, r.Close(context.Background())) })

	fr, ok := r.(*fileRunner)
	require.True(t, ok)

	w := fr.sqlite

	entry := &gmaps.Entry{ID: "grid", PlaceID: "outside", Latitude: 2, Longtitude: 3}
	found, err := w.linkExisting(t.Context(), entry)
	require.NoError(t, err)
	require.True(t, found)
	require.NoError(t, w.write(t.Context(), entry))

	var inputs string
	require.NoError(t, w.db.QueryRow("SELECT group_concat(input_id) FROM place_inputs").Scan(&inputs))
	require.Equal(t, "original", inputs)
}
