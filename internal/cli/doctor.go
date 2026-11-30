package cli

import (
	"flag"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"

	"github.com/dislint/dislint/internal/adapter"
	"github.com/dislint/dislint/internal/config"
	"github.com/dislint/dislint/internal/emulator"
	"github.com/dislint/dislint/internal/world"
)

type check struct {
	name   string
	ok     bool
	detail string
}

func cmdDoctor(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", "", "path to disclint.toml")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	fmt.Fprintf(stdout, "dislint %s doctor\n\n", Version)

	var checks []check
	fail := func(name, detail string) {
		checks = append(checks, check{name: name, detail: detail})
	}

	path := *cfgPath
	if path == "" {
		found, err := config.Find(".")
		if err != nil {
			fail("config", err.Error())
			printChecks(stdout, checks)
			return 3
		}
		path = found
	}

	cfg, err := config.Load(path)
	if err != nil {
		fail("config", err.Error())
		printChecks(stdout, checks)
		return 3
	}
	checks = append(checks, check{name: "config", ok: true, detail: cfg.Path})

	resolved, err := resolveEntry(cfg)
	if err != nil {
		fail("entry", err.Error())
	} else {
		checks = append(checks, check{name: "entry", ok: true, detail: resolved})
	}

	w, err := world.LoadFixture(cfg.FixturePath())
	if err != nil {
		fail("fixture", err.Error())
	} else {
		members := 0
		channels := 0
		for _, g := range w.Guilds {
			members += len(g.Members)
			channels += len(g.Channels)
		}
		checks = append(checks, check{
			name:   "fixture",
			ok:     true,
			detail: fmt.Sprintf("%s (%d guilds, %d channels, %d members)", cfg.World.Fixture, len(w.Guilds), channels, members),
		})
	}

	suites, err := config.LoadSuites(cfg.Dir, cfg.Tests.Paths)
	if err != nil {
		fail("suites", err.Error())
	} else {
		tests := 0
		for _, s := range suites {
			tests += len(s.Tests)
		}
		checks = append(checks, check{name: "suites", ok: true, detail: fmt.Sprintf("%d suites, %d tests", len(suites), tests)})
	}

	shimRoot, err := configShimRoot()
	if err != nil {
		fail("adapter", err.Error())
	} else {
		launch, err := adapter.Prepare(adapter.Spec{
			Kind:  adapter.Kind(cfg.Project.Adapter),
			Entry: cfg.Project.Entry,
		}, adapter.Env{
			APIBase:     "http://127.0.0.1:1/api",
			EmulatorURL: "http://127.0.0.1:1",
			GatewayURL:  "ws://127.0.0.1:1/gateway",
			RunID:       "doctor",
			Clock:       "virtual",
		}, shimRoot)
		if err != nil {
			fail("adapter", err.Error())
		} else {
			checks = append(checks, check{
				name:   "adapter",
				ok:     true,
				detail: fmt.Sprintf("%s (%s), shim at %s", cfg.Project.Adapter, launch.Tier, launch.ShimDir),
			})
		}
	}

	if w != nil {
		emu := emulator.New(w, emulator.Options{Port: 0, Clock: "virtual"})
		if err := emu.Start(); err != nil {
			fail("emulator", err.Error())
		} else {
			checks = append(checks, check{name: "emulator", ok: true, detail: "bound " + emu.Addr()})
			_ = emu.Close()
		}
	}

	printChecks(stdout, checks)
	for _, c := range checks {
		if !c.ok {
			return 3
		}
	}
	return 0
}

func printChecks(w io.Writer, checks []check) {
	for _, c := range checks {
		status := "ok  "
		if !c.ok {
			status = "FAIL"
		}
		fmt.Fprintf(w, "  [%s] %-10s %s\n", status, c.name, c.detail)
	}
	fmt.Fprintln(w)
}

func resolveEntry(cfg *config.Config) (string, error) {
	if len(cfg.Project.Entry) == 0 {
		return "", fmt.Errorf("no entry command configured")
	}
	first := cfg.Project.Entry[0]
	if filepath.IsAbs(first) || len(first) > 0 && (first[0] == '.' || first[0] == '/') {
		p := cfg.Resolve(first)
		if !fileExists(p) {
			return "", fmt.Errorf("%s does not exist (run the project's install step first)", p)
		}
		return p, nil
	}
	found, err := exec.LookPath(first)
	if err != nil {
		return "", fmt.Errorf("%q not found on PATH: %w", first, err)
	}
	return found, nil
}
