// Copyright 2026 Ibrahim Karakira
// SPDX-License-Identifier: Apache-2.0

package predicate

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func golden(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "predicate", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestValidExample(t *testing.T) {
	st, err := Validate(golden(t, "valid.json"))
	if err != nil {
		t.Fatalf("valid.json: %v", err)
	}
	p := st.Predicate
	if p.Agent.Name != "claude-code" || p.Evidence.Level != "self-reported" || p.Policy == nil || p.Policy.Path != "signoff.yml" {
		t.Errorf("decoded predicate = %+v", p)
	}
	if got := st.Subject[0].Digest["gitCommit"]; got != "4f9c2d1e8a7b6c5d4e3f2a1b0c9d8e7f6a5b4c3d" {
		t.Errorf("subject gitCommit = %q", got)
	}
}

// valid.json is the spec's example, byte for byte in meaning.
func TestValidMatchesSpecExample(t *testing.T) {
	doc, err := os.ReadFile(filepath.Join("..", "..", "spec", "agent-work-v0.md"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile("(?s)```json\r?\n(.*?)```").FindSubmatch(doc)
	if m == nil {
		t.Fatal("spec has no ```json example")
	}
	var want, got any
	if err := json.Unmarshal(m[1], &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(golden(t, "valid.json"), &got); err != nil {
		t.Fatal(err)
	}
	w, _ := json.Marshal(want)
	g, _ := json.Marshal(got)
	if !bytes.Equal(w, g) {
		t.Error("testdata/predicate/valid.json differs from the spec example")
	}
}

func TestInvalidCases(t *testing.T) {
	cases := []struct{ file, want string }{
		{"invalid_missing_agent.json", "missing property 'agent'"},
		{"invalid_digest_hex.json", "/predicate/policy/digest/sha256"},
		{"invalid_predicate_type.json", "/predicateType"},
		{"invalid_time_order.json", "endedAt is earlier than startedAt"},
		{"invalid_evidence_level.json", "/predicate/evidence/level"},
		{"invalid_duplicate_key.json", "duplicate object member name"},
		{"invalid_path.json", "/predicate/inputs/instructionFiles/0/path"},
	}
	seen := map[string]string{}
	for _, c := range cases {
		_, err := Validate(golden(t, c.file))
		if err == nil {
			t.Errorf("%s: no error", c.file)
			continue
		}
		msg := err.Error()
		t.Logf("%s: %s", c.file, msg)
		if !strings.Contains(msg, c.want) {
			t.Errorf("%s: error %q does not contain %q", c.file, msg, c.want)
		}
		if other, dup := seen[msg]; dup {
			t.Errorf("%s and %s fail with the same message", c.file, other)
		}
		seen[msg] = c.file
	}
}

// Parsing rules: consumers ignore unrecognised fields, at every level.
func TestUnknownFieldsAccepted(t *testing.T) {
	var doc map[string]any
	if err := json.Unmarshal(golden(t, "valid.json"), &doc); err != nil {
		t.Fatal(err)
	}
	doc["x-top"] = 1
	pred := doc["predicate"].(map[string]any)
	pred["x-example-extension"] = map[string]any{"any": []any{1, "two"}}
	pred["agent"].(map[string]any)["x-extra"] = true
	data, _ := json.Marshal(doc)
	if _, err := Validate(data); err != nil {
		t.Fatalf("unknown fields rejected: %v", err)
	}
}

// Parsing rules: optional fields MAY be absent or null; both are treated the same.
func TestOptionalFieldsAcceptNull(t *testing.T) {
	var doc map[string]any
	if err := json.Unmarshal(golden(t, "valid.json"), &doc); err != nil {
		t.Fatal(err)
	}
	pred := doc["predicate"].(map[string]any)
	inputs := pred["inputs"].(map[string]any)
	nulls := []map[string]any{
		doc["subject"].([]any)[0].(map[string]any), // name
		pred["agent"].(map[string]any),             // version, model, invocation
		pred["session"].(map[string]any),           // startedAt, endedAt, transcriptDigest, transcriptStored
		inputs,                                     // baseCommit, instructionFiles
		pred["evidence"].(map[string]any)["collector"].(map[string]any), // version
	}
	keys := [][]string{
		{"name"},
		{"version", "model", "invocation"},
		{"startedAt", "endedAt", "transcriptDigest", "transcriptStored"},
		{"baseCommit", "instructionFiles"},
		{"version"},
	}
	for i, obj := range nulls {
		for _, k := range keys[i] {
			if _, ok := obj[k]; !ok {
				t.Fatalf("valid.json has no %q to null out", k)
			}
			obj[k] = nil
		}
	}
	data, _ := json.Marshal(doc)
	if _, err := Validate(data); err != nil {
		t.Fatalf("null optional fields rejected: %v", err)
	}
	// The optional objects themselves.
	pred["inputs"], pred["policy"] = nil, nil
	data, _ = json.Marshal(doc)
	if _, err := Validate(data); err != nil {
		t.Fatalf("null inputs/policy rejected: %v", err)
	}
}

func TestMalformedJSON(t *testing.T) {
	for _, in := range []string{"", "{", "[]", "null", `{"_type": 1}`} {
		if _, err := Validate([]byte(in)); err == nil {
			t.Errorf("Validate(%q): no error", in)
		}
	}
}
