// Copyright 2026 Ibrahim Karakira
// SPDX-License-Identifier: Apache-2.0

// Command signoff creates and verifies signed provenance for agent work.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/ibrahimkarakira/agent-signoff/internal/policy"
)

// version is overridden at release time with -ldflags "-X main.version=...".
var version = "dev"

const usage = "usage: signoff <command>\n\ncommands:\n  version              print the version\n  policy lint [--strict] <file>\n                       check a signoff.yml policy file for errors and weak settings\n"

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

// runPolicy handles "signoff policy lint [--strict] <file>". Exit codes:
// 0 valid (warnings allowed unless --strict), 1 invalid, an error finding,
// or a warning with --strict, 2 usage error or unreadable file.
func runPolicy(args []string, stdout, stderr io.Writer) int {
	strict := len(args) == 3 && args[1] == "--strict"
	if strict {
		args = []string{args[0], args[2]}
	}
	if len(args) != 2 || args[0] != "lint" {
		fmt.Fprint(stderr, "usage: signoff policy lint [--strict] <file>\n")
		return 2
	}
	file := args[1]
	data, err := os.ReadFile(file)
	if err != nil {
		fmt.Fprintf(stderr, "signoff: %v\n", err)
		return 2
	}
	p, err := policy.Parse(data)
	if err != nil {
		rule := "parse"
		if errors.Is(err, policy.ErrIdentityUnanchored) {
			rule = policy.RuleIdentityUnanchored
		}
		fmt.Fprintf(stderr, "%s: %s %s: %v\n", file, policy.Error, rule, err)
		return 1
	}
	findings := policy.Lint(p)
	code := 0
	for _, f := range findings {
		fmt.Fprintf(stdout, "%s: %s %s: %s\n", file, f.Severity, f.Rule, f.Message)
		if f.Severity == policy.Error || strict {
			code = 1
		}
	}
	if len(findings) == 0 {
		fmt.Fprintf(stdout, "policy ok: %s\n", file)
	}
	return code
}
