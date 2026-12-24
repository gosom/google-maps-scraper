package filerunner

import (
	"context"

	"github.com/gosom/scrapemate"
)

// detailedGridProvider dispatches one batch of grid cells and their descendants.
// Its dispatcher can accept child jobs while all workers are busy submitting them.
type detailedGridProvider struct {
	children chan scrapemate.IJob
	jobs     chan scrapemate.IJob
	done     chan struct{}
}

func newDetailedGridProvider(ctx context.Context, seeds []scrapemate.IJob) *detailedGridProvider {
	p := &detailedGridProvider{
		children: make(chan scrapemate.IJob),
		jobs:     make(chan scrapemate.IJob),
		done:     make(chan struct{}),
	}

	go p.dispatch(ctx, seeds)

	return p
}

func (p *detailedGridProvider) Jobs(context.Context) (jobs <-chan scrapemate.IJob, errs <-chan error) {
	return p.jobs, nil
}

func (p *detailedGridProvider) Push(ctx context.Context, job scrapemate.IJob) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-p.done:
		return context.Canceled
	case p.children <- job:
		return nil
	}
}

func (p *detailedGridProvider) dispatch(ctx context.Context, seeds []scrapemate.IJob) {
	defer close(p.done)

	var children []scrapemate.IJob

	for {
		var (
			next scrapemate.IJob
			out  chan scrapemate.IJob
		)

		// Prefer finishing already discovered places over opening more cells.
		switch {
		case len(children) > 0:
			next, out = children[0], p.jobs
		case len(seeds) > 0:
			next, out = seeds[0], p.jobs
		}

		select {
		case <-ctx.Done():
			return
		case child := <-p.children:
			children = append(children, child)
		case out <- next:
			if len(children) > 0 {
				children[0] = nil
				children = children[1:]
			} else {
				seeds = seeds[1:]
			}
		}
	}
}
