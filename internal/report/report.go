// Package report renders run results. Reporters are deliberately boring: the
// interesting information is the failure evidence the engine attaches.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/dislint/dislint/internal/engine"
)

// Pretty writes a human-readable summary.
func Pretty(w io.Writer, r *engine.Result) {
	fmt.Fprintf(w, "\nDislint · adapter %s (%s) · %s\n", r.Adapter, r.Tier, r.Emulator)
	fmt.Fprintf(w, "startup %dms\n\n", r.StartupMS)

	for _, suite := range r.Suites {
		for _, test := range suite.Tests {
			status := "PASS"
			if !test.Passed {
				status = "FAIL"
			}
			label := suite.Name + " › " + test.Name
			fmt.Fprintf(w, "  %-62s %-4s %5dms\n", truncate(label, 62), status, test.DurationMS)
			if !test.Passed {
				for _, failure := range test.Failures {
					for _, line := range strings.Split(failure, "\n") {
						fmt.Fprintf(w, "        %s\n", line)
					}
				}
			}
		}
	}

	passed, failed := r.Counts()
	fmt.Fprintf(w, "\n  %d passed, %d failed  in %.2fs\n\n", passed, failed, float64(r.DurationMS)/1000)
	if failed > 0 {
		fmt.Fprintln(w, "  Re-run with --trace trace.json to inspect every frame the emulator saw.")
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	if n <= 1 {
		return s[:n]
	}
	return s[:n-1] + "…"
}

type jsonReport struct {
	Version    string      `json:"version"`
	Adapter    string      `json:"adapter"`
	Tier       string      `json:"tier"`
	Emulator   string      `json:"emulator"`
	DurationMS int64       `json:"duration_ms"`
	Suites     []jsonSuite `json:"suites"`
	Summary    jsonSummary `json:"summary"`
}

type jsonSuite struct {
	Name  string              `json:"name"`
	Tests []engine.TestResult `json:"tests"`
}

type jsonSummary struct {
	Passed int `json:"passed"`
	Failed int `json:"failed"`
}

// JSON writes a machine-readable report suitable for CI.
func JSON(w io.Writer, version string, r *engine.Result) error {
	passed, failed := r.Counts()
	out := jsonReport{
		Version:    version,
		Adapter:    r.Adapter,
		Tier:       r.Tier,
		Emulator:   r.Emulator,
		DurationMS: r.DurationMS,
		Summary:    jsonSummary{Passed: passed, Failed: failed},
	}
	for _, s := range r.Suites {
		out.Suites = append(out.Suites, jsonSuite{Name: s.Name, Tests: s.Tests})
	}

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
