package filerunner

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"

	"github.com/gosom/scrapemate"

	"github.com/gosom/google-maps-scraper/gmaps"
	"github.com/gosom/google-maps-scraper/runner/resume"
)

// sqliteCheckpoints maps stable input IDs to the exact searches still in progress.
// ProgressTracker serializes completion callbacks after all seeds have been prepared.
type sqliteCheckpoints struct {
	*resume.ProgressTracker
	db      *sql.DB
	pending map[string]string
	stop    context.CancelCauseFunc
}

func (c *sqliteCheckpoints) MarkInputCompleted(inputID string) error {
	_, err := c.db.Exec("INSERT INTO completed_searches(search_id) VALUES (?) ON CONFLICT DO NOTHING", c.pending[inputID])
	if err != nil {
		err = fmt.Errorf("save SQLite checkpoint: %w", err)
		c.stop(err)

		return err
	}

	delete(c.pending, inputID)

	return nil
}

// Keep the input ID in the key so separately labelled queries each get associations.
func (w *sqliteWriter) prepareSeed(seed scrapemate.IJob) (string, error) {
	var key string

	switch job := seed.(type) {
	case *gmaps.GmapJob:
		// The URL includes the query and effective search center (including grid cells).
		job.CompletionTracker = w.checkpoints
		key = fmt.Sprintf("detailed:%q:%q:%q:%d:%t:%t:%t:%v", job.ID, job.URL, job.LangCode,
			job.MaxDepth, job.ExtractEmail, job.ExtractExtraReviews, w.skipExisting, w.bounds)
	case *gmaps.SearchJob:
		job.CompletionTracker = w.checkpoints
		key = fmt.Sprintf("%s:%t", job.CheckpointKey(), w.skipExisting)
	default:
		return "", fmt.Errorf("unsupported SQLite resume job %T", seed)
	}

	return fmt.Sprintf("%x", sha256.Sum256([]byte(key))), nil
}

func (w *sqliteWriter) pendingSeeds(
	ctx context.Context, seeds []scrapemate.IJob, stop context.CancelCauseFunc,
) ([]scrapemate.IJob, error) {
	checkpoints := &sqliteCheckpoints{db: w.db, pending: make(map[string]string), stop: stop}
	checkpoints.ProgressTracker = resume.NewProgressTracker(checkpoints)
	w.checkpoints = checkpoints

	pending := seeds[:0]
	for _, seed := range seeds {
		key, err := w.prepareSeed(seed)
		if err != nil {
			return nil, err
		}

		id := seed.GetID()
		if previous, ok := checkpoints.pending[id]; ok {
			if previous != key {
				return nil, fmt.Errorf("different searches share input ID %q", id)
			}

			continue
		}

		var done bool

		err = w.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM completed_searches WHERE search_id = ?)", key).Scan(&done)
		if err != nil {
			return nil, fmt.Errorf("read SQLite checkpoint: %w", err)
		}

		if !done {
			checkpoints.pending[id] = key
			pending = append(pending, seed)
		}
	}

	return pending, nil
}
