// Package adapter launches a bot process and, where the language allows it,
// redirects its Discord library at the local emulator before user code runs.
//
// Three tiers are supported and reported honestly:
//
//	L0 generic  - environment variables only; the bot opts in itself
//	L1 patched  - a language shim redirects the library automatically
//	L2 SDK      - (M3) a native client that drives the same live session
package adapter

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

//go:embed shims/sitecustomize.py
var pythonShim string

//go:embed shims/register.cjs
var nodeShim string

type Kind string

const (
	Python  Kind = "python"
	Node    Kind = "node"
	Generic Kind = "generic"
)

type Spec struct {
	Kind    Kind
	Entry   []string
	Workdir string
}

// Env is the documented environment contract. APIBase is version-agnostic
// (the library appends its own /v10), because @discordjs/rest's `api` option
// must not include the version while discord.py's Route.BASE must.
type Env struct {
	APIBase     string
	EmulatorURL string
	GatewayURL  string
	RunID       string
	Clock       string
}

// Launch is everything needed to start the bot process.
type Launch struct {
	Argv    []string
	Env     []string
	ShimDir string
	// Tier reports "L0" or "L1" so the reporter can be honest about how the
	// bot was redirected.
	Tier string
}

// Prepare writes the shim files for the adapter and builds the argv/env to run.
func Prepare(spec Spec, env Env, shimRoot string) (*Launch, error) {
	kind := spec.Kind
	if kind == "" {
		kind = Generic
	}
	if len(spec.Entry) == 0 {
		return nil, fmt.Errorf("adapter %q: empty entry command", kind)
	}

	shimDir := filepath.Join(shimRoot, string(kind))
	if err := os.MkdirAll(shimDir, 0o755); err != nil {
		return nil, fmt.Errorf("create shim dir: %w", err)
	}

	base := []string{
		"DISLINT_API_BASE=" + strings.TrimSuffix(env.APIBase, "/"),
		"DISLINT_API_VERSION=10",
		"DISLINT_EMULATOR_URL=" + strings.TrimSuffix(env.EmulatorURL, "/"),
		"DISLINT_GATEWAY_URL=" + env.GatewayURL,
		"DISLINT_RUN_ID=" + env.RunID,
		"DISLINT_CLOCK=" + env.Clock,
	}

	switch kind {
	case Python:
		path := filepath.Join(shimDir, "sitecustomize.py")
		if err := os.WriteFile(path, []byte(pythonShim), 0o644); err != nil {
			return nil, fmt.Errorf("write python shim: %w", err)
		}
		base = append(base,
			"PYTHONPATH="+prependPath(shimDir, os.Getenv("PYTHONPATH")),
			"PYTHONUNBUFFERED=1",
		)
		return &Launch{Argv: spec.Entry, Env: base, ShimDir: shimDir, Tier: "L1"}, nil

	case Node:
		path := filepath.Join(shimDir, "register.cjs")
		if err := os.WriteFile(path, []byte(nodeShim), 0o644); err != nil {
			return nil, fmt.Errorf("write node shim: %w", err)
		}
		argv := append([]string{}, spec.Entry...)
		argv = append([]string{argv[0], "--require", path}, argv[1:]...)
		base = append(base, "NODE_NO_WARNINGS=1")
		return &Launch{Argv: argv, Env: base, ShimDir: shimDir, Tier: "L1"}, nil

	case Generic:
		return &Launch{Argv: spec.Entry, Env: base, ShimDir: shimDir, Tier: "L0"}, nil

	}
	return nil, fmt.Errorf("unknown adapter %q (want python, node or generic)", kind)
}

func prependPath(dir, existing string) string {
	if existing == "" {
		return dir
	}
	return dir + string(os.PathListSeparator) + existing
}
