// Copyright 2026 Ibrahim Karakira
// SPDX-License-Identifier: Apache-2.0

package spec

import _ "embed"

// AgentWorkV0Schema is the JSON Schema (draft 2020-12) for a Statement
// carrying an agent-work/v0 predicate.
//
//go:embed agent-work-v0.schema.json
var AgentWorkV0Schema []byte
