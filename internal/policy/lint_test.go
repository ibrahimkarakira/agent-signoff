// Copyright 2026 Ibrahim Karakira
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"errors"
	"testing"
)

func TestLintFixtures(t *testing.T) {
	cases := []struct {
		file     string
		rule     string
		severity Severity
	}{
		{"lint/tlog-off.yml", RuleTLogOff, Warning},
		{"lint/no-reviewers.yml", RuleNoReviewers, Warning},
		{"lint/author-may-approve.yml", RuleAuthorMayApprove, Warning},
		{"lint/signer-wildcard.yml", RuleSignerWildcard, Error},
		{"lint/no-agents.yml", RuleNoAgents, Error},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			p, err := load(t, c.file)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			got := Lint(p)
			if len(got) != 1 || got[0].Rule != c.rule || got[0].Severity != c.severity || got[0].Message == "" {
				t.Errorf("Lint = %+v, want exactly one %s %s", got, c.severity, c.rule)
			}
		})
	}
}

// The anchoring rule is enforced by the parser, so a policy that breaks it
// never reaches Lint; the error is marked so callers can name the rule.
func TestLintUnanchoredIsParseError(t *testing.T) {
	_, err := load(t, "lint/identity-unanchored.yml")
	if !errors.Is(err, ErrIdentityUnanchored) {
		t.Fatalf("Parse error = %v, want ErrIdentityUnanchored", err)
	}
}

func TestLintClean(t *testing.T) {
	p, err := load(t, "valid.yml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := Lint(p); len(got) != 0 {
		t.Errorf("Lint(valid.yml) = %+v, want no findings", got)
	}
}

func TestEndsInWildcard(t *testing.T) {
	cases := map[string]bool{
		`^https://github\.com/o/r/.*$`:                     true,
		`^https://github\.com/o/r/.+$`:                     true,
		`^https://github\.com/o/(?s:.*)$`:                  true,
		`^https://github\.com/o/(?:a|.*)$`:                 true,
		`^https://github\.com/o/r/w\.yml@refs/heads/main$`: false,
		`^https://github\.com/o/r/[a-z]*$`:                 false,
		`^.*$`:                                             true,
		`^(https://github\.com/o/.*)$`:                     true,
		`^(?:https://github\.com/o/(r/.+))$`:               true,
		`^(https://github\.com/o/r/w\.yml)$`:               false,
		// Same meaning, different spelling: all accept any suffix.
		`^p/.{0,}$`:    true,
		`^p/.{1,}$`:    true,
		`^p/[\s\S]*$`:  true,
		`^p/\S*$`:      true,
		`^p/[^/]+$`:    true,
		`^p/.*()$`:     true,
		`^p/.*x?$`:     true,
		`^p/.*.?$`:     true,
		`^p/.*(?:)$`:   true,
		`^p/.*\b$`:     true,
		`^p/.*[a-z]*$`: true,
		`^p/.*(?:a|)$`: true,
		// Bounded repeats of "any" still accept a suffix the signer chooses.
		`^https://github\.com/example-org/.{0,500}$`: true,
		`^p/.{1,1000}$`:     true,
		`^p/[\s\S]{0,100}$`: true,
		`^p/(?:.{0,50})$`:   true,
		`^p/(.{0,50})x?$`:   true,
		`^p/.{0,3}$`:        true,
		`^p/.{2}$`:          true,
		`^p/(?:.{0,9}){3}$`: true,
		`^p/(?:.?){500}$`:   true,
		`^p/(.){0,50}$`:     true,
		// One more any-character after the wildcard still leaves the suffix free.
		`^p/.*.$`:    true,
		`^p/.*[^/]$`: true,
		`^p/.+\S$`:   true,
		`^p/..$`:     true, // same as .{2}
		`^p/.?.?$`:   true, // same as .{0,2}
		`^p/.$`:      false,
		`^p/x.$`:     false,
		// A repeat whose operand can consume an any-character loops on it.
		`^https://github\.com/org/(?:..)+$`:   true,
		`^https://github\.com/org/(?:.|..)*$`: true,
		`^https://github\.com/org/(?:..)*.?$`: true,
		`^https://github\.com/org/(?:.x?)*$`:  true,
		`^p/(?:a|.)*$`:                        true,
		`^p/(?:ab)*$`:                         false,
		`^p/(?:\w\w)+$`:                       false,
		`^p/.?$`:                              false, // at most one character
		`^p/.{0,1}$`:                          false,
		`^p/\w{0,500}$`:                       false, // narrow class
		`^p/\w*$`:                             false, // narrow class
		`^p/.*x$`:                             false, // a required literal follows
		`^p/(?:.*)?x$`:                        false,
		`^p/[a-z]*x?$`:                        false,
		// Known limit, documented: a wildcard in the middle is not flagged.
		`^https://github\.com/org/.*/\.github/workflows/x\.yml@refs/heads/main$`: false,
	}
	for pattern, want := range cases {
		if got := endsInWildcard(pattern); got != want {
			t.Errorf("endsInWildcard(%q) = %v, want %v", pattern, got, want)
		}
	}
}
