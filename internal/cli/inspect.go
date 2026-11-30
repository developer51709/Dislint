package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/dislint/dislint/internal/config"
	"github.com/dislint/dislint/internal/emulator"
	"github.com/dislint/dislint/internal/world"
)

// configShimRoot returns a temp directory for doctor's shim dry-run.
func configShimRoot() (string, error) {
	return os.MkdirTemp("", "dislint-doctor-")
}

func cmdInspect(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: disclint inspect <world|gateway> [args]")
		return 2
	}

	switch args[0] {
	case "world":
		return inspectWorld(args[1:], stdout, stderr)
	case "gateway":
		return inspectGateway(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "dislint: unknown inspect target %q\n", args[0])
		return 2
	}
}

func inspectWorld(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("inspect world", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", "", "path to disclint.toml")
	fixture := fs.String("fixture", "", "path to a fixture JSON file")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	path := *fixture
	if path == "" {
		if *cfgPath == "" {
			found, err := config.Find(".")
			if err != nil {
				fmt.Fprintf(stderr, "dislint: %v\n", err)
				return 2
			}
			*cfgPath = found
		}
		cfg, err := config.Load(*cfgPath)
		if err != nil {
			fmt.Fprintf(stderr, "dislint: %v\n", err)
			return 2
		}
		path = cfg.FixturePath()
	}
	if !filepath.IsAbs(path) {
		abs, err := filepath.Abs(path)
		if err == nil {
			path = abs
		}
	}

	w, err := world.LoadFixture(path)
	if err != nil {
		fmt.Fprintf(stderr, "dislint: %v\n", err)
		return 3
	}

	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(w.Snapshot()); err != nil {
		fmt.Fprintf(stderr, "dislint: %v\n", err)
		return 3
	}
	return 0
}

func inspectGateway(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: disclint inspect gateway <trace.json>")
		return 2
	}

	data, err := os.ReadFile(args[0])
	if err != nil {
		fmt.Fprintf(stderr, "dislint: %v\n", err)
		return 3
	}

	var trace emulator.TraceSnapshot
	if err := json.Unmarshal(data, &trace); err != nil {
		fmt.Fprintf(stderr, "dislint: parse trace: %v\n", err)
		return 2
	}

	fmt.Fprintf(stdout, "trace started %s · %d frames · %d REST calls\n\n",
		trace.Started.Format("15:04:05.000"), len(trace.Frames), len(trace.Calls))

	for _, f := range trace.Frames {
		dir := "<<"
		if f.Direction == "out" {
			dir = ">>"
		}
		label := fmt.Sprintf("op=%-2d", f.Op)
		if f.Type != "" {
			label += " " + f.Type
		}
		fmt.Fprintf(stdout, "  %s  %-28s %s\n", dir, label, f.At.Format("15:04:05.000"))
	}

	if len(trace.Calls) > 0 {
		fmt.Fprintln(stdout, "\nREST calls:")
		for _, c := range trace.Calls {
			fmt.Fprintf(stdout, "  %-6s %-52s → %d (%dms)\n", c.Method, c.Path, c.Status, c.DurationMS)
		}
	}
	return 0
}
