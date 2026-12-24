package gmaps

import "context"

type retryInterruptedEnrichmentKey struct{}

// WithRetryInterruptedEnrichment makes an interrupted enrichment job return
// the context error so its caller can keep the search eligible for resume.
func WithRetryInterruptedEnrichment(ctx context.Context) context.Context {
	return context.WithValue(ctx, retryInterruptedEnrichmentKey{}, true)
}

func interruptedEnrichment(ctx context.Context) error {
	if retry, _ := ctx.Value(retryInterruptedEnrichmentKey{}).(bool); retry {
		return ctx.Err()
	}

	return nil
}
