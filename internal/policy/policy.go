// Copyright 2026 Ibrahim Karakira
// SPDX-License-Identifier: Apache-2.0

// Package policy parses the signoff.yml policy file.
package policy

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"regexp/syntax"
	"strings"

	"go.yaml.in/yaml/v4"
)

// SupportedVersion is the only policy file version this build understands.
const SupportedVersion = 1

// Policy is the parsed form of signoff.yml. See docs/policy.md.
type Policy struct {
	Version   *int      `yaml:"version"` // pointer: an omitted key differs from version: 0
	Signers   []Signer  `yaml:"signers"`
	Agents    Agents    `yaml:"agents"`
	Require   Require   `yaml:"require"`
	Reviewers Reviewers `yaml:"reviewers"`
}

// Signer is one identity allowed to sign attestations: keyless or a local public key.
type Signer struct {
	Keyless *Keyless `yaml:"keyless"`
	Key     string   `yaml:"key"`
}

// Keyless pins a Sigstore keyless identity.
type Keyless struct {
	Issuer         string `yaml:"issuer"`
	IdentityRegexp string `yaml:"identity_regexp"`
}

// Agents lists the agents whose attestations are accepted.
type Agents struct {
	Allow []Agent `yaml:"allow"`
}

// Agent names one allowed agent.
type Agent struct {
	Name string `yaml:"name"`
}

// AttestationEveryAgentCommit is the only require.attestation value this build understands.
const AttestationEveryAgentCommit = "every-agent-commit"

// Require holds the attestation requirements. All three keys are mandatory;
// the booleans are pointers so that an omitted key is an error, not false.
type Require struct {
	Attestation  string `yaml:"attestation"`
	PolicyDigest *bool  `yaml:"policy_digest"`
	TLog         *bool  `yaml:"tlog"`
}

// Reviewers holds the human review requirements. AuthorMayNotApprove is a
// pointer so that, when reviewers are required, an omitted key is an error
// rather than the permissive false.
type Reviewers struct {
	Required            []string `yaml:"required"`
	MinApprovals        int      `yaml:"min_approvals"`
	AuthorMayNotApprove *bool    `yaml:"author_may_not_approve"`
}

// Parse decodes a policy strictly: unknown keys, duplicate keys and extra
// YAML documents are errors, then the structural rules are checked.
func Parse(data []byte) (*Policy, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var p Policy
	if err := dec.Decode(&p); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, errors.New("policy: file is empty")
		}
		return nil, fmt.Errorf("policy: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, errors.New("policy: file must hold exactly one YAML document")
	}
	if err := p.validate(); err != nil {
		return nil, err
	}
	return &p, nil
}

func (p *Policy) validate() error {
	switch {
	case p.Version == nil:
		return errors.New("policy: missing required key version")
	case *p.Version != SupportedVersion:
		return fmt.Errorf("policy: unsupported version %d (want %d)", *p.Version, SupportedVersion)
	}
	// GitHub logins are case-insensitive, so duplicates are found on the
	// lowercased login. The trimmed logins go into a new slice.
	seen := make(map[string]bool, len(p.Reviewers.Required))
	required := make([]string, 0, len(p.Reviewers.Required))
	for i, r := range p.Reviewers.Required {
		r = strings.TrimSpace(r)
		key := strings.ToLower(r)
		switch {
		case r == "":
			return fmt.Errorf("policy: reviewers.required[%d] is empty", i)
		case seen[key]:
			return fmt.Errorf("policy: reviewers.required lists %q twice (logins are case-insensitive)", r)
		}
		seen[key] = true
		required = append(required, r)
	}
	p.Reviewers.Required = required
	switch {
	case p.Reviewers.MinApprovals < 0:
		return errors.New("policy: reviewers.min_approvals must not be negative")
	case p.Reviewers.MinApprovals == 0 && len(p.Reviewers.Required) > 0:
		return errors.New("policy: reviewers.min_approvals is 0 but reviewers.required is not empty; set min_approvals to at least 1")
	case p.Reviewers.MinApprovals > len(p.Reviewers.Required):
		return fmt.Errorf("policy: reviewers.min_approvals (%d) exceeds the number of reviewers.required (%d); the policy could never pass",
			p.Reviewers.MinApprovals, len(p.Reviewers.Required))
	case len(p.Reviewers.Required) > 0 && p.Reviewers.AuthorMayNotApprove == nil:
		return errors.New("policy: reviewers.author_may_not_approve is required (true or false) when reviewers.required is not empty")
	}
	// An empty agent name would match an attestation with no agent field.
	agentSeen := make(map[string]bool, len(p.Agents.Allow))
	allow := make([]Agent, 0, len(p.Agents.Allow))
	for i, a := range p.Agents.Allow {
		name := strings.TrimSpace(a.Name)
		switch {
		case name == "":
			return fmt.Errorf("policy: agents.allow[%d].name is empty", i)
		case agentSeen[name]:
			return fmt.Errorf("policy: agents.allow lists %q twice", name)
		}
		agentSeen[name] = true
		allow = append(allow, Agent{Name: name})
	}
	p.Agents.Allow = allow
	for i, s := range p.Signers {
		if err := s.validate(); err != nil {
			return fmt.Errorf("policy: signers[%d]%w", i, err)
		}
	}
	return p.Require.validate()
}

// validate returns an error whose text continues "signers[i]".
func (s Signer) validate() error {
	if (s.Keyless != nil) == (strings.TrimSpace(s.Key) != "") {
		return errors.New(": set exactly one of keyless or key")
	}
	if s.Keyless == nil {
		return nil
	}
	switch {
	case s.Keyless.Issuer == "":
		return errors.New(".keyless.issuer is required")
	case s.Keyless.IdentityRegexp == "":
		return errors.New(".keyless.identity_regexp is required")
	}
	if _, err := regexp.Compile(s.Keyless.IdentityRegexp); err != nil {
		return fmt.Errorf(".keyless.identity_regexp: %w", err)
	}
	if !anchored(s.Keyless.IdentityRegexp) {
		return fmt.Errorf(".keyless.identity_regexp %w", ErrIdentityUnanchored)
	}
	return nil
}

// ErrIdentityUnanchored marks the parse error for a keyless identity_regexp
// that can match part of an identity (lint rule identity-unanchored).
var ErrIdentityUnanchored = errors.New("must be anchored as ^...$ around the whole pattern (use ^(?:a|b)$ for alternatives)")

// anchored reports whether the whole pattern is bound to the start and end of
// the text, so it cannot match a substring of a certificate identity. It reads
// the parse tree rather than the source text, so `^a|b$`, `^a\$` and `(?m)^a$`
// are all rejected.
func anchored(pattern string) bool {
	re, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil || re.Op != syntax.OpConcat || len(re.Sub) < 2 {
		return false
	}
	return re.Sub[0].Op == syntax.OpBeginText && re.Sub[len(re.Sub)-1].Op == syntax.OpEndText
}

func (r Require) validate() error {
	switch {
	case r.Attestation == "":
		return fmt.Errorf("policy: require.attestation is required (want %s)", AttestationEveryAgentCommit)
	case r.Attestation != AttestationEveryAgentCommit:
		return fmt.Errorf("policy: unknown require.attestation %q (want %s)", r.Attestation, AttestationEveryAgentCommit)
	case r.PolicyDigest == nil:
		return errors.New("policy: require.policy_digest is required (true or false)")
	case r.TLog == nil:
		return errors.New("policy: require.tlog is required (true or false)")
	}
	return nil
}
