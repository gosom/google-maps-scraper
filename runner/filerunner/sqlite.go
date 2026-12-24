package filerunner

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/gosom/scrapemate"
	_ "modernc.org/sqlite" // Register the SQLite driver.

	"github.com/gosom/google-maps-scraper/deduper"
	"github.com/gosom/google-maps-scraper/exiter"
	"github.com/gosom/google-maps-scraper/gmaps"
	"github.com/gosom/google-maps-scraper/grid"
)

//go:embed sqlite.sql
var sqliteSchema string

type sqliteWriter struct {
	db           *sql.DB
	skipExisting bool
	bounds       *grid.BoundingBox
	checkpoints  *sqliteCheckpoints
	stop         context.CancelFunc
	err          error
}

func newSQLiteWriter(path string) (*sqliteWriter, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open SQLite results: %w", err)
	}

	// Keep connection-local pragmas and writes on a single connection.
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(sqliteSchema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("initialize SQLite results: %w", err)
	}

	return &sqliteWriter{db: db}, nil
}

func (w *sqliteWriter) configureSeeds(seedJobs []scrapemate.IJob, stop context.CancelCauseFunc, monitor exiter.Exiter) {
	var skip func(context.Context, *gmaps.Entry) bool
	if w.skipExisting {
		skip = func(ctx context.Context, entry *gmaps.Entry) bool {
			found, err := w.linkExisting(ctx, entry)
			if err != nil {
				stop(fmt.Errorf("check SQLite place: %w", err))
				return true
			}

			return found
		}
	}

	// Record every input that found a place, even when queries overlap.
	for _, seed := range seedJobs {
		switch job := seed.(type) {
		case *gmaps.GmapJob:
			job.ExitMonitor = monitor
			job.WriterManagedCompletion = true
			job.Deduper = deduper.New()
			job.SkipPlace = skip
		case *gmaps.SearchJob:
			job.ExitMonitor = monitor
			// Replace grid deduplication so SQLite can link every matching cell to the place.
			job.SkipPlace = skip
		}
	}
}

func (w *sqliteWriter) Run(ctx context.Context, in <-chan scrapemate.Result) error {
	// The exit monitor cancels the scrape as the final result is produced.
	// Finish writing delivered results until Scrapemate closes the channel.
	ctx = context.WithoutCancel(ctx)

	for result := range in {
		if w.err != nil {
			continue
		}

		if err := w.write(ctx, result.Data); err != nil {
			w.err = fmt.Errorf("write SQLite results: %w", err)
			// Stop fetching but drain pending sends so workers can exit.
			if w.stop != nil {
				w.stop()
			}

			continue
		}

		switch job := result.Job.(type) {
		case *gmaps.PlaceJob:
			if job.WriterManagedCompletion && job.ExitMonitor != nil {
				job.ExitMonitor.IncrPlacesCompleted(1)
			}
		case *gmaps.EmailExtractJob:
			if job.WriterManagedCompletion && job.ExitMonitor != nil {
				job.ExitMonitor.IncrPlacesCompleted(1)
			}
		}
	}

	return w.err
}

func (w *sqliteWriter) write(ctx context.Context, data any) error {
	var entries []*gmaps.Entry

	switch v := data.(type) {
	case *gmaps.Entry:
		entries = []*gmaps.Entry{v}
	case []*gmaps.Entry:
		entries = v
	default:
		return fmt.Errorf("unexpected result type %T", data)
	}

	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	for _, entry := range entries {
		if entry == nil {
			return errors.New("nil place entry")
		}

		if w.bounds != nil && !w.bounds.Contains(entry.Latitude, entry.Longtitude) {
			continue
		}

		if err := w.savePlace(ctx, tx, entry); err != nil {
			return err
		}
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	// Count strict-grid exclusions too. A crash before the checkpoint simply replays the search.
	if w.checkpoints != nil {
		for _, entry := range entries {
			if err := w.checkpoints.ResultPersisted(entry.ID, nil); err != nil {
				return err
			}
		}
	}

	return nil
}

// linkExisting records the query before suppressing a saved result.
func (w *sqliteWriter) linkExisting(ctx context.Context, entry *gmaps.Entry) (bool, error) {
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	id, err := findPlace(ctx, tx, entry.Identities())
	if err != nil || id == 0 {
		return false, err
	}

	if err := w.linkSaved(ctx, tx, entry.ID, id); err != nil {
		return false, err
	}

	return true, tx.Commit()
}

// A skipped place keeps its stored coordinates, including when matched only after fetching details.
func (w *sqliteWriter) linkSaved(ctx context.Context, tx *sql.Tx, inputID string, id int64) error {
	if w.bounds != nil {
		var lat, lon float64

		err := tx.QueryRowContext(ctx, "SELECT latitude, longitude FROM places WHERE id = ?", id).Scan(&lat, &lon)
		if err != nil || !w.bounds.Contains(lat, lon) {
			return err
		}
	}

	return linkInput(ctx, tx, inputID, id)
}

func (w *sqliteWriter) savePlace(ctx context.Context, tx *sql.Tx, entry *gmaps.Entry) error {
	keys := entry.Identities()

	id, err := findPlace(ctx, tx, keys)
	if err != nil {
		return err
	}

	// Another job may have saved this place since discovery.
	if id != 0 && w.skipExisting {
		return w.linkSaved(ctx, tx, entry.ID, id)
	}

	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}

	if id == 0 {
		err = tx.QueryRowContext(ctx, "INSERT INTO places(data) VALUES (?) RETURNING id", string(data)).Scan(&id)
	} else {
		_, err = tx.ExecContext(ctx, "UPDATE places SET data = ?, updated_at = unixepoch() WHERE id = ?", string(data), id)
	}

	if err != nil {
		return err
	}

	for _, key := range keys {
		_, err = tx.ExecContext(ctx, `INSERT INTO place_identities(identity, place_id)
			VALUES (?, ?) ON CONFLICT(identity) DO NOTHING`, key, id)
		if err != nil {
			return err
		}
	}

	return linkInput(ctx, tx, entry.ID, id)
}

func linkInput(ctx context.Context, tx *sql.Tx, inputID string, id int64) error {
	if inputID == "" {
		return nil
	}

	_, err := tx.ExecContext(ctx, `INSERT INTO place_inputs(input_id, place_id)
		VALUES (?, ?) ON CONFLICT DO NOTHING`, inputID, id)

	return err
}

// findPlace checks aliases in preference order. A weaker key must not join
// two listings with different known IDs of the preferred kind.
func findPlace(ctx context.Context, tx *sql.Tx, keys []string) (int64, error) {
	if len(keys) == 0 {
		return 0, nil
	}

	kind, _, _ := strings.Cut(keys[0], ":")

	for _, key := range keys {
		var id int64

		err := tx.QueryRowContext(ctx, `
			SELECT place_id FROM place_identities AS matched
			WHERE identity = ? AND (identity = ? OR NOT EXISTS (
				SELECT 1 FROM place_identities AS known
				WHERE known.place_id = matched.place_id
				  AND known.identity GLOB ?
			))`, key, keys[0], kind+":*").Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}

		return id, err
	}

	return 0, nil
}
