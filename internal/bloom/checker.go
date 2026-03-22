package bloom

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"

	bloomfilter "github.com/bits-and-blooms/bloom/v3"
	"github.com/redis/go-redis/v9"

	"github.com/bulutaysarac/bloom-filter-benchmark/internal/checker"
)

// Compile-time interface check.
var _ checker.Checker = (*Checker)(nil)

// Checker uses an in-memory Bloom filter as the first line of defense before Redis.
// When a key is checked, the Bloom filter eliminates definite non-members instantly,
// so only "maybe" results reach Redis. This dramatically reduces Redis load when
// the majority of lookups are for non-existing keys.
type Checker struct {
	mu     sync.RWMutex
	filter *bloomfilter.BloomFilter
	client *redis.Client
	key    string // Redis SET key

	totalChecks  atomic.Int64
	redisChecks  atomic.Int64
	bloomSkipped atomic.Int64 // queries that never hit Redis (bloom said "definitely not")
	falsePos     atomic.Int64 // bloom said "maybe" but Redis said "no"
}

// New creates a Checker with a Bloom filter sized for expectedItems at the given
// false positive rate (e.g. 0.01 = 1%).
func New(client *redis.Client, expectedItems uint, fpRate float64) *Checker {
	return &Checker{
		filter: bloomfilter.NewWithEstimates(expectedItems, fpRate),
		client: client,
		key:    "bloom:ids",
	}
}

// Add inserts IDs into both Redis and the Bloom filter atomically under a write lock.
// The lock is held across both writes to prevent a concurrent Check from seeing the
// ID in Redis but not in the Bloom filter (which would cause a false negative —
// something a Bloom filter must never produce).
func (c *Checker) Add(ctx context.Context, ids []string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	pipe := c.client.Pipeline()
	for _, id := range ids {
		pipe.SAdd(ctx, c.key, id)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("redis sadd: %w", err)
	}

	for _, id := range ids {
		c.filter.AddString(id)
	}
	return nil
}

// Check tests each ID against the Bloom filter first. IDs that the filter rejects
// ("definitely not in set") are returned as false without touching Redis. Remaining
// IDs are deduplicated and verified against Redis via a single pipeline call.
func (c *Checker) Check(ctx context.Context, ids []string) (map[string]bool, error) {
	result := make(map[string]bool, len(ids))

	// Bloom pre-check under read lock — concurrent Checks can run in parallel,
	// but an Add will wait until all reads finish.
	var maybeIDs []string
	seen := make(map[string]struct{}, len(ids))

	c.mu.RLock()
	for _, id := range ids {
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}

		c.totalChecks.Add(1)
		if !c.filter.TestString(id) {
			result[id] = false
			c.bloomSkipped.Add(1)
		} else {
			maybeIDs = append(maybeIDs, id)
		}
	}
	c.mu.RUnlock()

	if len(maybeIDs) == 0 {
		return result, nil
	}

	// Only deduplicated IDs that passed the Bloom filter reach Redis.
	pipe := c.client.Pipeline()
	cmds := make(map[string]*redis.BoolCmd, len(maybeIDs))
	for _, id := range maybeIDs {
		cmds[id] = pipe.SIsMember(ctx, c.key, id)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, fmt.Errorf("redis sismember: %w", err)
	}

	for id, cmd := range cmds {
		exists, _ := cmd.Result()
		result[id] = exists
		c.redisChecks.Add(1)
		if !exists {
			c.falsePos.Add(1)
		}
	}

	return result, nil
}

// Stats returns runtime counters for observability and benchmarking.
func (c *Checker) Stats() map[string]int64 {
	return map[string]int64{
		"total_checks":    c.totalChecks.Load(),
		"redis_checks":    c.redisChecks.Load(),
		"bloom_skipped":   c.bloomSkipped.Load(),
		"false_positives": c.falsePos.Load(),
	}
}
