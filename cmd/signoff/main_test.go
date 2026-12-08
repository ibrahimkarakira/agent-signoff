// Copyright 2026 Ibrahim Karakira
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	cases := []struct {
		name     string
		args     []string
		wantCode int
		wantOut  string
		wantErr  bool
	}{
		{"version", []string{"version"}, 0, "signoff dev\n", false},
		{"no args", nil, 2, "", true},
		{"unknown", []string{"bogus"}, 2, "", true},
		{"policy no subcommand", []string{"policy"}, 2, "", true},
		{"policy lint no file", []string{"policy", "lint"}, 2, "", true},
		{"policy lint two files", []string{"policy", "lint", "a.yml", "b.yml"}, 2, "", true},
		{"policy lint missing file", []string{"policy", "lint", "../../testdata/policy/absent.yml"}, 2, "", true},
		{"policy lint valid", []string{"policy", "lint", "../../testdata/policy/valid.yml"}, 0, "policy ok: ../../testdata/policy/valid.yml\n", false},
		{"policy lint invalid", []string{"policy", "lint", "../../testdata/policy/unknown-key.yml"}, 1, "", true},
		{"policy lint strict clean", []string{"policy", "lint", "--strict", "../../testdata/policy/valid.yml"}, 0, "policy ok: ../../testdata/policy/valid.yml\n", false},
		{"policy lint bad flag", []string{"policy", "lint", "--strct", "../../testdata/policy/valid.yml"}, 2, "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := run(c.args, &out, &errOut)
			if code != c.wantCode {
				t.Errorf("exit code = %d, want %d", code, c.wantCode)
			}
			if out.String() != c.wantOut {
				t.Errorf("stdout = %q, want %q", out.String(), c.wantOut)
			}
			if (errOut.Len() > 0) != c.wantErr {
				t.Errorf("stderr = %q, want non-empty: %v", errOut.String(), c.wantErr)
			}
		})
	}
}

// Each lint fixture names exactly its rule; warnings exit 0 unless --strict.
func TestPolicyLintRules(t *testing.T) {
	cases := []struct {
		fixture    string
		line       string // the one finding line, after "<file>: "
		code       int
		strictCode int
	}{
		{"tlog-off", "warning tlog-off: ", 0, 1},
		{"no-reviewers", "warning no-reviewers: ", 0, 1},
		{"author-may-approve", "warning author-may-approve: ", 0, 1},
		{"signer-wildcard", "error signer-wildcard: ", 1, 1},
		{"no-agents", "error no-agents: ", 1, 1},
		{"identity-unanchored", "error identity-unanchored: ", 1, 1},
	}
	for _, c := range cases {
		file := "../../testdata/policy/lint/" + c.fixture + ".yml"
		for _, strict := range []bool{false, true} {
			args := []string{"policy", "lint", file}
			want := c.code
			if strict {
				args = []string{"policy", "lint", "--strict", file}
				want = c.strictCode
			}
			var out, errOut bytes.Buffer
			code := run(args, &out, &errOut)
			if code != want {
				t.Errorf("%v: exit code = %d, want %d", args, code, want)
			}
			lines := strings.Split(strings.TrimSpace(out.String()+errOut.String()), "\n")
			if len(lines) != 1 || !strings.HasPrefix(lines[0], file+": "+c.line) {
				t.Errorf("%v: output = %q, want one line starting %q", args, lines, file+": "+c.line)
			}
		}
	}
}
