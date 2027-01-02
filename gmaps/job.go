package gmaps

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
	"uuid"

	"github.com/PuerkitoBio/goquery"
	"github.com/gosom/scrapemate"

	"github.com/gosom/google-maps-scraper/deduper"
	"github.com/gosom/google-maps-scraper/exiter"
)

const (
	requestMethodGet   = "GET"
	languageQueryParam = "hl"
)

type GmapJobOptions func(*GmapJob)

type GmapJob struct {
	scrapemate.Job

	MaxDepth     int
	LangCode     string
	ExtractEmail bool

	Deduper                 deduper.Deduper
	ExitMonitor             exiter.Exiter
	ExtractExtraReviews     bool
	WriterManagedCompletion bool
	SkipPlace               func(context.Context, *Entry) bool
	CompletionTracker       CompletionTracker
}

func NewGmapJob(
	id, langCode, query string,
	maxDepth int,
	extractEmail bool,
	geoCoordinates string,
	zoom int,
	opts ...GmapJobOptions,
) *GmapJob {
	var mapURL string

	switch {
	case isGoogleMapsURL(query):
		mapURL = sanitizePlaceURL(strings.TrimSpace(query))
	case geoCoordinates != "" && zoom > 0:
		query = url.QueryEscape(query)
		mapURL = fmt.Sprintf("https://www.google.com/maps/search/%s/@%s,%dz", query, strings.ReplaceAll(geoCoordinates, " ", ""), zoom)
	default:
		// Warning: geo and zoom MUST be both set or not
		query = url.QueryEscape(query)
		mapURL = fmt.Sprintf("https://www.google.com/maps/search/%s", query)
	}

	const (
		maxRetries = 3
		prio       = scrapemate.PriorityLow
	)

	if id == "" {
		id = uuid.NewV4().String()
	}

	job := GmapJob{
		Job: scrapemate.Job{
			ID:         id,
			Method:     http.MethodGet,
			URL:        mapURL,
			URLParams:  map[string]string{languageQueryParam: langCode},
			MaxRetries: maxRetries,
			Priority:   prio,
		},
		MaxDepth:     maxDepth,
		LangCode:     langCode,
		ExtractEmail: extractEmail,
	}

	for _, opt := range opts {
		opt(&job)
	}

	return &job
}

func WithDeduper(d deduper.Deduper) GmapJobOptions {
	return func(j *GmapJob) {
		j.Deduper = d
	}
}

func WithExitMonitor(e exiter.Exiter) GmapJobOptions {
	return func(j *GmapJob) {
		j.ExitMonitor = e
	}
}

func WithExtraReviews() GmapJobOptions {
	return func(j *GmapJob) {
		j.ExtractExtraReviews = true
	}
}

func WithWriterManagedCompletion() GmapJobOptions {
	return func(j *GmapJob) {
		j.WriterManagedCompletion = true
	}
}

func WithGmapCompletionTracker(tracker CompletionTracker) GmapJobOptions {
	return func(j *GmapJob) {
		j.CompletionTracker = tracker
	}
}

func (j *GmapJob) UseInResults() bool {
	return false
}

func (j *GmapJob) ProcessOnFetchError() bool {
	return true
}

func (j *GmapJob) Process(ctx context.Context, resp *scrapemate.Response) (_ any, _ []scrapemate.IJob, processErr error) {
	defer func() { reportSearchError(ctx, processErr) }()
	defer func() {
		resp.Document = nil
		resp.Body = nil
	}()

	if resp.Error == nil && resp.StatusCode >= http.StatusBadRequest {
		resp.Error = fmt.Errorf("search returned HTTP %d", resp.StatusCode)
	}

	if resp.Error != nil {
		if j.ExitMonitor != nil {
			j.ExitMonitor.IncrSeedCompleted(1)
		}

		return nil, nil, resp.Error
	}

	log := scrapemate.GetLoggerFromContext(ctx)

	doc, ok := resp.Document.(*goquery.Document)
	if !ok {
		if j.ExitMonitor != nil {
			j.ExitMonitor.IncrSeedCompleted(1)
		}

		return nil, nil, fmt.Errorf("could not convert to goquery document")
	}

	var opts []PlaceJobOptions
	if j.ExitMonitor != nil {
		opts = append(opts, WithPlaceJobExitMonitor(j.ExitMonitor))
	}

	if j.WriterManagedCompletion {
		opts = append(opts, WithPlaceJobWriterManagedCompletion())
	}

	var next []scrapemate.IJob

	var skipped int

	addPlace := func(link string) {
		if link == "" {
			return
		}

		if j.Deduper != nil && !j.Deduper.AddIfNotExists(ctx, placeURLKey(link)) {
			return
		}

		if j.SkipPlace != nil && j.SkipPlace(ctx, discoveredPlace(j.ID, link)) {
			skipped++
			return
		}

		next = append(next, NewPlaceJob(j.ID, j.LangCode, link, j.ExtractEmail, j.ExtractExtraReviews, opts...))
	}

	if strings.Contains(resp.URL, "/maps/place/") {
		addPlace(resp.URL)
	} else {
		doc.Find(`div[role=feed] div[jsaction]>a`).Each(func(_ int, s *goquery.Selection) {
			addPlace(s.AttrOr("href", ""))
		})
	}

	// A zero-result search can checkpoint here. Do this before the exit monitor cancels the run.
	if j.CompletionTracker != nil && ctx.Err() == nil {
		if err := j.CompletionTracker.SeedDiscovered(j.ID, len(next)); err != nil {
			if j.ExitMonitor != nil {
				j.ExitMonitor.IncrSeedCompleted(1)
			}

			return nil, nil, err
		}
	}

	if j.ExitMonitor != nil {
		j.ExitMonitor.IncrPlacesFound(len(next))
		j.ExitMonitor.IncrSeedCompleted(1)
	}

	log.Info(fmt.Sprintf("%d places found", len(next)+skipped), "skipped", skipped)

	return nil, next, nil
}

func warmupConsent(page scrapemate.BrowserPage) error {
	_, err := page.Goto("https://www.google.com/maps", scrapemate.WaitUntilDOMContentLoaded)
	if err != nil {
		return err
	}

	if strings.Contains(page.URL(), "consent.google") {
		log.Println("consent detected, clicking reject")
		clickRejectCookiesIfRequired(page)
		_ = page.WaitForURL("**google.com/maps**", 30*time.Second)
	}

	return nil
}

func (j *GmapJob) BrowserActions(ctx context.Context, page scrapemate.BrowserPage) scrapemate.Response {
	var resp scrapemate.Response

	if err := warmupConsent(page); err != nil {
		resp.Error = err
		return resp
	}

	pageResponse, err := page.Goto(j.GetFullURL(), scrapemate.WaitUntilDOMContentLoaded)
	if err != nil {
		resp.Error = err

		return resp
	}

	clickRejectCookiesIfRequired(page)

	const defaultTimeout = 5 * time.Second

	// Ignore WaitForURL errors — Google Maps may redirect slowly especially via proxy
	_ = page.WaitForURL(page.URL(), defaultTimeout)

	resp.URL = pageResponse.URL
	resp.StatusCode = pageResponse.StatusCode
	resp.Headers = pageResponse.Headers

	// When Google Maps finds only 1 place, it slowly redirects to that place's URL
	// check element scroll
	sel := `div[role='feed']`

	err = page.WaitForSelector(sel, 10*time.Second)

	var singlePlace bool

	if err != nil {
		waitCtx, waitCancel := context.WithTimeout(ctx, time.Second*5)
		defer waitCancel()

		singlePlace = waitUntilURLContains(waitCtx, page, "/maps/place/")

		waitCancel()
	}

	if singlePlace {
		resp.URL = page.URL()

		var body string

		body, err = page.Content()
		if err != nil {
			resp.Error = err
			return resp
		}

		resp.Body = []byte(body)

		return resp
	}

	scrollSelector := `div[role='feed']`

	_, err = scroll(ctx, page, j.MaxDepth, scrollSelector)
	if err != nil {
		resp.Error = err

		return resp
	}

	body, err := page.Content()
	if err != nil {
		resp.Error = err
		return resp
	}

	resp.Body = []byte(body)

	return resp
}

func waitUntilURLContains(ctx context.Context, page scrapemate.BrowserPage, s string) bool {
	ticker := time.NewTicker(time.Millisecond * 150)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
			if strings.Contains(page.URL(), s) {
				return true
			}
		}
	}
}

func clickRejectCookiesIfRequired(page scrapemate.BrowserPage) {
	// Use JavaScript to find and click - faster than multiple locator calls
	_, _ = page.Eval(`() => {
		// Try consent form buttons first
		const consentForm = document.querySelector('form[action*="consent.google"]');
		if (consentForm) {
			const btn = consentForm.querySelector('button, input[type="submit"]');
			if (btn) {
				btn.click();
				return true;
			}
		}
		// Try reject/decline buttons
		const buttons = document.querySelectorAll('button, input[type="submit"]');
		for (const btn of buttons) {
			const text = (btn.textContent || btn.value || '').toLowerCase();
			if (text.includes('reject') || text.includes('decline') || text.includes('ablehnen')) {
				btn.click();
				return true;
			}
		}
		return false;
	}`)
}

func scroll(ctx context.Context,
	page scrapemate.BrowserPage,
	maxDepth int,
	scrollSelector string,
) (int, error) {
	expr := `async () => {
		const el = document.querySelector("` + scrollSelector + `");
		el.scrollTop = el.scrollHeight;

		return new Promise((resolve, reject) => {
  			setTimeout(() => {
    		resolve(el.scrollHeight);
  			}, %d);
		});
	}`

	var currentScrollHeight int
	// Scroll to the bottom of the page.
	waitTime := 100.
	cnt := 0

	const (
		timeout  = 500
		maxWait2 = 2000
	)

	for i := 0; i < maxDepth; i++ {
		cnt++
		waitTime2 := timeout * cnt

		if waitTime2 > timeout {
			waitTime2 = maxWait2
		}

		// Scroll to the bottom of the page.
		scrollHeight, err := page.Eval(fmt.Sprintf(expr, waitTime2))
		if err != nil {
			return cnt, err
		}

		// Handle both int and float64 because browser-evaluated numbers may arrive as either type.
		var height int

		switch v := scrollHeight.(type) {
		case int:
			height = v
		case float64:
			height = int(v)
		default:
			return cnt, fmt.Errorf("scrollHeight is not a number, got %T", scrollHeight)
		}

		if height == currentScrollHeight {
			break
		}

		currentScrollHeight = height

		select {
		case <-ctx.Done():
			return currentScrollHeight, nil
		default:
		}

		waitTime *= 1.5

		if waitTime > maxWait2 {
			waitTime = maxWait2
		}

		page.WaitForTimeout(time.Duration(waitTime) * time.Millisecond)
	}

	return cnt, nil
}

func isGoogleMapsURL(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}

	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		u, err := url.Parse(s)
		if err != nil {
			return false
		}

		host := strings.ToLower(u.Hostname())
		if host == "maps.app.goo.gl" {
			return true
		}

		return (host == "google.com" || strings.HasSuffix(host, ".google.com")) &&
			(strings.Contains(u.EscapedPath(), "/maps") || strings.Contains(u.Path, "/maps"))
	}

	if strings.HasPrefix(s, "maps.app.goo.gl") {
		return true
	}

	return false
}
