package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/dislint/dislint/internal/config"
	"github.com/dislint/dislint/internal/engine"
	"github.com/dislint/dislint/internal/report"
)

func cmdRun(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", "", "path to disclint.toml")
	filter := fs.String("filter", "", "only run matching suites/tests (kind=gateway, or a substring)")
	tracePath := fs.String("trace", "", "write a JSON trace of the session to this file")
	timeout := fs.Duration("timeout", 2*time.Minute, "overall run timeout")
	format := fs.String("format", "", "override [report].format (pretty or json)")
	verbose := fs.Bool("verbose", false, "stream adapter progress")

	if err := fs.Parse(args); err != nil {
		return 2
	}

	path := *cfgPath
	if path == "" {
		found, err := config.Find(".")
		if err != nil {
			fmt.Fprintf(stderr, "dislint: %v\n", err)
			return 2
		}
		path = found
	}

	cfg, err := config.Load(path)
	if err != nil {
		fmt.Fprintf(stderr, "dislint: %v\n", err)
		return 2
	}
	suites, err := config.LoadSuites(cfg.Dir, cfg.Tests.Paths)
	if err != nil {
		fmt.Fprintf(stderr, "dislint: %v\n", err)
		return 2
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	res, err := engine.Run(ctx, engine.Options{
		Config:  cfg,
		Suites:  suites,
		Filter:  *filter,
		Output:  stdout,
		Verbose: *verbose,
	})
	if err != nil {
		fmt.Fprintf(stderr, "dislint: %v\n", err)
		return 3
	}

	if *tracePath != "" {
		data, err := json.MarshalIndent(res.Trace, "", "  ")
		if err != nil {
			fmt.Fprintf(stderr, "dislint: encode trace: %v\n", err)
			return 3
		}
		if err := os.WriteFile(*tracePath, append(data, '\n'), 0o644); err != nil {
			fmt.Fprintf(stderr, "dislint: write trace: %v\n", err)
			return 3
		}
	}

	asJSON := *format == "json" || (*format == "" && cfg.HasFormat("json") && !cfg.HasFormat("pretty"))
	if asJSON {
		if err := report.JSON(stdout, Version, res); err != nil {
			fmt.Fprintf(stderr, "dislint: write report: %v\n", err)
			return 3
		}
	} else {
		report.Pretty(stdout, res)
	}

	passed, failed := res.Counts()
	if passed == 0 && failed == 0 {
		fmt.Fprintln(stderr, "dislint: no tests matched")
		return 1
	}
	if failed > 0 {
		return 1
	}
	return 0
}
