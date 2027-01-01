//nolint:testpackage // tests the private SQLite repository and schema directly
package sqlite

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/gosom/google-maps-scraper/web"
)

func newTestRepo(t *testing.T) *repo {
	t.Helper()

	db, err := initDatabase(":memory:")
	if err != nil {
		t.Fatalf("initDatabase: %v", err)
	}

	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close database: %v", err)
		}
	})

	return &repo{db: db}
}

func createTestJob(t *testing.T, repo *repo, id string, date time.Time) {
	t.Helper()

	job := web.Job{ID: id, Name: id, Date: date, Status: web.StatusPending}
	if err := repo.Create(context.Background(), &job); err != nil {
		t.Fatalf("Create(%q): %v", id, err)
	}
}

func TestSelectSupportsOffsetWithoutLimit(t *testing.T) {
	repo := newTestRepo(t)

	createTestJob(t, repo, "a", time.Unix(1, 0))
	createTestJob(t, repo, "b", time.Unix(2, 0))
	createTestJob(t, repo, "c", time.Unix(3, 0))

	jobs, err := repo.Select(context.Background(), web.SelectParams{Offset: 1})
	if err != nil {
		t.Fatalf("Select: %v", err)
	}

	if len(jobs) != 2 || jobs[0].ID != "b" || jobs[1].ID != "a" {
		t.Fatalf("unexpected jobs: %+v", jobs)
	}
}

func TestSelectOrdersSameSecondJobsByID(t *testing.T) {
	repo := newTestRepo(t)
	createdAt := time.Unix(1, 0)

	createTestJob(t, repo, "b", createdAt)
	createTestJob(t, repo, "c", createdAt)
	createTestJob(t, repo, "a", createdAt)

	jobs, err := repo.Select(context.Background(), web.SelectParams{})
	if err != nil {
		t.Fatalf("Select: %v", err)
	}

	want := []string{"c", "b", "a"}
	for i := range want {
		if jobs[i].ID != want[i] {
			t.Fatalf("job %d: got %q, want %q", i, jobs[i].ID, want[i])
		}
	}
}

func TestSelectPendingReturnsJobsInInsertionOrder(t *testing.T) {
	repo := newTestRepo(t)
	svc := web.NewService(repo, t.TempDir())

	createTestJob(t, repo, "first", time.Unix(3, 0))
	createTestJob(t, repo, "b", time.Unix(2, 0))
	createTestJob(t, repo, "c", time.Unix(2, 0))
	createTestJob(t, repo, "a", time.Unix(2, 0))
	createTestJob(t, repo, "last", time.Unix(1, 0))

	for _, want := range []string{"first", "b", "c", "a", "last"} {
		jobs, err := svc.SelectPending(context.Background())
		if err != nil {
			t.Fatalf("SelectPending: %v", err)
		}

		if len(jobs) != 1 || jobs[0].ID != want {
			t.Fatalf("got %+v, want only job %q", jobs, want)
		}

		jobs[0].Status = web.StatusOK
		if err := svc.Update(context.Background(), &jobs[0]); err != nil {
			t.Fatalf("Update(%q): %v", want, err)
		}
	}

	jobs, err := svc.SelectPending(context.Background())
	if err != nil {
		t.Fatalf("SelectPending: %v", err)
	}

	if len(jobs) != 0 {
		t.Fatalf("expected no pending jobs, got %+v", jobs)
	}
}

func TestSchemaIndexesJobPaginationOrder(t *testing.T) {
	repo := newTestRepo(t)

	var statement string

	err := repo.db.QueryRowContext(
		context.Background(),
		`SELECT sql FROM sqlite_master WHERE type = 'index' AND name = 'idx_jobs_created_at_id'`,
	).Scan(&statement)
	if err != nil {
		t.Fatalf("query pagination index: %v", err)
	}

	want := strings.Fields("CREATE INDEX idx_jobs_created_at_id ON jobs (created_at DESC, id DESC)")
	if strings.Join(strings.Fields(statement), " ") != strings.Join(want, " ") {
		t.Fatalf("unexpected index: %q", statement)
	}
}

func TestFailInterruptedPreservesMalformedJobData(t *testing.T) {
	ctx := context.Background()
	repo := newTestRepo(t)
	createTestJob(t, repo, "pending", time.Unix(1, 0))

	const malformed = `{"keywords":`

	_, err := repo.db.ExecContext(ctx, `
		INSERT INTO jobs (id, name, status, data, created_at, updated_at)
		VALUES ('malformed', 'job', ?, ?, 1, 1), ('valid', 'job', ?, '{}', 1, 1)`,
		web.StatusWorking, malformed, web.StatusWorking,
	)
	if err != nil {
		t.Fatal(err)
	}

	svc := web.NewService(repo, t.TempDir())
	if err := svc.FailInterrupted(ctx); err != nil {
		t.Fatal(err)
	}

	var (
		status, data string
		updatedAt    int64
	)

	err = repo.db.QueryRowContext(ctx, `SELECT status, data, updated_at FROM jobs WHERE id = 'malformed'`).
		Scan(&status, &data, &updatedAt)
	if err != nil {
		t.Fatal(err)
	}

	if status != web.StatusFailed || data != malformed || updatedAt <= 1 {
		t.Fatalf("malformed job after recovery: status %q, data %q, updated_at %d", status, data, updatedAt)
	}

	for id, want := range map[string]string{"valid": web.StatusFailed, "pending": web.StatusPending} {
		job, err := repo.Get(ctx, id)
		if err != nil {
			t.Fatal(err)
		}

		if job.Status != want {
			t.Errorf("job %q: status = %q, want %q", id, job.Status, want)
		}
	}
}
