//nolint:testpackage // Exercise the file runner's internal dispatcher.
package filerunner

import (
	"context"
	"testing"
	"time"

	"github.com/gosom/scrapemate"
	"github.com/stretchr/testify/require"
)

func TestDetailedGridProviderDrainsFanoutBeforeNextSeed(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	first := &scrapemate.Job{ID: "first"}
	second := &scrapemate.Job{ID: "second"}
	provider := newDetailedGridProvider(ctx, []scrapemate.IJob{first, second})
	jobs, _ := provider.Jobs(ctx)

	next := func() scrapemate.IJob {
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
			return nil
		case job := <-jobs:
			return job
		}
	}

	require.Same(t, first, next())

	// A single worker must be able to submit all children before reading again.
	const fanout = 4 * gridBatchSize

	child := &scrapemate.Job{ParentID: first.ID}
	for range fanout {
		require.NoError(t, provider.Push(ctx, child))
	}

	for range fanout {
		require.Same(t, child, next())
	}

	require.Same(t, second, next())
	cancel()
	<-provider.done
	require.ErrorIs(t, provider.Push(t.Context(), child), context.Canceled)
}
