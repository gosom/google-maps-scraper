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

	"github.com/gosom/google-maps-scraper/gmaps"
)

//go:embed sqlite.sql
var sqliteSchema string

type sqliteWriter struct {
	db   *sql.DB
	stop context.CancelFunc
	err  error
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

		if err := savePlace(ctx, tx, entry); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func savePlace(ctx context.Context, tx *sql.Tx, entry *gmaps.Entry) error {
	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}

	keys := entry.Identities()

	id, err := findPlace(ctx, tx, keys)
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

	if entry.ID != "" {
		_, err = tx.ExecContext(ctx, `INSERT INTO place_inputs(input_id, place_id)
			VALUES (?, ?) ON CONFLICT DO NOTHING`, entry.ID, id)
	}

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
