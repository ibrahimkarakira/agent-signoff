// Copyright 2026 Ibrahim Karakira
// SPDX-License-Identifier: Apache-2.0

// Command signoff creates and verifies signed provenance for agent work.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/ibrahimkarakira/agent-signoff/internal/policy"
)

// version is overridden at release time with -ldflags "-X main.version=...".
var version = "dev"

const usage = "usage: signoff <command>\n\ncommands:\n  version              print the version\n  policy lint <file>   check that a signoff.yml policy file parses\n"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "version":
		fmt.Fprintf(stdout, "signoff %s\n", version)
		return 0
	case "policy":
		return runPolicy(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "signoff: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}

// runPolicy handles "signoff policy lint <file>". Exit codes: 0 valid,
// 1 policy file invalid, 2 usage error or unreadable file.
func runPolicy(args []string, stdout, stderr io.Writer) int {
	if len(args) != 2 || args[0] != "lint" {
		fmt.Fprint(stderr, "usage: signoff policy lint <file>\n")
		return 2
	}
	data, err := os.ReadFile(args[1])
	if err != nil {
		fmt.Fprintf(stderr, "signoff: %v\n", err)
		return 2
	}
	if _, err := policy.Parse(data); err != nil {
		fmt.Fprintf(stderr, "signoff: %s: %v\n", args[1], err)
		return 1
	}
	fmt.Fprintf(stdout, "policy ok: %s\n", args[1])
	return 0
}
