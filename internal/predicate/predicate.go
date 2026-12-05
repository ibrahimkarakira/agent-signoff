// Copyright 2026 Ibrahim Karakira
// SPDX-License-Identifier: Apache-2.0

// Package predicate decodes and validates in-toto Statements that carry an
// agent-work/v0 predicate (spec/agent-work-v0.md).
package predicate

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/ibrahimkarakira/agent-signoff/spec"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// DigestSet maps an algorithm name to a lowercase hex digest.
type DigestSet map[string]string

// Statement is an in-toto Statement v1 with an agent-work/v0 predicate.
type Statement struct {
	Type          string    `json:"_type"`
	Subject       []Subject `json:"subject"`
	PredicateType string    `json:"predicateType"`
	Predicate     AgentWork `json:"predicate"`
}

// Subject is the commit the attestation is about.
type Subject struct {
	Name   string    `json:"name,omitempty"`
	Digest DigestSet `json:"digest"`
}

// AgentWork is the predicate. Optional objects are pointers: nil means absent or null.
type AgentWork struct {
	SpecVersion string   `json:"specVersion"`
	Agent       Agent    `json:"agent"`
	Session     Session  `json:"session"`
	Inputs      *Inputs  `json:"inputs,omitempty"`
	Policy      *FileRef `json:"policy,omitempty"`
	Evidence    Evidence `json:"evidence"`
}

// Agent is the agent that worked in the session.
type Agent struct {
	Name       string `json:"name"`
	Version    string `json:"version,omitempty"`
	Model      string `json:"model,omitempty"`
	Invocation string `json:"invocation,omitempty"`
}

// Session is the work session.
type Session struct {
	ID               string     `json:"id"`
	StartedAt        *time.Time `json:"startedAt,omitempty"`
	EndedAt          *time.Time `json:"endedAt,omitempty"`
	TranscriptDigest DigestSet  `json:"transcriptDigest,omitempty"`
	TranscriptStored bool       `json:"transcriptStored,omitempty"`
}

// Inputs is what the agent was given.
type Inputs struct {
	BaseCommit       string    `json:"baseCommit,omitempty"`
	InstructionFiles []FileRef `json:"instructionFiles,omitempty"`
}

// FileRef is a repository-relative path and the digest of its git blob.
type FileRef struct {
	Path   string    `json:"path"`
	Digest DigestSet `json:"digest"`
}

// Evidence says how strong the claims are.
type Evidence struct {
	Level     string    `json:"level"`
	Collector Collector `json:"collector"`
}

// Collector is the tool that gathered the claims.
type Collector struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
}

// TypeURI is the agent-work/v0 predicateType. docs/predicate/agent-work/v0.md
// is the GitHub Pages copy of the spec for this URI; it resolves once Pages
// publishes docs/ from main.
const TypeURI = "https://ibrahimkarakira.github.io/agent-signoff/predicate/agent-work/v0"

// SchemaURI is the schema's $id; docs/predicate/agent-work/v0.schema.json is
// its GitHub Pages copy.
const SchemaURI = TypeURI + ".schema.json"

var schema = mustCompile()

func mustCompile() *jsonschema.Schema {
	// The $id, so errors name the schema, not a local file path.
	const url = SchemaURI
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(spec.AgentWorkV0Schema))
	if err != nil {
		panic(fmt.Sprintf("predicate: embedded schema: %v", err))
	}
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	c.AssertFormat()
	if err := c.AddResource(url, doc); err != nil {
		panic(fmt.Sprintf("predicate: embedded schema: %v", err))
	}
	return c.MustCompile(url)
}

// Validate checks data against the agent-work/v0 schema and the rules a
// schema cannot express, then returns the decoded Statement. Unknown fields
// are accepted (in-toto parsing rules). Duplicate member names are rejected:
// the schema library keeps the last copy while a merging decoder would keep
// fields from every copy, so the two could disagree.
func Validate(data []byte) (*Statement, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("predicate: not JSON: %w", err)
	}
	if err := schema.Validate(doc); err != nil {
		return nil, fmt.Errorf("predicate: %w", err)
	}
	// encoding/json/v2 rejects duplicate names and matches names case-sensitively.
	var st Statement
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, fmt.Errorf("predicate: decode: %w", err)
	}
	if err := checkRules(&st.Predicate); err != nil {
		return nil, fmt.Errorf("predicate: %w", err)
	}
	return &st, nil
}

func checkRules(p *AgentWork) error {
	s := p.Session
	if s.StartedAt != nil && s.EndedAt != nil && s.EndedAt.Before(*s.StartedAt) {
		return fmt.Errorf("at '/predicate/session/endedAt': endedAt is earlier than startedAt")
	}
	if p.Policy != nil && !cleanPath(p.Policy.Path) {
		return fmt.Errorf("at '/predicate/policy/path': %q is not a clean relative POSIX path", p.Policy.Path)
	}
	if p.Inputs != nil {
		for i, f := range p.Inputs.InstructionFiles {
			if !cleanPath(f.Path) {
				return fmt.Errorf("at '/predicate/inputs/instructionFiles/%d/path': %q is not a clean relative POSIX path", i, f.Path)
			}
		}
	}
	return nil
}

// cleanPath implements the spec's path rule: non-empty, '/'-separated, no
// leading '/', no empty, '.' or '..' segment, no backslash, no ':' and no
// control character (C0, DEL or C1).
func cleanPath(p string) bool {
	if p == "" || strings.ContainsAny(p, `\:`) || strings.IndexFunc(p, unicode.IsControl) >= 0 {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}
