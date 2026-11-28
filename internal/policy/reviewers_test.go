// Copyright 2026 Ibrahim Karakira
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"strings"
	"testing"

	"github.com/ibrahimkarakira/agent-signoff/internal/ghapi"
)

const (
	headSHA = "1111111111111111111111111111111111111111"
	oldSHA  = "0000000000000000000000000000000000000000"
)

func rv(login, state, sha string) ghapi.Review {
	return ghapi.Review{User: ghapi.User{Login: login}, State: state, CommitID: sha}
}

func TestCheckReviewers(t *testing.T) {
	yes, no := true, false
	one := Reviewers{Required: []string{"priya-example", "marcus-example"}, MinApprovals: 1, AuthorMayNotApprove: &yes}
	two := Reviewers{Required: []string{"priya-example", "marcus-example"}, MinApprovals: 2, AuthorMayNotApprove: &yes}
	authorMay := Reviewers{Required: []string{"priya-example"}, MinApprovals: 1, AuthorMayNotApprove: &no}
	authorMayNot := Reviewers{Required: []string{"priya-example"}, MinApprovals: 1, AuthorMayNotApprove: &yes}

	tests := []struct {
		name     string
		rules    Reviewers
		author   string
		reviews  []ghapi.Review
		pass     bool
		approved int
		contains []string
	}{
		{name: "approve on head", rules: one, author: "dev-example",
			reviews: []ghapi.Review{rv("priya-example", "APPROVED", headSHA)}, pass: true, approved: 1},
		{name: "approve then dismiss", rules: one, author: "dev-example",
			reviews:  []ghapi.Review{rv("priya-example", "DISMISSED", headSHA)},
			contains: []string{"priya-example", "marcus-example", "0 of 1"}},
		{name: "approve, dismissed later review withdraws it", rules: one, author: "dev-example",
			reviews:  []ghapi.Review{rv("priya-example", "APPROVED", headSHA), rv("priya-example", "DISMISSED", headSHA)},
			contains: []string{"0 of 1"}},
		{name: "approve on older head", rules: one, author: "dev-example",
			reviews:  []ghapi.Review{rv("priya-example", "APPROVED", oldSHA)},
			contains: []string{"priya-example approved " + oldSHA + " but the PR head is " + headSHA + "; the approval is stale"}},
		{name: "comment only", rules: one, author: "dev-example",
			reviews:  []ghapi.Review{rv("priya-example", "COMMENTED", headSHA)},
			contains: []string{"priya-example has not approved"}},
		{name: "approve then comment keeps approval", rules: one, author: "dev-example",
			reviews: []ghapi.Review{rv("priya-example", "APPROVED", headSHA), rv("priya-example", "COMMENTED", headSHA)},
			pass:    true, approved: 1},
		{name: "approve then request changes", rules: one, author: "dev-example",
			reviews:  []ghapi.Review{rv("priya-example", "APPROVED", headSHA), rv("priya-example", "CHANGES_REQUESTED", headSHA)},
			contains: []string{"priya-example requested changes"}},
		{name: "request changes then approve", rules: one, author: "dev-example",
			reviews: []ghapi.Review{rv("priya-example", "CHANGES_REQUESTED", oldSHA), rv("priya-example", "APPROVED", headSHA)},
			pass:    true, approved: 1},
		{name: "pending is ignored", rules: one, author: "dev-example",
			reviews: []ghapi.Review{rv("priya-example", "APPROVED", headSHA), rv("priya-example", "PENDING", "")},
			pass:    true, approved: 1},
		{name: "login case-insensitive", rules: one, author: "dev-example",
			reviews: []ghapi.Review{rv("Priya-Example", "APPROVED", headSHA)}, pass: true, approved: 1},
		{name: "non-required reviewer does not count", rules: one, author: "dev-example",
			reviews:  []ghapi.Review{rv("someone-else", "APPROVED", headSHA)},
			contains: []string{"priya-example has not approved", "marcus-example has not approved"}},
		{name: "two needed, one given", rules: two, author: "dev-example",
			reviews:  []ghapi.Review{rv("priya-example", "APPROVED", headSHA)},
			approved: 1, contains: []string{"marcus-example has not approved", "1 of 2"}},
		{name: "author may not approve own PR", rules: authorMayNot, author: "Priya-Example",
			reviews:  []ghapi.Review{rv("priya-example", "APPROVED", headSHA)},
			contains: []string{"priya-example is the PR author"}},
		{name: "unknown author fails closed", rules: authorMayNot, author: " ",
			reviews:  []ghapi.Review{rv("priya-example", "APPROVED", headSHA)},
			contains: []string{"the PR author is unknown"}},
		{name: "unknown author allowed when author may approve", rules: authorMay, author: "",
			reviews: []ghapi.Review{rv("priya-example", "APPROVED", headSHA)}, pass: true, approved: 1},
		{name: "author may approve when allowed", rules: authorMay, author: "priya-example",
			reviews: []ghapi.Review{rv("priya-example", "APPROVED", headSHA)}, pass: true, approved: 1},
		{name: "deleted account is skipped", rules: one, author: "dev-example",
			reviews:  []ghapi.Review{rv("", "APPROVED", headSHA)},
			contains: []string{"0 of 1"}},
		{name: "no reviewers required", rules: Reviewers{}, author: "dev-example", pass: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CheckReviewers(tt.rules, tt.author, headSHA, tt.reviews)
			msg := strings.Join(got.Problems, "\n")
			if got.Pass != tt.pass {
				t.Errorf("Pass = %t, want %t; problems:\n%s", got.Pass, tt.pass, msg)
			}
			if got.Approved != tt.approved {
				t.Errorf("Approved = %d, want %d", got.Approved, tt.approved)
			}
			if tt.pass && len(got.Problems) != 0 {
				t.Errorf("passing result has problems:\n%s", msg)
			}
			for _, want := range tt.contains {
				if !strings.Contains(msg, want) {
					t.Errorf("problems do not mention %q:\n%s", want, msg)
				}
			}
		})
	}
}

func TestCheckReviewersEmptyHead(t *testing.T) {
	yes := true
	r := Reviewers{Required: []string{"priya-example"}, MinApprovals: 1, AuthorMayNotApprove: &yes}
	got := CheckReviewers(r, "dev-example", "", []ghapi.Review{rv("priya-example", "APPROVED", "")})
	if got.Pass {
		t.Fatal("an unknown head SHA must not pass")
	}
}
