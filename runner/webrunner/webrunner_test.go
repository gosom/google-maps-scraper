//nolint:testpackage // This test needs unexported hooks to avoid running a browser.
package webrunner

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofrs/flock"
	"github.com/gosom/scrapemate"

	"github.com/gosom/google-maps-scraper/runner"
	"github.com/gosom/google-maps-scraper/web"
)

func TestScrapeJobMarksOKBeforeClosingMate(t *testing.T) {
	t.Parallel()

	repo := &memoryJobRepo{}
	svc := web.NewService(repo, t.TempDir())
	job := web.Job{
		ID:     "job-1",
		Name:   "coffee",
		Date:   time.Now().UTC(),
		Status: web.StatusPending,
		Data: web.JobData{
			Keywords: []string{"coffee"},
			Lang:     "en",
			Zoom:     15,
			Lat:      "37.7749",
			Lon:      "-122.4194",
			FastMode: true,
			Radius:   1000,
			Depth:    10,
			MaxTime:  time.Minute,
		},
	}

	if err := svc.Create(context.Background(), &job); err != nil {
		t.Fatalf("create job: %v", err)
	}

	w := &webrunner{
		svc: svc,
		cfg: &runner.Config{DataFolder: t.TempDir(), Concurrency: 1},
		setupMate: func(_ context.Context, _ io.Writer, _ *web.Job) (mateRunner, error) {
			return fakeMate{
				onClose: func() {
					got, err := svc.Get(context.Background(), job.ID)
					if err != nil {
						t.Fatalf("get job during close: %v", err)
					}

					if got.Status != web.StatusOK {
						t.Fatalf("status during close = %q, want %q", got.Status, web.StatusOK)
					}
				},
			}, nil
		},
	}

	if err := w.scrapeJob(context.Background(), &job); err != nil {
		t.Fatalf("scrape job: %v", err)
	}
}

func TestScrapeJobMarksFailedOnError(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name      string
		blockCSV  bool
		latitude  string
		startErr  error
		wantError string
	}{
		{name: "output file", blockCSV: true, latitude: "37.77", wantError: "job-error.csv"},
		{name: "seed jobs", latitude: "invalid", wantError: "invalid latitude"},
		{name: "scraper", latitude: "37.77", startErr: errors.New("scraper failed"), wantError: "scraper failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			data := t.TempDir()
			svc := web.NewService(&memoryJobRepo{}, data)

			job := web.Job{
				ID:     "job-error",
				Status: web.StatusPending,
				Data: web.JobData{
					Keywords: []string{"coffee"},
					FastMode: true,
					Depth:    1,
					Lat:      tc.latitude,
					Lon:      "-122.42",
					Zoom:     15,
				},
			}
			if err := svc.Create(ctx, &job); err != nil {
				t.Fatal(err)
			}

			if tc.blockCSV {
				if err := os.Mkdir(filepath.Join(data, job.ID+".csv"), 0o700); err != nil {
					t.Fatal(err)
				}
			}

			w := &webrunner{
				svc: svc,
				cfg: &runner.Config{DataFolder: data},
				setupMate: func(context.Context, io.Writer, *web.Job) (mateRunner, error) {
					return fakeMate{startErr: tc.startErr}, nil
				},
			}
			if err := w.scrapeJob(ctx, &job); err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("scrapeJob() error = %v, want %q", err, tc.wantError)
			}

			stored, err := svc.Get(ctx, job.ID)
			if err != nil {
				t.Fatal(err)
			}

			if stored.Status != web.StatusFailed {
				t.Fatalf("stored status = %q, want %q", stored.Status, web.StatusFailed)
			}
		})
	}
}

func newTestWebRunner(t *testing.T, data, addr string) *webrunner {
	t.Helper()

	app, err := New(&runner.Config{DataFolder: data, Addr: addr})
	if err != nil {
		t.Fatal(err)
	}

	w, ok := app.(*webrunner)
	if !ok {
		t.Fatalf("New returned %T, want *webrunner", app)
	}

	return w
}

func TestRunMarksInterruptedJobsFailed(t *testing.T) {
	t.Setenv("DISABLE_TELEMETRY", "1")

	ctx := context.Background()
	data := t.TempDir()

	w := newTestWebRunner(t, data, "127.0.0.1:0")
	svc := w.svc
	want := map[string]string{
		web.StatusWorking: web.StatusFailed,
		web.StatusOK:      web.StatusOK,
		web.StatusFailed:  web.StatusFailed,
		web.StatusPending: web.StatusOK,
	}

	for status := range want {
		job := web.Job{
			ID:     status,
			Name:   "coffee",
			Date:   time.Now().UTC(),
			Status: status,
			Data:   web.JobData{Keywords: []string{"coffee"}, Lang: "en", Zoom: 15, Depth: 1},
		}
		if err := svc.Create(ctx, &job); err != nil {
			t.Fatal(err)
		}
	}

	partial := filepath.Join(data, web.StatusWorking+".csv")
	if err := os.WriteFile(partial, []byte("title\nCafe\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	workCtx, stop := context.WithTimeout(ctx, 10*time.Second)
	defer stop()

	w.setupMate = func(context.Context, io.Writer, *web.Job) (mateRunner, error) {
		// Closing the scraper follows the final status update of the pending job.
		return fakeMate{onClose: stop}, nil
	}
	if err := w.Run(workCtx); err != nil {
		t.Fatal(err)
	}

	for id, status := range want {
		got, err := svc.Get(ctx, id)
		if err != nil {
			t.Fatal(err)
		}

		if got.Status != status {
			t.Errorf("%s job status after restart = %q, want %q", id, got.Status, status)
		}
	}

	csv, err := os.ReadFile(partial)
	if err != nil {
		t.Fatal(err)
	}

	if string(csv) != "title\nCafe\n" {
		t.Errorf("partial results changed: %q", csv)
	}
}

func TestRunKeepsWorkingJobWhenBindFailsAfterDelay(t *testing.T) {
	resolver := net.DefaultResolver

	t.Cleanup(func() { net.DefaultResolver = resolver })

	// Keep address resolution pending beyond the old recovery timer, including retries.
	bindDeadline := sync.OnceValue(func() time.Time {
		return time.Now().Add(1200 * time.Millisecond)
	})

	net.DefaultResolver = &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			timer := time.NewTimer(time.Until(bindDeadline()))
			defer timer.Stop()

			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-timer.C:
				return nil, errors.New("test bind lookup failed")
			}
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	w := newTestWebRunner(t, t.TempDir(), "delayed-bind.invalid:8080")

	job := web.Job{ID: "existing", Status: web.StatusWorking}
	if err := w.svc.Create(ctx, &job); err != nil {
		t.Fatal(err)
	}

	if err := w.Run(ctx); err == nil || !strings.Contains(err.Error(), "test bind lookup failed") {
		t.Fatalf("Run() = %v, want the delayed bind error", err)
	}

	got, err := w.svc.Get(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}

	if got.Status != web.StatusWorking {
		t.Fatalf("status = %q, want %q", got.Status, web.StatusWorking)
	}
}

func TestRunRejectsSecondRunnerUsingSameDataFolder(t *testing.T) {
	t.Setenv("DISABLE_TELEMETRY", "1")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	data := t.TempDir()
	first := newTestWebRunner(t, data, "127.0.0.1:0")
	second := newTestWebRunner(t, data, "127.0.0.1:0")

	job := web.Job{
		ID: "active", Status: web.StatusPending,
		Data: web.JobData{Keywords: []string{"coffee"}, Depth: 1, Zoom: 15},
	}
	if err := first.svc.Create(ctx, &job); err != nil {
		t.Fatal(err)
	}

	started := make(chan struct{})
	finish := make(chan struct{})
	first.setupMate = func(ctx context.Context, _ io.Writer, _ *web.Job) (mateRunner, error) {
		close(started)

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-finish:
			return fakeMate{onClose: cancel}, nil
		}
	}

	firstDone := make(chan struct{})

	var firstErr error

	go func() {
		defer close(firstDone)

		firstErr = first.Run(ctx)
	}()

	defer func() {
		cancel()
		<-firstDone
	}()

	select {
	case <-started:
	case <-firstDone:
		t.Fatalf("first runner exited before starting the job: %v", firstErr)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	if err := second.Run(ctx); err == nil || !strings.Contains(err.Error(), "already in use") {
		t.Fatalf("second Run() = %v, want data folder in use", err)
	}

	got, err := second.svc.Get(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}

	if got.Status != web.StatusWorking {
		t.Fatalf("active job status = %q, want %q", got.Status, web.StatusWorking)
	}

	close(finish)
	<-firstDone

	if firstErr != nil {
		t.Fatal(firstErr)
	}

	lock := flock.New(filepath.Join(data, workerLockFile))
	locked, err := lock.TryLock()
	if err != nil || !locked {
		t.Fatalf("acquire lock after shutdown: locked = %v, err = %v", locked, err)
	}

	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestRunContinuesWhenInterruptedJobsCannotBeUpdated(t *testing.T) {
	t.Setenv("DISABLE_TELEMETRY", "1")

	data := t.TempDir()
	repo := &failingRecoveryRepo{}
	svc := web.NewService(repo, data)
	job := web.Job{
		ID: "next", Status: web.StatusPending,
		Data: web.JobData{Keywords: []string{"coffee"}, Depth: 1, Zoom: 15},
	}

	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()

	if err := svc.Create(ctx, &job); err != nil {
		t.Fatal(err)
	}

	srv, err := web.New(svc, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	w := &webrunner{
		srv: srv,
		svc: svc,
		cfg: &runner.Config{DataFolder: data},
		setupMate: func(context.Context, io.Writer, *web.Job) (mateRunner, error) {
			return fakeMate{onClose: stop}, nil
		},
	}
	if err := w.Run(ctx); err != nil {
		t.Fatalf("Run() error = %v, want the pending job to run", err)
	}

	if !repo.recoveryAttempted {
		t.Fatal("expected an attempt to recover interrupted jobs")
	}

	got, err := svc.Get(context.Background(), job.ID)
	if err != nil {
		t.Fatal(err)
	}

	if got.Status != web.StatusOK {
		t.Fatalf("pending job status = %q, want %q", got.Status, web.StatusOK)
	}
}

type failingRecoveryRepo struct {
	memoryJobRepo
	recoveryAttempted bool
}

func (r *failingRecoveryRepo) FailInterrupted(context.Context) error {
	r.recoveryAttempted = true

	return errors.New("disk is full")
}

type fakeMate struct {
	onClose  func()
	startErr error
}

func (m fakeMate) Start(context.Context, ...scrapemate.IJob) error {
	return m.startErr
}

func (m fakeMate) Close() error {
	if m.onClose != nil {
		m.onClose()
	}

	return nil
}

type memoryJobRepo struct {
	jobs map[string]web.Job
}

func (r *memoryJobRepo) Get(_ context.Context, id string) (web.Job, error) {
	return r.jobs[id], nil
}

func (r *memoryJobRepo) Create(_ context.Context, job *web.Job) error {
	if r.jobs == nil {
		r.jobs = make(map[string]web.Job)
	}

	r.jobs[job.ID] = *job

	return nil
}

func (r *memoryJobRepo) Delete(_ context.Context, id string) error {
	delete(r.jobs, id)
	return nil
}

func (r *memoryJobRepo) Select(_ context.Context, params web.SelectParams) ([]web.Job, error) {
	var jobs []web.Job

	for id := range r.jobs {
		job := r.jobs[id]

		if params.Status == "" || job.Status == params.Status {
			jobs = append(jobs, job)
		}
	}

	// Sort by created_at DESC (Date)
	for i := 0; i < len(jobs); i++ {
		for j := i + 1; j < len(jobs); j++ {
			if jobs[i].Date.Before(jobs[j].Date) || (jobs[i].Date.Equal(jobs[j].Date) && jobs[i].ID < jobs[j].ID) {
				jobs[i], jobs[j] = jobs[j], jobs[i]
			}
		}
	}

	if params.Offset > 0 {
		if params.Offset > len(jobs) {
			jobs = nil
		} else {
			jobs = jobs[params.Offset:]
		}
	}

	if params.Limit > 0 && len(jobs) > params.Limit {
		jobs = jobs[:params.Limit]
	}

	return jobs, nil
}

func (r *memoryJobRepo) Count(_ context.Context, params web.SelectParams) (int, error) {
	count := 0

	for id := range r.jobs {
		job := r.jobs[id]
		if params.Status == "" || job.Status == params.Status {
			count++
		}
	}

	return count, nil
}

func (r *memoryJobRepo) Update(_ context.Context, job *web.Job) error {
	r.jobs[job.ID] = *job
	return nil
}
