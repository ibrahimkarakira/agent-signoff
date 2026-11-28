// Copyright 2026 Ibrahim Karakira
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"fmt"
	"strings"

	"github.com/ibrahimkarakira/agent-signoff/internal/ghapi"
)

// Review states as returned by the GitHub REST API
// (https://docs.github.com/en/rest/pulls/reviews#list-reviews-for-a-pull-request).
const (
	ReviewApproved         = "APPROVED"
	ReviewChangesRequested = "CHANGES_REQUESTED"
	ReviewDismissed        = "DISMISSED"
)

// ReviewResult is the outcome of the reviewer rule. Problems is empty when
// Pass is true and names every reviewer that did not count when it is false.
type ReviewResult struct {
	Pass     bool
	Approved int
	Problems []string
}

// CheckReviewers applies the reviewers block of a policy to the reviews of a
// pull request, given in the chronological order GitHub returns them. A
// required reviewer counts when their latest standing review is APPROVED on
// headSHA. See docs/policy.md, "Reviewer rule".
func CheckReviewers(r Reviewers, author, headSHA string, reviews []ghapi.Review) ReviewResult {
	if r.MinApprovals == 0 {
		return ReviewResult{Pass: true}
	}
	if headSHA == "" {
		return ReviewResult{Problems: []string{"reviewers: the PR head SHA is unknown, so no approval can be matched to it"}}
	}
	excludeAuthor := r.AuthorMayNotApprove == nil || *r.AuthorMayNotApprove
	if excludeAuthor && strings.TrimSpace(author) == "" {
		return ReviewResult{Problems: []string{"reviewers: the PR author is unknown, so author_may_not_approve cannot be enforced"}}
	}
	latest := latestReviews(reviews)
	var res ReviewResult
	for _, login := range r.Required {
		rev, ok := latest[strings.ToLower(login)]
		switch {
		case excludeAuthor && strings.EqualFold(login, author):
			res.Problems = append(res.Problems, fmt.Sprintf("reviewers: %s is the PR author; their own approval does not count", login))
		case !ok:
			res.Problems = append(res.Problems, fmt.Sprintf("reviewers: required reviewer %s has not approved", login))
		case rev.State == ReviewChangesRequested:
			res.Problems = append(res.Problems, fmt.Sprintf("reviewers: required reviewer %s requested changes", login))
		case !strings.EqualFold(rev.CommitID, headSHA):
			res.Problems = append(res.Problems, fmt.Sprintf("reviewers: required reviewer %s approved %s but the PR head is %s; the approval is stale", login, rev.CommitID, headSHA))
		default:
			res.Approved++
		}
	}
	res.Pass = res.Approved >= r.MinApprovals
	if res.Pass {
		res.Problems = nil
		return res
	}
	res.Problems = append(res.Problems, fmt.Sprintf("reviewers: %d of %d required approvals on head %s", res.Approved, r.MinApprovals, headSHA))
	return res
}

// latestReviews returns each user's standing review, keyed by lowercased
// login. Only APPROVED and CHANGES_REQUESTED set a standing; COMMENTED and
// PENDING leave it unchanged, as on GitHub. A DISMISSED review clears the
// user's standing, so a dismissal also withdraws anything submitted before it.
// Reviews from deleted accounts (no login) are skipped.
func latestReviews(reviews []ghapi.Review) map[string]ghapi.Review {
	latest := make(map[string]ghapi.Review)
	for _, rev := range reviews {
		login := strings.ToLower(strings.TrimSpace(rev.User.Login))
		if login == "" {
			continue
		}
		switch rev.State {
		case ReviewApproved, ReviewChangesRequested:
			latest[login] = rev
		case ReviewDismissed:
			delete(latest, login)
		}
	}
	return latest
}
