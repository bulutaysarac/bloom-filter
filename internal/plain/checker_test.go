package plain

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func setup(t *testing.T) (*Checker, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	return New(client), mr
}

func TestAddAndCheckExisting(t *testing.T) {
	c, _ := setup(t)
	ctx := context.Background()

	if err := c.Add(ctx, []string{"a", "b", "c"}); err != nil {
		t.Fatalf("Add: %v", err)
	}

	results, err := c.Check(ctx, []string{"a", "b", "c"})
	if err != nil {
		t.Fatalf("Check: %v", err)
	}

	for _, id := range []string{"a", "b", "c"} {
		if !results[id] {
			t.Errorf("expected %s to be true", id)
		}
	}
}

func TestCheckNonExisting(t *testing.T) {
	c, _ := setup(t)
	ctx := context.Background()

	results, err := c.Check(ctx, []string{"x", "y"})
	if err != nil {
		t.Fatalf("Check: %v", err)
	}

	for _, id := range []string{"x", "y"} {
		if results[id] {
			t.Errorf("expected %s to be false", id)
		}
	}
}

func TestCheckDedup(t *testing.T) {
	c, _ := setup(t)
	ctx := context.Background()

	c.Add(ctx, []string{"a"})

	results, err := c.Check(ctx, []string{"a", "a", "a"})
	if err != nil {
		t.Fatalf("Check: %v", err)
	}

	if !results["a"] {
		t.Error("expected a to be true")
	}

	stats := c.Stats()
	if stats["total_checks"] != 1 {
		t.Errorf("expected total_checks=1, got %d", stats["total_checks"])
	}
}

func TestStatsCounters(t *testing.T) {
	c, _ := setup(t)
	ctx := context.Background()

	c.Add(ctx, []string{"a", "b"})
	c.Check(ctx, []string{"a", "b", "x", "y"})

	stats := c.Stats()
	if stats["total_checks"] != 4 {
		t.Errorf("expected total_checks=4, got %d", stats["total_checks"])
	}
	// Plain checker sends every unique ID to Redis.
	if stats["redis_checks"] != 4 {
		t.Errorf("expected redis_checks=4, got %d", stats["redis_checks"])
	}
}
