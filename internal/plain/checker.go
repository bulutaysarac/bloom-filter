package plain

import (
	"context"
	"fmt"
	"sync/atomic"

	"github.com/redis/go-redis/v9"

	"github.com/bulutaysarac/bloom-filter-benchmark/internal/checker"
)

// Compile-time interface check.
var _ checker.Checker = (*Checker)(nil)

// Checker queries Redis directly for every lookup.
// This serves as the baseline to compare against the Bloom filter approach.
type Checker struct {
	client *redis.Client
	key    string // Redis SET key

	totalChecks atomic.Int64
	redisChecks atomic.Int64
}

func New(client *redis.Client) *Checker {
	return &Checker{
		client: client,
		key:    "plain:ids",
	}
}

// Add inserts IDs into a Redis SET.
func (c *Checker) Add(ctx context.Context, ids []string) error {
	pipe := c.client.Pipeline()
	for _, id := range ids {
		pipe.SAdd(ctx, c.key, id)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("redis sadd: %w", err)
	}
	return nil
}

// Check queries Redis for every unique ID — no pre-filtering.
// Duplicate IDs in the input are deduplicated before hitting Redis.
func (c *Checker) Check(ctx context.Context, ids []string) (map[string]bool, error) {
	// Deduplicate to avoid redundant Redis commands.
	unique := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		unique[id] = struct{}{}
	}

	result := make(map[string]bool, len(unique))

	pipe := c.client.Pipeline()
	cmds := make(map[string]*redis.BoolCmd, len(unique))
	for id := range unique {
		cmds[id] = pipe.SIsMember(ctx, c.key, id)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, fmt.Errorf("redis sismember: %w", err)
	}

	for id, cmd := range cmds {
		exists, _ := cmd.Result()
		result[id] = exists
		c.totalChecks.Add(1)
		c.redisChecks.Add(1)
	}

	return result, nil
}

// Stats returns runtime counters for benchmarking.
func (c *Checker) Stats() map[string]int64 {
	return map[string]int64{
		"total_checks": c.totalChecks.Load(),
		"redis_checks": c.redisChecks.Load(),
	}
}
