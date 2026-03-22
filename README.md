# Bloom Filter vs Plain Redis — List Checker Benchmark

A benchmark application that demonstrates how Bloom filters reduce Redis load in list membership checks. Two identical HTTP services are compared side by side: one fronted by an in-memory Bloom filter, one querying Redis directly.

Based on the article: [How Bloom Filters Help You Save Memory and Time in Large-Scale Applications](https://medium.com/@bulutaysarac/how-bloom-filters-help-you-save-memory-and-time-in-large-scale-applications-3ad270a7a4e9)

## How It Works

```
                    ┌─────────────┐
  POST /check ────▶ │ Bloom Filter │
  ["id1","id2"]     │ (in-memory)  │
                    └──────┬──────┘
                           │
              ┌────────────┴────────────┐
              │                         │
        "definitely not"          "maybe exists"
              │                         │
         return false            ┌──────▼──────┐
                                 │    Redis     │
                                 │  SISMEMBER   │
                                 └──────┬──────┘
                                        │
                                  return true/false
```

**Bloom + Redis** (`bloom-service`): Checks the Bloom filter first. If the filter says "definitely not" → returns `false` without touching Redis. If "maybe" → confirms with Redis. This eliminates unnecessary Redis calls for non-existing keys.

**Plain Redis** (`plain-service`): Every check goes directly to Redis. No pre-filtering.

## Architecture

| Service | Port | Description |
|---------|------|-------------|
| `bloom-service` | 8081 | Bloom filter + Redis |
| `plain-service` | 8082 | Plain Redis (baseline) |
| `redis` | 6379 | Shared Redis instance |
| `benchmark` | — | Runs once, prints comparison |

## Prerequisites

- Docker & Docker Compose
- GNU Make

## Quick Start

```bash
# Run unit tests
make test

# Build, run benchmark, cleanup — all in one command
make all

# Or step by step
make build        # Build Docker images
make up           # Start Redis + both services
make benchmark    # Run the benchmark
make logs         # Follow service logs
make down         # Stop everything
make clean        # Stop + remove images
```

### Custom Parameters

```bash
make benchmark ITEMS=500000 QUERIES=1000000 BATCH=200 HIT_RATIO=0.3
```

| Parameter | Default | Description |
|-----------|---------|-------------|
| `ITEMS` | 100000 | Number of product IDs to seed |
| `QUERIES` | 200000 | Total check queries to run |
| `BATCH` | 100 | IDs per HTTP request |
| `HIT_RATIO` | 0.5 | Fraction of queries for existing IDs (0.0–1.0) |

## API

### `POST /add` — Add IDs to the list

```bash
curl -X POST http://localhost:8081/add \
  -H "Content-Type: application/json" \
  -d '{"ids": ["product_1", "product_2", "product_3"]}'
```

```json
{"added": 3}
```

### `POST /check` — Check if IDs exist (bulk)

```bash
curl -X POST http://localhost:8081/check \
  -H "Content-Type: application/json" \
  -d '{"ids": ["product_1", "product_nonexistent"]}'
```

```json
{"results": {"product_1": true, "product_nonexistent": false}}
```

### `GET /stats` — Runtime counters

```json
{
  "stats": {
    "total_checks": 200000,
    "redis_checks": 100420,
    "bloom_skipped": 99580,
    "false_positives": 420
  }
}
```

### `GET /health`

```json
{"status": "ok"}
```

## Example Output

```
═══════════════════════════════════════════════════════════════
                     BENCHMARK RESULTS
═══════════════════════════════════════════════════════════════
Metric                         Bloom+Redis        Plain Redis
───────────────────────────────────────────────────────────────
Total IDs Checked                   200000             200000
Redis Calls                         100420             200000
Bloom Filter Skipped                 99580                N/A
Redis Calls Saved                    49.8%                N/A
HTTP Requests                         2000               2000
Total Duration                        1.2s               2.1s
Throughput (checks/sec)          166667/s            95238/s
Avg Latency/Request                  600µs              1050µs
═══════════════════════════════════════════════════════════════

⚡ Bloom filter service is 1.75x faster
💾 Bloom filter saved 99580/200000 (49.8%) Redis calls
```

## Project Structure

```
├── cmd/
│   ├── bloom-service/main.go      # HTTP service with Bloom filter + Redis
│   ├── plain-service/main.go      # HTTP service with plain Redis
│   ├── benchmark/main.go          # Benchmark runner (HTTP client)
│   └── reporter/main.go           # Test reporter (go test -json → JSON report)
├── internal/
│   ├── checker/checker.go         # Common Checker interface
│   ├── bloom/
│   │   ├── checker.go             # Bloom filter implementation
│   │   └── checker_test.go        # Unit tests
│   ├── plain/
│   │   ├── checker.go             # Plain Redis implementation
│   │   └── checker_test.go        # Unit tests
│   ├── server/
│   │   ├── handler.go             # Shared HTTP handlers
│   │   ├── handler_test.go        # HTTP endpoint tests
│   │   └── server.go              # Graceful shutdown lifecycle
│   ├── redis/client.go            # Redis client factory
│   └── config/config.go           # Environment-based configuration
├── Dockerfile                     # Multi-stage build (3 binaries)
├── Dockerfile.test                # Test runner with reporter
├── docker-compose.yml
├── Makefile
└── go.mod
```

## Test Reports

`make test` and `make benchmark` save JSON reports to `test-results/` (gitignored):

- `test-results/report.json` — Unit test results (per-test pass/fail, timing, package summary)
- `test-results/benchmark.json` — Benchmark results (throughput, latency, Redis calls saved, speedup factor)

## Tech Stack

- **Go 1.22** with stdlib `net/http` (no framework)
- **[bits-and-blooms/bloom](https://github.com/bits-and-blooms/bloom)** — Production-ready Bloom filter
- **[go-redis](https://github.com/redis/go-redis)** — Official Redis client with pipeline support
- **Redis 7** — Shared backing store
- **Docker Compose** — Orchestration
