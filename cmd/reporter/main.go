// Reporter reads `go test -json` output from stdin and writes a structured
// JSON report to the specified output file.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// TestEvent mirrors the JSON structure emitted by `go test -json`.
type TestEvent struct {
	Time    time.Time `json:"Time"`
	Action  string    `json:"Action"`
	Package string    `json:"Package"`
	Test    string    `json:"Test"`
	Elapsed float64   `json:"Elapsed"`
	Output  string    `json:"Output"`
}

type TestResult struct {
	Name    string  `json:"name"`
	Package string  `json:"package"`
	Status  string  `json:"status"`
	Elapsed float64 `json:"elapsed_sec"`
}

type PackageSummary struct {
	Package string  `json:"package"`
	Status  string  `json:"status"`
	Elapsed float64 `json:"elapsed_sec"`
}

type Report struct {
	Timestamp string           `json:"timestamp"`
	GoVersion string           `json:"go_version,omitempty"`
	Summary   Summary          `json:"summary"`
	Packages  []PackageSummary `json:"packages"`
	Tests     []TestResult     `json:"tests"`
}

type Summary struct {
	Total  int     `json:"total"`
	Passed int     `json:"passed"`
	Failed int     `json:"failed"`
	Skipped int    `json:"skipped"`
	Elapsed float64 `json:"elapsed_sec"`
}

func main() {
	output := flag.String("output", "test-results/report.json", "output file path")
	flag.Parse()

	var events []TestEvent
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		line := scanner.Bytes()
		// Also print to stdout so the user sees live output.
		fmt.Println(string(line))

		var ev TestEvent
		if json.Unmarshal(line, &ev) == nil {
			events = append(events, ev)
		}
	}

	report := buildReport(events)

	if err := os.MkdirAll(filepath.Dir(*output), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "mkdir: %v\n", err)
		os.Exit(1)
	}

	f, err := os.Create(*output)
	if err != nil {
		fmt.Fprintf(os.Stderr, "create: %v\n", err)
		os.Exit(1)
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	enc.Encode(report)

	printSummary(report)

	if report.Summary.Failed > 0 {
		os.Exit(1)
	}
}

func buildReport(events []TestEvent) Report {
	tests := make(map[string]*TestResult)
	pkgs := make(map[string]*PackageSummary)

	for _, ev := range events {
		// Package-level events (no Test field).
		if ev.Test == "" {
			switch ev.Action {
			case "pass", "fail", "skip":
				pkgs[ev.Package] = &PackageSummary{
					Package: ev.Package,
					Status:  ev.Action,
					Elapsed: ev.Elapsed,
				}
			}
			continue
		}

		key := ev.Package + "/" + ev.Test
		switch ev.Action {
		case "run":
			tests[key] = &TestResult{
				Name:    ev.Test,
				Package: ev.Package,
			}
		case "pass", "fail", "skip":
			if t, ok := tests[key]; ok {
				t.Status = ev.Action
				t.Elapsed = ev.Elapsed
			}
		}
	}

	var report Report
	report.Timestamp = time.Now().UTC().Format(time.RFC3339)

	for _, t := range tests {
		report.Tests = append(report.Tests, *t)
		switch t.Status {
		case "pass":
			report.Summary.Passed++
		case "fail":
			report.Summary.Failed++
		case "skip":
			report.Summary.Skipped++
		}
		report.Summary.Total++
	}

	for _, p := range pkgs {
		report.Packages = append(report.Packages, *p)
		report.Summary.Elapsed += p.Elapsed
	}

	return report
}

func printSummary(r Report) {
	fmt.Println()
	fmt.Println("════════════════════════════════════")
	fmt.Println("          TEST REPORT SUMMARY")
	fmt.Println("════════════════════════════════════")
	fmt.Printf("  Total:   %d\n", r.Summary.Total)
	fmt.Printf("  Passed:  %d\n", r.Summary.Passed)
	fmt.Printf("  Failed:  %d\n", r.Summary.Failed)
	fmt.Printf("  Skipped: %d\n", r.Summary.Skipped)
	fmt.Printf("  Elapsed: %.2fs\n", r.Summary.Elapsed)
	fmt.Println("════════════════════════════════════")
}
