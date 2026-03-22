// Benchmark client that seeds both services with identical data, runs the same
// query workload against each, then prints a side-by-side comparison table and
// writes a JSON report to the specified output path.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type StatsResponse struct {
	Stats map[string]int64 `json:"stats"`
}

// BenchmarkReport is the JSON structure written to the report file.
type BenchmarkReport struct {
	Timestamp string          `json:"timestamp"`
	Config    ReportConfig    `json:"config"`
	Bloom     ServiceResult   `json:"bloom_service"`
	Plain     ServiceResult   `json:"plain_service"`
	Comparison ComparisonResult `json:"comparison"`
}

type ReportConfig struct {
	Items    int     `json:"items"`
	Queries  int     `json:"queries"`
	Batch    int     `json:"batch"`
	HitRatio float64 `json:"hit_ratio"`
}

type ServiceResult struct {
	TotalChecks    int64   `json:"total_checks"`
	RedisChecks    int64   `json:"redis_checks"`
	BloomSkipped   int64   `json:"bloom_skipped,omitempty"`
	FalsePositives int64   `json:"false_positives,omitempty"`
	HTTPRequests   int     `json:"http_requests"`
	DurationMs     float64 `json:"duration_ms"`
	Throughput     float64 `json:"throughput_per_sec"`
	AvgLatencyUs   float64 `json:"avg_latency_us"`
}

type ComparisonResult struct {
	SpeedupFactor   float64 `json:"speedup_factor"`
	RedisCallsSaved int64   `json:"redis_calls_saved"`
	RedisCallsPct   float64 `json:"redis_calls_saved_pct"`
}

func main() {
	numItems := flag.Int("items", 100000, "number of product IDs to seed")
	numQueries := flag.Int("queries", 200000, "total check queries")
	batchSize := flag.Int("batch", 100, "IDs per check request")
	hitRatio := flag.Float64("hit-ratio", 0.5, "fraction of queries for existing IDs")
	bloomURL := flag.String("bloom-url", "http://bloom-service:8081", "bloom service base URL")
	plainURL := flag.String("plain-url", "http://plain-service:8082", "plain service base URL")
	reportPath := flag.String("report", "", "JSON report output path (e.g. /results/benchmark.json)")
	flag.Parse()

	// Environment variables override flags (useful inside Docker).
	if v := os.Getenv("BLOOM_URL"); v != "" {
		*bloomURL = v
	}
	if v := os.Getenv("PLAIN_URL"); v != "" {
		*plainURL = v
	}
	if v := os.Getenv("REPORT_PATH"); v != "" {
		*reportPath = v
	}

	fmt.Println("╔═══════════════════════════════════════════════════════════════╗")
	fmt.Println("║       Bloom Filter vs Plain Redis - List Checker Benchmark   ║")
	fmt.Println("╠═══════════════════════════════════════════════════════════════╣")
	fmt.Printf("║  Items: %-10d  Queries: %-10d  Batch: %-6d      ║\n", *numItems, *numQueries, *batchSize)
	fmt.Printf("║  Hit Ratio: %-6.0f%%                                           ║\n", *hitRatio*100)
	fmt.Println("╚═══════════════════════════════════════════════════════════════╝")

	seedIDs := make([]string, *numItems)
	for i := range seedIDs {
		seedIDs[i] = fmt.Sprintf("product_%d", i)
	}

	// Build query set: first half are existing IDs, second half are guaranteed misses.
	// This split is controlled by hitRatio — the non-existing portion is where the
	// Bloom filter shines by skipping Redis entirely.
	numExisting := int(float64(*numQueries) * *hitRatio)
	queryIDs := make([]string, *numQueries)
	for i := 0; i < *numQueries; i++ {
		if i < numExisting {
			queryIDs[i] = seedIDs[i%*numItems]
		} else {
			queryIDs[i] = fmt.Sprintf("product_nonexistent_%d", i)
		}
	}

	fmt.Println("\n📦 Seeding both services...")
	seedService(*bloomURL, seedIDs, *batchSize)
	seedService(*plainURL, seedIDs, *batchSize)
	fmt.Println("   Done.")

	fmt.Println("\n🔬 Benchmarking Bloom + Redis service...")
	bloomDuration, bloomReqs := benchmarkService(*bloomURL, queryIDs, *batchSize)
	bloomStats := getStats(*bloomURL)

	fmt.Println("🔬 Benchmarking Plain Redis service...")
	plainDuration, plainReqs := benchmarkService(*plainURL, queryIDs, *batchSize)
	plainStats := getStats(*plainURL)

	printResults(bloomDuration, plainDuration, bloomReqs, plainReqs, bloomStats, plainStats)

	if *reportPath != "" {
		report := buildReport(
			*numItems, *numQueries, *batchSize, *hitRatio,
			bloomDuration, plainDuration,
			bloomReqs, plainReqs,
			bloomStats, plainStats,
		)
		writeReport(*reportPath, report)
	}
}

func buildReport(items, queries, batch int, hitRatio float64, bloomDur, plainDur time.Duration, bloomReqs, plainReqs int, bloomStats, plainStats map[string]int64) BenchmarkReport {
	bloomResult := ServiceResult{
		TotalChecks:    bloomStats["total_checks"],
		RedisChecks:    bloomStats["redis_checks"],
		BloomSkipped:   bloomStats["bloom_skipped"],
		FalsePositives: bloomStats["false_positives"],
		HTTPRequests:   bloomReqs,
		DurationMs:     float64(bloomDur.Milliseconds()),
	}
	if bloomDur > 0 {
		bloomResult.Throughput = float64(bloomResult.TotalChecks) / bloomDur.Seconds()
	}
	if bloomReqs > 0 {
		bloomResult.AvgLatencyUs = float64(bloomDur.Microseconds()) / float64(bloomReqs)
	}

	plainResult := ServiceResult{
		TotalChecks:  plainStats["total_checks"],
		RedisChecks:  plainStats["redis_checks"],
		HTTPRequests: plainReqs,
		DurationMs:   float64(plainDur.Milliseconds()),
	}
	if plainDur > 0 {
		plainResult.Throughput = float64(plainResult.TotalChecks) / plainDur.Seconds()
	}
	if plainReqs > 0 {
		plainResult.AvgLatencyUs = float64(plainDur.Microseconds()) / float64(plainReqs)
	}

	comparison := ComparisonResult{}
	if bloomDur > 0 {
		comparison.SpeedupFactor = plainDur.Seconds() / bloomDur.Seconds()
	}
	if bloomResult.TotalChecks > 0 {
		comparison.RedisCallsSaved = bloomResult.BloomSkipped
		comparison.RedisCallsPct = float64(bloomResult.BloomSkipped) / float64(bloomResult.TotalChecks) * 100
	}

	return BenchmarkReport{
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Config: ReportConfig{
			Items:    items,
			Queries:  queries,
			Batch:    batch,
			HitRatio: hitRatio,
		},
		Bloom:      bloomResult,
		Plain:      plainResult,
		Comparison: comparison,
	}
}

func writeReport(path string, report BenchmarkReport) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		log.Printf("report mkdir: %v", err)
		return
	}
	f, err := os.Create(path)
	if err != nil {
		log.Printf("report create: %v", err)
		return
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	enc.Encode(report)
	fmt.Printf("📄 Report saved to %s\n", path)
}

func seedService(baseURL string, ids []string, batchSize int) {
	for i := 0; i < len(ids); i += batchSize {
		end := min(i+batchSize, len(ids))
		body, _ := json.Marshal(map[string][]string{"ids": ids[i:end]})
		resp, err := http.Post(baseURL+"/add", "application/json", bytes.NewReader(body))
		if err != nil {
			log.Fatalf("seed error: %v", err)
		}
		if resp.StatusCode != http.StatusOK {
			log.Fatalf("seed failed: %s returned %d", baseURL, resp.StatusCode)
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}
}

func benchmarkService(baseURL string, queryIDs []string, batchSize int) (time.Duration, int) {
	requests := 0
	start := time.Now()

	for i := 0; i < len(queryIDs); i += batchSize {
		end := min(i+batchSize, len(queryIDs))
		body, _ := json.Marshal(map[string][]string{"ids": queryIDs[i:end]})
		resp, err := http.Post(baseURL+"/check", "application/json", bytes.NewReader(body))
		if err != nil {
			log.Fatalf("check error: %v", err)
		}
		if resp.StatusCode != http.StatusOK {
			log.Fatalf("check failed: %s returned %d", baseURL, resp.StatusCode)
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		requests++
	}

	return time.Since(start), requests
}

func getStats(baseURL string) map[string]int64 {
	resp, err := http.Get(baseURL + "/stats")
	if err != nil {
		log.Printf("stats error: %v", err)
		return nil
	}
	defer resp.Body.Close()

	var s StatsResponse
	json.NewDecoder(resp.Body).Decode(&s)
	return s.Stats
}

func printResults(bloomDur, plainDur time.Duration, bloomReqs, plainReqs int, bloomStats, plainStats map[string]int64) {
	sep := "═══════════════════════════════════════════════════════════════"
	fmt.Println()
	fmt.Println(sep)
	fmt.Println("                     BENCHMARK RESULTS")
	fmt.Println(sep)
	fmt.Printf("%-28s %18s %18s\n", "Metric", "Bloom+Redis", "Plain Redis")
	fmt.Println("───────────────────────────────────────────────────────────────")

	bloomTotal := bloomStats["total_checks"]
	plainTotal := plainStats["total_checks"]

	fmt.Printf("%-28s %18d %18d\n", "Total IDs Checked", bloomTotal, plainTotal)
	fmt.Printf("%-28s %18d %18d\n", "Redis Calls", bloomStats["redis_checks"], plainStats["redis_checks"])

	if bloomSkipped, ok := bloomStats["bloom_skipped"]; ok && bloomTotal > 0 {
		fmt.Printf("%-28s %18d %18s\n", "Bloom Filter Skipped", bloomSkipped, "N/A")
		pct := float64(bloomSkipped) / float64(bloomTotal) * 100
		fmt.Printf("%-28s %17.1f%% %18s\n", "Redis Calls Saved", pct, "N/A")
	}
	if fp, ok := bloomStats["false_positives"]; ok && fp > 0 {
		fmt.Printf("%-28s %18d %18s\n", "False Positives", fp, "N/A")
	}

	fmt.Printf("%-28s %18d %18d\n", "HTTP Requests", bloomReqs, plainReqs)
	fmt.Printf("%-28s %18s %18s\n", "Total Duration", bloomDur.Round(time.Millisecond), plainDur.Round(time.Millisecond))

	if bloomDur > 0 && plainDur > 0 {
		bloomOps := float64(bloomTotal) / bloomDur.Seconds()
		plainOps := float64(plainTotal) / plainDur.Seconds()
		fmt.Printf("%-28s %16.0f/s %16.0f/s\n", "Throughput (checks/sec)", bloomOps, plainOps)
	}

	if bloomReqs > 0 && plainReqs > 0 {
		bloomAvg := bloomDur / time.Duration(bloomReqs)
		plainAvg := plainDur / time.Duration(plainReqs)
		fmt.Printf("%-28s %18s %18s\n", "Avg Latency/Request", bloomAvg.Round(time.Microsecond), plainAvg.Round(time.Microsecond))
	}

	fmt.Println(sep)

	if bloomDur > 0 {
		speedup := plainDur.Seconds() / bloomDur.Seconds()
		fmt.Printf("\n⚡ Bloom filter service is %.2fx faster\n", speedup)
	}
	if bloomSkipped, ok := bloomStats["bloom_skipped"]; ok && bloomTotal > 0 {
		fmt.Printf("💾 Bloom filter saved %d/%d (%.1f%%) Redis calls\n",
			bloomSkipped, bloomTotal,
			float64(bloomSkipped)/float64(bloomTotal)*100)
	}
	fmt.Println()
}
