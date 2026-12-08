// Copyright 2026 Ibrahim Karakira
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"fmt"
	"regexp/syntax"
	"unicode"
)

// Severity of a lint finding.
type Severity string

// Lint severities. An Error fails "policy lint"; a Warning fails it only with --strict.
const (
	Warning Severity = "warning"
	Error   Severity = "error"
)

// Lint rule identifiers. See the rule table in docs/policy.md.
const (
	RuleTLogOff            = "tlog-off"
	RuleNoReviewers        = "no-reviewers"
	RuleAuthorMayApprove   = "author-may-approve"
	RuleSignerWildcard     = "signer-wildcard"
	RuleIdentityUnanchored = "identity-unanchored" // enforced by Parse, see ErrIdentityUnanchored
	RuleNoAgents           = "no-agents"
)

// Finding is one lint result.
type Finding struct {
	Rule     string
	Severity Severity
	Message  string
}

// Lint reports configurations that parse but are weak. It expects a policy
// returned by Parse.
func Lint(p *Policy) []Finding {
	var out []Finding
	add := func(rule string, sev Severity, format string, args ...any) {
		out = append(out, Finding{Rule: rule, Severity: sev, Message: fmt.Sprintf(format, args...)})
	}
	for i, s := range p.Signers {
		if s.Keyless != nil && endsInWildcard(s.Keyless.IdentityRegexp) {
			add(RuleSignerWildcard, Error,
				"signers[%d].keyless.identity_regexp ends in a wildcard, so any workflow or ref under that prefix can sign; pin the full identity", i)
		}
	}
	if len(p.Agents.Allow) == 0 {
		add(RuleNoAgents, Error, "agents.allow is empty, so no agent's attestation is accepted; list the agents you use")
	}
	if p.Require.TLog != nil && !*p.Require.TLog {
		add(RuleTLogOff, Warning, "require.tlog is false: signatures are not checked against a transparency log")
	}
	if len(p.Reviewers.Required) == 0 {
		add(RuleNoReviewers, Warning, "reviewers.required is empty: agent work can merge without a human approval")
	} else if a := p.Reviewers.AuthorMayNotApprove; a != nil && !*a {
		add(RuleAuthorMayApprove, Warning, "reviewers.author_may_not_approve is false: the PR author's own approval counts")
	}
	return out
}

// endsInWildcard reports whether the pattern can end in a run of two or more
// (nearly) any characters, so the signer chooses the suffix. It judges the
// parsed regexp, not its spelling: .* .+ .{0,} and bounded repeats such as
// .{0,500} or .{2} all count, [\s\S] and \S count as "any", groups and
// alternatives are inspected, trailing elements that can match the empty
// string (x?, (), \b, $) are skipped, a trailing single any-character does
// not hide a wildcard before it (.*. and .+\S count, as does ..), and a
// repeat counts when any path through its operand consumes an any-character
// ((?:..)+, (?:.|..)*, (?:.x?)*). A single (optional) character (. or .?) is
// not flagged. The tree is not simplified: Simplify expands .{0,N} into
// nested optional single characters, which would hide the repeat.
// Known limit: a wildcard in the middle, such as ^org/.*/file$, is not caught.
func endsInWildcard(pattern string) bool {
	re, err := syntax.Parse(pattern, syntax.Perl)
	return err == nil && tailIsWildcard(re)
}

func tailIsWildcard(re *syntax.Regexp) bool {
	switch re.Op {
	case syntax.OpStar, syntax.OpPlus:
		return canConsumeNearlyAny(re.Sub[0]) || tailIsWildcard(re.Sub[0])
	case syntax.OpRepeat:
		return ((re.Max == -1 || re.Max > 1) && canConsumeNearlyAny(re.Sub[0])) || tailIsWildcard(re.Sub[0])
	case syntax.OpQuest, syntax.OpCapture:
		return tailIsWildcard(re.Sub[0])
	case syntax.OpAlternate:
		for _, s := range re.Sub {
			if tailIsWildcard(s) {
				return true
			}
		}
	case syntax.OpConcat:
		// Walk left over parts that can match nothing and over single
		// any-characters; two of the latter (..) are a run, like .{2}.
		anys := 0
		for i := len(re.Sub) - 1; i >= 0; i-- {
			s := re.Sub[i]
			if tailIsWildcard(s) {
				return true
			}
			if isNearlyAny(s) {
				if anys++; anys >= 2 {
					return true
				}
				continue
			}
			if !matchesEmpty(s) {
				return false
			}
		}
	}
	return false
}

// canConsumeNearlyAny reports whether some path through re consumes a
// (nearly) any character, so a repeat of re can loop on it: ., (?:..),
// (?:a|.) and (?:.x?) all qualify.
func canConsumeNearlyAny(re *syntax.Regexp) bool {
	if isNearlyAny(re) {
		return true
	}
	switch re.Op {
	case syntax.OpRepeat:
		if re.Max == 0 {
			return false
		}
	case syntax.OpCapture, syntax.OpQuest, syntax.OpStar, syntax.OpPlus, syntax.OpConcat, syntax.OpAlternate:
	default:
		return false
	}
	for _, s := range re.Sub {
		if canConsumeNearlyAny(s) {
			return true
		}
	}
	return false
}

// matchesEmpty reports whether re can match the empty string.
func matchesEmpty(re *syntax.Regexp) bool {
	switch re.Op {
	case syntax.OpEmptyMatch, syntax.OpStar, syntax.OpQuest,
		syntax.OpBeginLine, syntax.OpEndLine, syntax.OpBeginText, syntax.OpEndText,
		syntax.OpWordBoundary, syntax.OpNoWordBoundary:
		return true
	case syntax.OpRepeat:
		return re.Min == 0 || matchesEmpty(re.Sub[0])
	case syntax.OpPlus, syntax.OpCapture:
		return matchesEmpty(re.Sub[0])
	case syntax.OpConcat:
		for _, s := range re.Sub {
			if !matchesEmpty(s) {
				return false
			}
		}
		return true
	case syntax.OpAlternate:
		for _, s := range re.Sub {
			if matchesEmpty(s) {
				return true
			}
		}
	}
	return false
}

// isNearlyAny reports whether re is a single-character matcher covering at
// least half of all runes: ., [\s\S], \S, [^/] and similar negated classes,
// also when wrapped in a group or made optional ((.), .?, .{0,1}).
func isNearlyAny(re *syntax.Regexp) bool {
	switch re.Op {
	case syntax.OpAnyChar, syntax.OpAnyCharNotNL:
		return true
	case syntax.OpCapture, syntax.OpQuest:
		return isNearlyAny(re.Sub[0])
	case syntax.OpRepeat:
		return re.Max == 1 && isNearlyAny(re.Sub[0])
	case syntax.OpCharClass:
		n := 0
		for i := 0; i+1 < len(re.Rune); i += 2 {
			n += int(re.Rune[i+1]-re.Rune[i]) + 1
		}
		return n >= (unicode.MaxRune+1)/2
	}
	return false
}
