// Copyright 2026 Ibrahim Karakira
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func load(t *testing.T, name string) (*Policy, error) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "policy", name))
	if err != nil {
		t.Fatal(err)
	}
	return Parse(data)
}

func TestParseValid(t *testing.T) {
	p, err := load(t, "valid.yml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if p.Version == nil || *p.Version != 1 {
		t.Errorf("Version = %v, want 1", p.Version)
	}
	if len(p.Signers) != 2 || p.Signers[0].Keyless == nil || p.Signers[1].Key != "keys/team.pub" {
		t.Errorf("Signers = %+v", p.Signers)
	}
	if got := p.Signers[0].Keyless.Issuer; got != "https://token.actions.githubusercontent.com" {
		t.Errorf("Keyless.Issuer = %q", got)
	}
	if len(p.Agents.Allow) != 2 || p.Agents.Allow[1].Name != "codex" {
		t.Errorf("Agents.Allow = %+v", p.Agents.Allow)
	}
	if q := p.Require; q.Attestation != "every-agent-commit" || q.PolicyDigest == nil || !*q.PolicyDigest || q.TLog == nil || !*q.TLog {
		t.Errorf("Require = %+v", q)
	}
	r := p.Reviewers
	if len(r.Required) != 2 || r.MinApprovals != 1 || r.AuthorMayNotApprove == nil || !*r.AuthorMayNotApprove {
		t.Errorf("Reviewers = %+v", r)
	}
}

func TestParseRejects(t *testing.T) {
	cases := []struct {
		file string
		want []string // substrings the error must contain
	}{
		{"unknown-key.yml", []string{"line 4", "tlogs"}},
		{"missing-version.yml", []string{"version"}},
		{"zero-approvals.yml", []string{"min_approvals"}},
		{"duplicate-reviewer.yml", []string{"priya-example", "twice"}},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			_, err := load(t, c.file)
			if err == nil {
				t.Fatal("Parse succeeded, want error")
			}
			for _, w := range c.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not contain %q", err, w)
				}
			}
		})
	}
}

const okRequire = "require:\n  attestation: every-agent-commit\n  policy_digest: true\n  tlog: false\n"

func TestParseAcceptsMinimal(t *testing.T) {
	doc := "version: 1\nsigners:\n  - key: k.pub\n  - keyless: {issuer: i, identity_regexp: '^(?:a|b)$'}\n" + okRequire
	p, err := Parse([]byte(doc))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if p.Require.TLog == nil || *p.Require.TLog {
		t.Errorf("TLog = %v, want explicit false", p.Require.TLog)
	}
}

func TestParseTrimsReviewers(t *testing.T) {
	doc := "version: 1\nreviewers:\n  required: [' alice ', bob]\n  min_approvals: 1\n  author_may_not_approve: false\n" + okRequire
	p, err := Parse([]byte(doc))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if r := p.Reviewers; r.Required[0] != "alice" || r.AuthorMayNotApprove == nil || *r.AuthorMayNotApprove {
		t.Errorf("Reviewers = %+v, want trimmed alice and explicit false", r)
	}
}

func TestParseRejectsInline(t *testing.T) {
	keyless := func(re string) string {
		return "version: 1\nsigners:\n  - keyless: {issuer: i, identity_regexp: '" + re + "'}\n" + okRequire
	}
	cases := map[string]struct{ doc, want string }{
		"empty":          {"", "empty"},
		"duplicate key":  {"version: 1\nversion: 1\n", "already defined"},
		"second doc":     {"version: 1\n---\nversion: 1\n", "exactly one YAML document"},
		"wrong version":  {"version: 2\n", "unsupported version 2"},
		"negative min":   {"version: 1\nreviewers:\n  min_approvals: -1\n", "negative"},
		"min over list":  {"version: 1\nreviewers:\n  required: [a]\n  min_approvals: 5\n", "exceeds"},
		"min no list":    {"version: 1\nreviewers:\n  min_approvals: 1\n", "exceeds"},
		"wrong type":     {"version: one\n", "line 1"},
		"top-level list": {"- version: 1\n", "line 1"},
		"empty signer":   {"version: 1\nsigners:\n  - {}\n" + okRequire, "signers[0]: set exactly one of keyless or key"},
		"both set":       {"version: 1\nsigners:\n  - key: k.pub\n    keyless: {issuer: i, identity_regexp: '^a$'}\n" + okRequire, "signers[0]: set exactly one"},
		"empty key":      {"version: 1\nsigners:\n  - key: ''\n" + okRequire, "signers[0]: set exactly one"},
		"empty keyless":  {"version: 1\nsigners:\n  - key: k.pub\n  - keyless: {}\n" + okRequire, "signers[1].keyless.issuer is required"},
		"no regexp":      {"version: 1\nsigners:\n  - keyless: {issuer: i}\n" + okRequire, "signers[0].keyless.identity_regexp is required"},
		"bad regexp":     {keyless("^([$"), "signers[0].keyless.identity_regexp"},
		"unanchored":     {keyless("example-org"), "anchored"},
		"no end anchor":  {keyless("^https://x"), "anchored"},
		"alternation":    {keyless("^a|b$"), "anchored"},
		"escaped dollar": {keyless(`^a\$`), "anchored"},
		"multiline flag": {keyless("(?m)^a$"), "anchored"},
		"no require":     {"version: 1\n", "require.attestation is required"},
		"typo value":     {"version: 1\nrequire:\n  attestation: evry-agent-commit\n  policy_digest: true\n  tlog: true\n", "unknown require.attestation"},
		"no digest":      {"version: 1\nrequire:\n  attestation: every-agent-commit\n  tlog: true\n", "require.policy_digest is required"},
		"no tlog":        {"version: 1\nrequire:\n  attestation: every-agent-commit\n  policy_digest: true\n", "require.tlog is required"},
		"blank key":      {"version: 1\nsigners:\n  - key: '   '\n" + okRequire, "signers[0]: set exactly one"},
		"version zero":   {"version: 0\n", "unsupported version 0"},
		"dup reviewer":   {"version: 1\nreviewers:\n  required: [a, a]\n  min_approvals: 2\n" + okRequire, `reviewers.required lists "a" twice`},
		"case dup":       {"version: 1\nreviewers:\n  required: [A, a]\n  min_approvals: 2\n  author_may_not_approve: true\n" + okRequire, `reviewers.required lists "a" twice`},
		"no author rule": {"version: 1\nreviewers:\n  required: [alice, bob]\n  min_approvals: 1\n" + okRequire, "reviewers.author_may_not_approve is required"},
		"blank reviewer": {"version: 1\nreviewers:\n  required: [' ']\n  min_approvals: 1\n" + okRequire, "reviewers.required[0] is empty"},
		"agent no name":  {"version: 1\nagents:\n  allow: [{}]\n" + okRequire, "agents.allow[0].name is empty"},
		"blank agent":    {"version: 1\nagents:\n  allow: [{name: '  '}]\n" + okRequire, "agents.allow[0].name is empty"},
		"dup agent":      {"version: 1\nagents:\n  allow: [{name: codex}, {name: ' codex'}]\n" + okRequire, `agents.allow lists "codex" twice`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Parse([]byte(c.doc))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("Parse(%q) error = %v, want one containing %q", c.doc, err, c.want)
			}
		})
	}
}
