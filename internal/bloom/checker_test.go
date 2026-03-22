package bloom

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
	return New(client, 1000, 0.01), mr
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

	if err := c.Add(ctx, []string{"a"}); err != nil {
		t.Fatalf("Add: %v", err)
	}

	results, err := c.Check(ctx, []string{"a", "a", "a"})
	if err != nil {
		t.Fatalf("Check: %v", err)
	}

	if !results["a"] {
		t.Error("expected a to be true")
	}

	stats := c.Stats()
	// Dedup should count only 1 unique ID, not 3.
	if stats["total_checks"] != 1 {
		t.Errorf("expected total_checks=1, got %d", stats["total_checks"])
	}
}

func TestStatsCounters(t *testing.T) {
	c, _ := setup(t)
	ctx := context.Background()

	c.Add(ctx, []string{"a", "b"})

	// Check 2 existing + 2 non-existing.
	c.Check(ctx, []string{"a", "b", "x", "y"})

	stats := c.Stats()
	if stats["total_checks"] != 4 {
		t.Errorf("expected total_checks=4, got %d", stats["total_checks"])
	}
	// "x" and "y" should be skipped by bloom (definitely not in set).
	if stats["bloom_skipped"] != 2 {
		t.Errorf("expected bloom_skipped=2, got %d", stats["bloom_skipped"])
	}
	// "a" and "b" pass bloom and confirmed by Redis.
	if stats["redis_checks"] != 2 {
		t.Errorf("expected redis_checks=2, got %d", stats["redis_checks"])
	}
	if stats["false_positives"] != 0 {
		t.Errorf("expected false_positives=0, got %d", stats["false_positives"])
	}
}

func TestConcurrentAddAndCheck(t *testing.T) {
	c, _ := setup(t)
	ctx := context.Background()

	// Pre-seed some data.
	c.Add(ctx, []string{"seed"})

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 100; i++ {
			c.Add(ctx, []string{"concurrent"})
		}
	}()

	for i := 0; i < 100; i++ {
		c.Check(ctx, []string{"seed", "concurrent", "missing"})
	}
	<-done
}
