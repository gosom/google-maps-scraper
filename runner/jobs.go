package runner

import (
	"bufio"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"iter"
	"math"
	"os"
	"path/filepath"
	"plugin"
	"slices"
	"strconv"
	"strings"
	"uuid"

	"github.com/gosom/google-maps-scraper/deduper"
	"github.com/gosom/google-maps-scraper/exiter"
	"github.com/gosom/google-maps-scraper/gmaps"
	"github.com/gosom/google-maps-scraper/grid"
	"github.com/gosom/scrapemate"
)

type seedJobConfig struct {
	fastGrid, gridStrict  bool
	checkGridInputIDs     bool
	completedInputSkipper func(string) bool
	completionTracker     gmaps.CompletionTracker
	seedIDPrefix          string
}

// SeedJobOption configures seed job creation.
type SeedJobOption func(*seedJobConfig)

// WithFastGrid uses HTTP searches for each grid cell, optionally clipping results to the box.
func WithFastGrid(strict bool) SeedJobOption {
	return func(cfg *seedJobConfig) {
		cfg.fastGrid = true
		cfg.gridStrict = strict
	}
}

// WithGridResumeValidation checks that grid jobs can use distinct checkpoint IDs.
func WithGridResumeValidation() SeedJobOption {
	return func(cfg *seedJobConfig) {
		cfg.checkGridInputIDs = true
	}
}

// WithCompletedInputSkipper skips seed jobs whose input IDs are complete.
func WithCompletedInputSkipper(skipper func(string) bool) SeedJobOption {
	return func(cfg *seedJobConfig) {
		cfg.completedInputSkipper = skipper
	}
}

// WithCompletionTracker attaches a per-input completion tracker to created jobs.
func WithCompletionTracker(tracker gmaps.CompletionTracker) SeedJobOption {
	return func(cfg *seedJobConfig) {
		cfg.completionTracker = tracker
	}
}

// WithDeterministicSeedIDs derives stable IDs for input lines without custom IDs.
func WithDeterministicSeedIDs() SeedJobOption {
	return WithSeedIDPrefix("resume:")
}

// WithSeedIDPrefix generates stable input IDs with the given prefix.
func WithSeedIDPrefix(prefix string) SeedJobOption {
	return func(cfg *seedJobConfig) { cfg.seedIDPrefix = prefix }
}

func CreateSeedJobs(
	fastmode bool,
	langCode string,
	r io.Reader,
	maxDepth int,
	email bool,
	geoCoordinates string,
	zoom int,
	radius float64,
	dedup deduper.Deduper,
	exitMonitor exiter.Exiter,
	extraReviews bool,
	opts ...SeedJobOption,
) (jobs []scrapemate.IJob, err error) {
	createCfg := newSeedJobConfig(opts...)

	var lat, lon float64

	if fastmode {
		if maxDepth < 1 {
			return nil, fmt.Errorf("fast mode depth must be at least 1")
		}

		if geoCoordinates == "" {
			return nil, fmt.Errorf("geo coordinates are required in fast mode")
		}

		parts := strings.Split(geoCoordinates, ",")
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid geo coordinates: %s", geoCoordinates)
		}

		lat, err = strconv.ParseFloat(parts[0], 64)
		if err != nil {
			return nil, fmt.Errorf("invalid latitude: %w", err)
		}

		lon, err = strconv.ParseFloat(parts[1], 64)
		if err != nil {
			return nil, fmt.Errorf("invalid longitude: %w", err)
		}

		if lat < -90 || lat > 90 {
			return nil, fmt.Errorf("invalid latitude: %f", lat)
		}

		if lon < -180 || lon > 180 {
			return nil, fmt.Errorf("invalid longitude: %f", lon)
		}

		if zoom < 1 || zoom > 21 {
			return nil, fmt.Errorf("invalid zoom level: %d", zoom)
		}

		if radius < 0 {
			return nil, fmt.Errorf("invalid radius: %f", radius)
		}
	}

	gmapOpts := createCfg.gmapOptions(dedup, exitMonitor, extraReviews)
	scanner := bufio.NewScanner(r)

	for scanner.Scan() {
		q, ok, parseErr := parseQueryLine(scanner.Text())
		if parseErr != nil {
			return nil, parseErr
		}

		if !ok {
			continue
		}

		query := q.text
		id := q.id

		if createCfg.seedIDPrefix != "" && id == "" {
			id = createCfg.deterministicSeedID(query)
		}

		if createCfg.completedInputSkipper != nil && createCfg.completedInputSkipper(id) {
			continue
		}

		var job scrapemate.IJob

		if !fastmode {
			job = gmaps.NewGmapJob(id, langCode, query, maxDepth, email, geoCoordinates, zoom, gmapOpts...)
		} else {
			location := gmaps.MapLocation{Lat: lat, Lon: lon, ZoomLvl: float64(zoom), Radius: radius}
			job = newFastSearchJob(id, langCode, query, location, maxDepth, email, exitMonitor)
		}

		jobs = append(jobs, job)
	}

	return jobs, scanner.Err()
}

func newFastSearchJob(id, langCode, query string, location gmaps.MapLocation,
	depth int, email bool, monitor exiter.Exiter,
) *gmaps.SearchJob {
	params := gmaps.MapSearchParams{Location: location, Query: query, ViewportW: 1920, ViewportH: 450, Hl: langCode}

	job := gmaps.NewSearchJob(&params, gmaps.WithSearchJobDepth(depth),
		gmaps.WithSearchJobEmail(email), gmaps.WithSearchJobExitMonitor(monitor))
	if id != "" {
		job.ID = id
	}

	return job
}

// CreateGridSeedJobs reads search queries from r and produces one search job per
// (query, grid-cell) pair. Each cell covers approximately cellSizeKm × cellSizeKm
// on the ground. The zoom level controls how much of the map Google Maps renders
// per cell (use 14-16 for most cases).
//
// Deduplication across cells is handled automatically by the shared deduper.
func CreateGridSeedJobs(
	langCode string,
	r io.Reader,
	maxDepth int,
	email bool,
	bbox grid.BoundingBox,
	cellSizeKm float64,
	zoom int,
	dedup deduper.Deduper,
	exitMonitor exiter.Exiter,
	extraReviews bool,
	opts ...SeedJobOption,
) ([]scrapemate.IJob, error) {
	jobs, err := GridSeedJobs(langCode, r, maxDepth, email, bbox, cellSizeKm, zoom, dedup, exitMonitor, extraReviews, opts...)
	if err != nil {
		return nil, err
	}

	return slices.Collect(jobs), nil
}

// GridSeedJobs validates the input upfront and yields jobs in query and cell order.
func GridSeedJobs(
	langCode string,
	r io.Reader,
	maxDepth int,
	email bool,
	bbox grid.BoundingBox,
	cellSizeKm float64,
	zoom int,
	dedup deduper.Deduper,
	exitMonitor exiter.Exiter,
	extraReviews bool,
	opts ...SeedJobOption,
) (iter.Seq[scrapemate.IJob], error) {
	createCfg := newSeedJobConfig(opts...)

	if zoom < 1 || zoom > 21 {
		return nil, fmt.Errorf("invalid zoom level: %d", zoom)
	}

	var skipDuplicate func(context.Context, *gmaps.Entry) bool

	if createCfg.fastGrid {
		if maxDepth < 1 {
			return nil, fmt.Errorf("fast mode depth must be at least 1")
		}

		if cellSizeKm <= 0 || math.IsNaN(cellSizeKm) || math.IsInf(cellSizeKm, 0) {
			return nil, fmt.Errorf("invalid grid cell size: %f", cellSizeKm)
		}

		seen := gmaps.NewIdentitySet()
		skipDuplicate = func(_ context.Context, entry *gmaps.Entry) bool {
			return !seen.AddSearchResult(entry)
		}
	}

	if grid.EstimateCellCount(bbox, cellSizeKm) == 0 {
		return nil, fmt.Errorf("grid produced 0 cells — check bounding box and cell size")
	}

	if createCfg.checkGridInputIDs && !grid.HasUniqueCoordinateIDs(bbox, cellSizeKm) {
		return nil, fmt.Errorf("grid cells are too close for distinct SQLite input IDs, increase -grid-cell")
	}

	queries, err := readQueries(r, createCfg.checkGridInputIDs)
	if err != nil {
		return nil, err
	}

	if len(queries) == 0 {
		return nil, fmt.Errorf("no queries found in input")
	}

	gmapOpts := createCfg.gmapOptions(dedup, exitMonitor, extraReviews)

	return func(yield func(scrapemate.IJob) bool) {
		for _, q := range queries {
			for cell := range grid.Cells(bbox, cellSizeKm) {
				cellID := createCfg.cellID(q, cell)
				if createCfg.completedInputSkipper != nil && createCfg.completedInputSkipper(cellID) {
					continue
				}

				var job scrapemate.IJob

				if createCfg.fastGrid {
					// One cell width covers corners and overlaps neighbors.
					location := gmaps.MapLocation{Lat: cell.Lat, Lon: cell.Lon, ZoomLvl: float64(zoom), Radius: cellSizeKm * 1000}
					search := newFastSearchJob(cellID, langCode, q.text, location, maxDepth, email, exitMonitor)
					search.SkipPlace = skipDuplicate

					search.CompletionTracker = createCfg.completionTracker
					if createCfg.gridStrict {
						search.Bounds = &bbox
					}

					job = search
				} else {
					job = gmaps.NewGmapJob(cellID, langCode, q.text, maxDepth, email, cell.GeoCoordinates(), zoom, gmapOpts...)
				}

				if !yield(job) {
					return
				}
			}
		}
	}, nil
}

func (cfg seedJobConfig) cellID(q query, cell grid.Cell) string {
	if cfg.seedIDPrefix != "" {
		return cfg.deterministicSeedID(q.inputKey(), cell.GeoCoordinates())
	}

	id := uuid.NewV4().String()
	if q.id != "" {
		return q.id + "-" + id
	}

	return id
}

func (cfg seedJobConfig) gmapOptions(dedup deduper.Deduper, monitor exiter.Exiter, extraReviews bool) []gmaps.GmapJobOptions {
	opts := []gmaps.GmapJobOptions{
		gmaps.WithDeduper(dedup),
		gmaps.WithExitMonitor(monitor),
		gmaps.WithGmapCompletionTracker(cfg.completionTracker),
	}
	if extraReviews {
		opts = append(opts, gmaps.WithExtraReviews())
	}

	return opts
}

func newSeedJobConfig(opts ...SeedJobOption) seedJobConfig {
	var cfg seedJobConfig
	for _, opt := range opts {
		opt(&cfg)
	}

	return cfg
}

func (cfg seedJobConfig) deterministicSeedID(parts ...string) string {
	hash := sha256.New()
	for _, part := range parts {
		_, _ = hash.Write([]byte(part))
		_, _ = hash.Write([]byte{0})
	}

	return fmt.Sprintf("%s%x", cfg.seedIDPrefix, hash.Sum(nil))
}

// query holds a parsed input line.
type query struct {
	text string
	id   string
}

func (q query) inputKey() string {
	if q.id != "" {
		return q.id
	}

	return q.text
}

// readQueries reads all non-empty lines from r and parses optional custom IDs
// using the "#!#" delimiter (same format as CreateSeedJobs).
func readQueries(r io.Reader, checkIDs bool) ([]query, error) {
	ids := make(map[string]string)

	var queries []query

	scanner := bufio.NewScanner(r)

	for scanner.Scan() {
		q, ok, parseErr := parseQueryLine(scanner.Text())
		if parseErr != nil {
			return nil, parseErr
		}

		if !ok {
			continue
		}

		// Conflicting labels may land in separate batches and escape per-batch validation.
		if checkIDs {
			key := q.inputKey()
			if previous, exists := ids[key]; exists && previous != q.text {
				return nil, fmt.Errorf("different searches share input ID %q", key)
			}

			ids[key] = q.text
		}

		queries = append(queries, q)
	}

	return queries, scanner.Err()
}

func parseQueryLine(line string) (query, bool, error) {
	line = strings.TrimSpace(line)
	if line == "" {
		return query{}, false, nil
	}

	var q query

	if before, after, ok := strings.Cut(line, "#!#"); ok {
		q.text = strings.TrimSpace(before)
		q.id = strings.TrimSpace(after)
	} else {
		q.text = line
	}

	if q.text == "" {
		return query{}, false, fmt.Errorf("invalid query line %q: empty query text", line)
	}

	return q, true, nil
}

func LoadCustomWriter(pluginDir, pluginName string) (scrapemate.ResultWriter, error) {
	files, err := os.ReadDir(pluginDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read plugin directory: %w", err)
	}

	for _, file := range files {
		if file.IsDir() {
			continue
		}

		if filepath.Ext(file.Name()) != ".so" && filepath.Ext(file.Name()) != ".dll" {
			continue
		}

		pluginPath := filepath.Join(pluginDir, file.Name())

		p, err := plugin.Open(pluginPath)
		if err != nil {
			return nil, fmt.Errorf("failed to open plugin %s: %w", file.Name(), err)
		}

		symWriter, err := p.Lookup(pluginName)
		if err != nil {
			return nil, fmt.Errorf("failed to lookup symbol %s: %w", pluginName, err)
		}

		writer, ok := symWriter.(*scrapemate.ResultWriter)
		if !ok {
			return nil, fmt.Errorf("unexpected type %T from writer symbol in plugin %s", symWriter, file.Name())
		}

		return *writer, nil
	}

	return nil, fmt.Errorf("no plugin found in %s", pluginDir)
}
