// Package checker defines the common interface for list membership services.
// Both the Bloom filter and plain Redis implementations satisfy this interface,
// allowing the HTTP layer and benchmark to work with either interchangeably.
package checker

import "context"

// Checker abstracts a list membership store.
// Add populates the backing store; Check tests multiple IDs in one call.
type Checker interface {
	Add(ctx context.Context, ids []string) error
	Check(ctx context.Context, ids []string) (map[string]bool, error)
	Stats() map[string]int64
}
