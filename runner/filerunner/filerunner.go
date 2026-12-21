package filerunner

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/gosom/google-maps-scraper/deduper"
	"github.com/gosom/google-maps-scraper/exiter"
	"github.com/gosom/google-maps-scraper/gmaps"
	"github.com/gosom/google-maps-scraper/grid"
	"github.com/gosom/google-maps-scraper/leadsdb"
	"github.com/gosom/google-maps-scraper/runner"
	"github.com/gosom/google-maps-scraper/runner/resume"
	"github.com/gosom/google-maps-scraper/tlmt"
	"github.com/gosom/scrapemate"
	"github.com/gosom/scrapemate/adapters/writers/csvwriter"
	"github.com/gosom/scrapemate/adapters/writers/jsonwriter"
	"github.com/gosom/scrapemate/scrapemateapp"
)

const stdoutPath = "stdout"

type fileRunner struct {
	cfg     *runner.Config
	input   io.Reader
	writers []scrapemate.ResultWriter
	app     *scrapemateapp.ScrapemateApp
	outfile *os.File
	sqlite  *sqliteWriter

	resumeIDs      *resume.IdentitySet
	resumeDedup    *resume.IdentitySet
	resumeState    *resume.State
	resumeProgress *resume.ProgressTracker
}

func New(cfg *runner.Config) (runner.Runner, error) {
	return newRunner(cfg, nil)
}

// NewWithResultWriter runs a file search with a caller-provided streaming writer.
func NewWithResultWriter(cfg *runner.Config, writer scrapemate.ResultWriter) (runner.Runner, error) {
	if writer == nil || cfg.SQLite || cfg.Resume || cfg.CustomWriter != "" || cfg.LeadsDBAPIKey != "" {
		return nil, fmt.Errorf("a streaming writer requires exclusive control of result output")
	}

	return newRunner(cfg, writer)
}

func newRunner(cfg *runner.Config, writer scrapemate.ResultWriter) (_ runner.Runner, err error) {
	if cfg.RunMode != runner.RunModeFile {
		return nil, fmt.Errorf("%w: %d", runner.ErrInvalidRunMode, cfg.RunMode)
	}

	if cfg.SkipExisting && !cfg.SQLite {
		return nil, errors.New("-skip-existing requires -sqlite")
	}

	if cfg.SQLite {
		if cfg.ResultsFile == "" || cfg.ResultsFile == stdoutPath || cfg.ResultsFile == ":memory:" {
			return nil, errors.New("-sqlite requires -results to be a file path")
		}

		if cfg.JSON || cfg.CustomWriter != "" || cfg.LeadsDBAPIKey != "" {
			return nil, errors.New("-sqlite cannot be combined with -json, -writer or -leadsdb-api-key")
		}
	}

	if cfg.GridStrict {
		if cfg.GridBBox == "" {
			return nil, fmt.Errorf("-grid-strict requires -grid-bbox")
		}

		if cfg.FastMode {
			return nil, fmt.Errorf("-fast-mode cannot be used together with -grid-bbox")
		}

		if _, err := grid.ParseBoundingBox(cfg.GridBBox); err != nil {
			return nil, fmt.Errorf("invalid -grid-bbox: %w", err)
		}
	}

	if cfg.Resume {
		if cfg.FastMode && !cfg.SQLite {
			return nil, fmt.Errorf("-resume with -fast-mode requires -sqlite")
		}

		if cfg.ResultsFile == stdoutPath {
			return nil, fmt.Errorf("-resume requires -results to be a file path")
		}

		if !cfg.SQLite {
			if err := validateResumeFiles(cfg.ResultsFile); err != nil {
				return nil, err
			}
		}

		if cfg.CustomWriter != "" {
			return nil, fmt.Errorf("-resume does not support custom writers")
		}

		if cfg.LeadsDBAPIKey != "" {
			return nil, fmt.Errorf("-resume does not support LeadsDB output")
		}
	}

	ans := &fileRunner{
		cfg: cfg,
	}

	if err := ans.setInput(); err != nil {
		return nil, err
	}

	defer func() {
		if err != nil {
			err = errors.Join(err, ans.Close(context.Background()))
		}
	}()

	if writer != nil {
		ans.writers = []scrapemate.ResultWriter{writer}
	} else if err := ans.setWriters(); err != nil {
		return nil, err
	}

	if cfg.GridStrict {
		if err := ans.filterGridWriters(); err != nil {
			return nil, err
		}
	}

	if err := ans.setApp(); err != nil {
		return nil, err
	}

	return ans, nil
}

func (r *fileRunner) Run(ctx context.Context) (err error) {
	var seedJobs []scrapemate.IJob

	t0 := time.Now().UTC()

	defer func() {
		elapsed := time.Now().UTC().Sub(t0)
		params := map[string]any{
			"job_count": len(seedJobs),
			"duration":  elapsed.String(),
		}

		if err != nil {
			params["error"] = err.Error()
		}

		evt := tlmt.NewEvent("file_runner", params)

		_ = runner.Telemetry().Send(ctx, evt)
	}()

	dedup := deduper.New()

	if r.resumeDedup != nil {
		dedup = r.resumeDedup
	}

	exitMonitor := exiter.New()
	seedOpts := r.seedJobOptions()

	if r.cfg.GridBBox != "" {
		if r.cfg.FastMode {
			return fmt.Errorf("-fast-mode cannot be used together with -grid-bbox")
		}

		bbox, bboxErr := grid.ParseBoundingBox(r.cfg.GridBBox)
		if bboxErr != nil {
			return fmt.Errorf("invalid -grid-bbox: %w", bboxErr)
		}

		cellCount := grid.EstimateCellCount(bbox, r.cfg.GridCellKm)
		fmt.Fprintf(os.Stderr, "grid scraping: ~%d cells (%.2f km each)\n", cellCount, r.cfg.GridCellKm)

		seedJobs, err = runner.CreateGridSeedJobs(
			r.cfg.LangCode,
			r.input,
			r.cfg.MaxDepth,
			r.cfg.Email,
			bbox,
			r.cfg.GridCellKm,
			r.cfg.Zoom,
			dedup,
			exitMonitor,
			r.cfg.ExtraReviews,
			seedOpts...,
		)
	} else {
		seedJobs, err = runner.CreateSeedJobs(
			r.cfg.FastMode,
			r.cfg.LangCode,
			r.input,
			r.cfg.MaxDepth,
			r.cfg.Email,
			r.cfg.GeoCoordinates,
			r.cfg.Zoom,
			r.cfg.Radius,
			dedup,
			exitMonitor,
			r.cfg.ExtraReviews,
			seedOpts...,
		)
	}

	if err != nil {
		return err
	}

	ctx, stop := context.WithCancelCause(ctx)

	cancel := func() { stop(nil) }
	defer cancel()

	if r.sqlite != nil && r.cfg.Resume {
		total := len(seedJobs)

		seedJobs, err = r.sqlite.pendingSeeds(ctx, seedJobs, stop)
		if err != nil {
			return err
		}

		fmt.Fprintf(os.Stderr, "SQLite resume: pending=%d total=%d\n", len(seedJobs), total)
	}

	if len(seedJobs) == 0 {
		return nil
	}

	exitMonitor.SetSeedCount(len(seedJobs))

	if r.sqlite != nil {
		r.sqlite.stop = cancel
		r.sqlite.configureSeeds(seedJobs, stop)
	}

	exitMonitor.SetCancelFunc(cancel)

	go exitMonitor.Run(ctx)

	err = r.app.Start(gmaps.WithEmailProxies(ctx, r.cfg.Proxies), seedJobs...)
	if r.sqlite != nil && r.sqlite.err != nil {
		return r.sqlite.err
	}

	if cause := context.Cause(ctx); r.sqlite != nil && cause != nil && !errors.Is(cause, context.Canceled) {
		return cause
	}

	if err == nil && r.sqlite != nil && r.sqlite.checkpoints != nil {
		if n := len(r.sqlite.checkpoints.pending); n > 0 {
			return fmt.Errorf("%d SQLite searches incomplete, rerun with -resume", n)
		}
	}

	return err
}

func (r *fileRunner) Close(context.Context) error {
	var err error
	if r.app != nil {
		err = r.app.Close()
	}

	if f, ok := r.input.(*os.File); ok && f != os.Stdin {
		err = errors.Join(err, f.Close())
		r.input = nil
	}

	if r.outfile != nil {
		err = errors.Join(err, r.outfile.Close())
		r.outfile = nil
	}

	if r.sqlite != nil {
		err = errors.Join(err, r.sqlite.db.Close())
	}

	return err
}

func (r *fileRunner) seedJobOptions() []runner.SeedJobOption {
	if r.cfg.SQLite {
		return []runner.SeedJobOption{runner.WithSeedIDPrefix("input:")}
	}

	if !r.cfg.Resume {
		return nil
	}

	return []runner.SeedJobOption{
		runner.WithDeterministicSeedIDs(),
		runner.WithCompletedInputSkipper(r.resumeState.IsInputCompleted),
		runner.WithCompletionTracker(r.resumeProgress),
	}
}

func (r *fileRunner) setInput() error {
	switch r.cfg.InputFile {
	case "stdin":
		r.input = os.Stdin
	default:
		f, err := os.Open(r.cfg.InputFile)
		if err != nil {
			return err
		}

		r.input = f
	}

	return nil
}

func (r *fileRunner) setWriters() error {
	switch {
	case r.cfg.SQLite:
		writer, err := newSQLiteWriter(r.cfg.ResultsFile)
		if err != nil {
			return err
		}

		writer.skipExisting = r.cfg.SkipExisting
		r.sqlite = writer
		r.writers = append(r.writers, writer)
	case r.cfg.CustomWriter != "":
		parts := strings.Split(r.cfg.CustomWriter, ":")
		if len(parts) != 2 {
			return fmt.Errorf("invalid custom writer format: %s", r.cfg.CustomWriter)
		}

		dir, pluginName := parts[0], parts[1]

		customWriter, err := runner.LoadCustomWriter(dir, pluginName)
		if err != nil {
			return err
		}

		r.writers = append(r.writers, customWriter)
	case r.cfg.LeadsDBAPIKey != "":
		r.writers = append(r.writers, leadsdb.New(r.cfg.LeadsDBAPIKey))
	default:
		if !r.cfg.Resume {
			if err := removeResumeState(r.cfg.ResultsFile); err != nil {
				return err
			}
		}

		var resultsWriter io.Writer

		switch r.cfg.ResultsFile {
		case stdoutPath:
			resultsWriter = os.Stdout
		default:
			f, err := r.openResultsFile()
			if err != nil {
				return err
			}

			r.outfile = f

			resultsWriter = r.outfile
		}

		switch {
		case r.cfg.Resume:
			if err := r.initResume(); err != nil {
				return err
			}

			if r.cfg.JSON {
				r.writers = append(r.writers, resume.NewJSONLAppendWriter(
					resultsWriter,
					r.resumeIDs,
					r.resumeProgress,
					r.outfile.Sync,
				))
			} else {
				writeHeader, headerErr := r.shouldWriteCSVHeader()
				if headerErr != nil {
					return headerErr
				}

				headers, headerErr := readCSVHeaders(r.cfg.ResultsFile)
				if headerErr != nil {
					return headerErr
				}

				r.writers = append(r.writers, resume.NewCSVAppendWriter(
					csv.NewWriter(resultsWriter),
					writeHeader,
					r.resumeIDs,
					r.resumeProgress,
					r.outfile.Sync,
					headers,
				))
			}
		case r.cfg.JSON:
			r.writers = append(r.writers, jsonwriter.NewJSONWriter(resultsWriter))
		default:
			csvWriter := csvwriter.NewCsvWriter(csv.NewWriter(resultsWriter))
			r.writers = append(r.writers, csvWriter)
		}
	}

	return nil
}

func readCSVHeaders(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open CSV header: %w", err)
	}

	headers, readErr := csv.NewReader(file).Read()
	closeErr := file.Close()

	if readErr != nil && readErr != io.EOF {
		return nil, fmt.Errorf("read CSV header: %w", readErr)
	}

	if closeErr != nil {
		return nil, fmt.Errorf("close CSV header: %w", closeErr)
	}

	return headers, nil
}

func validateResumeFiles(resultsPath string) error {
	if _, err := os.Stat(resultsPath); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}

	if _, err := os.Stat(resume.DefaultStatePath(resultsPath)); err == nil {
		return fmt.Errorf("resume state exists but results file is missing")
	} else if !os.IsNotExist(err) {
		return err
	}

	return nil
}

func removeResumeState(resultsPath string) error {
	err := os.Remove(resume.DefaultStatePath(resultsPath))
	if os.IsNotExist(err) {
		return nil
	}

	return err
}

func (r *fileRunner) openResultsFile() (*os.File, error) {
	if r.cfg.Resume {
		return os.OpenFile(r.cfg.ResultsFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	}

	return os.Create(r.cfg.ResultsFile)
}

func (r *fileRunner) initResume() error {
	ids, err := resume.LoadResultIdentities(r.cfg.ResultsFile, r.cfg.JSON)
	if err != nil {
		return err
	}

	state, err := resume.LoadState(resume.DefaultStatePath(r.cfg.ResultsFile))
	if err != nil {
		return err
	}

	r.resumeIDs = ids
	r.resumeDedup = ids.Clone()
	r.resumeState = state
	r.resumeProgress = resume.NewProgressTracker(state)

	return nil
}

func (r *fileRunner) shouldWriteCSVHeader() (bool, error) {
	info, err := os.Stat(r.cfg.ResultsFile)
	if err != nil {
		if os.IsNotExist(err) {
			return true, nil
		}

		return false, err
	}

	return info.Size() == 0, nil
}

func (r *fileRunner) setApp() error {
	opts := []func(*scrapemateapp.Config) error{
		// scrapemateapp.WithCache("leveldb", "cache"),
		scrapemateapp.WithConcurrency(r.cfg.Concurrency),
		scrapemateapp.WithExitOnInactivity(r.cfg.ExitOnInactivityDuration),
	}

	if len(r.cfg.Proxies) > 0 {
		opts = append(opts,
			scrapemateapp.WithProxies(r.cfg.Proxies),
		)
	}

	if !r.cfg.FastMode {
		if r.cfg.Debug {
			opts = append(opts, scrapemateapp.WithJS(
				scrapemateapp.Headfull(),
				scrapemateapp.DisableImages(),
			))
		} else {
			opts = append(opts, scrapemateapp.WithJS(scrapemateapp.DisableImages()))
		}
	} else {
		opts = append(opts, scrapemateapp.WithStealth("firefox"))
	}

	opts = runner.AppendBrowserCapacityOptions(opts, r.cfg)

	if !r.cfg.DisablePageReuse {
		opts = append(opts,
			scrapemateapp.WithPageReuseLimit(2),
			scrapemateapp.WithBrowserReuseLimit(200),
		)
	}

	matecfg, err := scrapemateapp.NewConfig(
		r.writers,
		opts...,
	)
	if err != nil {
		return err
	}

	r.app, err = scrapemateapp.NewScrapeMateApp(matecfg)
	if err != nil {
		return err
	}

	return nil
}
