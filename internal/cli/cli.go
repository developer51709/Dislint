// Package cli implements Dislint's command surface and its contracted exit
// codes:
//
//	0 pass   1 test failure   2 usage/config error
//	3 environment/adapter error   4 policy violation (reserved)
package cli

import (
	"fmt"
	"io"
)

const Version = "0.1.0-m0"

// Run dispatches a command and returns the process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stdout)
		return 0
	}
	switch args[0] {
	case "run":
		return cmdRun(args[1:], stdout, stderr)
	case "init":
		return cmdInit(args[1:], stdout, stderr)
	case "doctor":
		return cmdDoctor(args[1:], stdout, stderr)
	case "inspect":
		return cmdInspect(args[1:], stdout, stderr)
	case "version", "--version", "-v":
		fmt.Fprintf(stdout, "dislint %s\n", Version)
		return 0
	case "help", "--help", "-h":
		usage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "dislint: unknown command %q\n\n", args[0])
		usage(stderr)
		return 2
	}
}

func usage(w io.Writer) {
	fmt.Fprint(w, `dislint — local Discord emulator and test runner for bot projects

Usage:
  disclint run [flags]            run the suites configured in disclint.toml
  disclint init [flags]           scaffold disclint.toml, a fixture and a sample suite
  disclint doctor [flags]         check runtimes, fixture, suites and port binding
  disclint inspect world          print the emulated world for a fixture
  disclint inspect gateway FILE   print the gateway frames from a trace file
  disclint version                print the version

Run flags:
  --config PATH      path to disclint.toml (default: nearest parent)
  --filter QUERY     only run matching suites/tests (kind=gateway, or a substring)
  --trace PATH       write a JSON trace of every call and frame
  --format FORMAT    pretty or json
  --timeout DURATION overall run timeout (default 2m)
  --verbose          stream adapter progress

Exit codes:
  0 pass   1 test failure   2 usage/config error
  3 environment/adapter error   4 policy violation (reserved)

Environment contract for adapters:
  DISLINT_API_BASE     REST base without version, e.g. http://127.0.0.1:PORT/api
  DISLINT_GATEWAY_URL  gateway URL, also served from GET /api/v10/gateway/bot
  DISCORD_TOKEN        the fixture bot token, so a bot can log in unchanged
`)
}
