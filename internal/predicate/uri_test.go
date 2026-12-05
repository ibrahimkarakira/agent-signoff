// Copyright 2026 Ibrahim Karakira
// SPDX-License-Identifier: Apache-2.0

package predicate

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ibrahimkarakira/agent-signoff/spec"
)

// Run `go test ./internal/predicate -run TestPagesCopy -update` after editing
// the spec or schema to refresh the GitHub Pages copies in docs/.
var update = flag.Bool("update", false, "rewrite the GitHub Pages copies in docs/ from spec/")

var (
	specPath   = filepath.Join("..", "..", "spec", "agent-work-v0.md")
	pagePath   = filepath.Join("..", "..", "docs", "predicate", "agent-work", "v0.md")
	pageSchema = filepath.Join("..", "..", "docs", "predicate", "agent-work", "v0.schema.json")
)

// pageFrontMatter makes Jekyll render docs/predicate/agent-work/v0.md as
// v0.html, which Pages serves at the Type URI.
const pageFrontMatter = "---\ntitle: \"Predicate type: Agent Work\"\n---\n\n"

// pageFromSpec is the Pages copy of the spec: front matter, then the spec
// with links into docs/ made relative to docs/predicate/agent-work/.
func pageFromSpec(src []byte) []byte {
	body := strings.ReplaceAll(string(src), "](../docs/", "](../../")
	return []byte(pageFrontMatter + body)
}

func TestURIConstantsMatchSpec(t *testing.T) {
	doc, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(doc, []byte("\nType URI: "+TypeURI+"\n")) {
		t.Errorf("spec does not declare Type URI %s", TypeURI)
	}
	var s struct {
		ID         string `json:"$id"`
		Properties struct {
			PredicateType struct {
				Const string `json:"const"`
			} `json:"predicateType"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(spec.AgentWorkV0Schema, &s); err != nil {
		t.Fatal(err)
	}
	if s.ID != SchemaURI {
		t.Errorf("schema $id = %s, want %s", s.ID, SchemaURI)
	}
	if s.Properties.PredicateType.Const != TypeURI {
		t.Errorf("schema predicateType const = %s, want %s", s.Properties.PredicateType.Const, TypeURI)
	}
	// Pages serves docs/<path> at <site>/<path>, so the files must sit where the URIs point.
	const site = "https://ibrahimkarakira.github.io/agent-signoff/"
	if got := strings.TrimPrefix(TypeURI, site) + ".md"; filepath.ToSlash(pagePath) != "../../docs/"+got {
		t.Errorf("Type URI path %s does not match page %s", got, pagePath)
	}
	if got := strings.TrimPrefix(SchemaURI, site); filepath.ToSlash(pageSchema) != "../../docs/"+got {
		t.Errorf("schema URI path %s does not match %s", got, pageSchema)
	}
}

func TestPagesCopyMatchesSpec(t *testing.T) {
	src, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]byte{pagePath: pageFromSpec(src), pageSchema: spec.AgentWorkV0Schema}
	for path, w := range want {
		if *update {
			if err := os.WriteFile(path, w, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("%v (run this test with -update)", err)
			continue
		}
		if !bytes.Equal(got, w) {
			t.Errorf("%s is out of date with spec/ (run this test with -update)", path)
		}
	}
}
