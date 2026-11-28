// Copyright 2026 Ibrahim Karakira
// SPDX-License-Identifier: Apache-2.0

// Package ghapi reads a pull request, its commits and its reviews from the
// GitHub REST API using only net/http.
//
// Endpoints (https://docs.github.com/en/rest/pulls):
//
//	GET /repos/{owner}/{repo}/pulls/{pull_number}
//	GET /repos/{owner}/{repo}/pulls/{pull_number}/commits  (GitHub returns at most 250;
//	                                                        ListCommits errors rather than return a partial list)
//	GET /repos/{owner}/{repo}/pulls/{pull_number}/reviews
package ghapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// DefaultBaseURL is the public GitHub REST API.
const DefaultBaseURL = "https://api.github.com"

// APIVersion is sent as X-GitHub-Api-Version
// (https://docs.github.com/en/rest/about-the-rest-api/api-versions).
const APIVersion = "2026-03-10"

// maxErrorBody caps how much of an error response is read into an error message.
const maxErrorBody = 4 << 10

// Client is a minimal GitHub REST client. String and GoString leave the token
// out, so printing a Client with %v, %+v or %#v does not show it.
type Client struct {
	BaseURL string
	HTTP    *http.Client
	token   string
}

// String implements fmt.Stringer without the token.
func (c Client) String() string {
	return fmt.Sprintf("ghapi.Client{BaseURL:%q, token set:%t}", c.BaseURL, c.token != "")
}

// GoString implements fmt.GoStringer without the token.
func (c Client) GoString() string { return c.String() }

// ErrCommitsTruncated means GitHub returned fewer commits than the pull
// request has. The PR commits endpoint stops at 250, so larger PRs cannot be
// checked completely through it.
var ErrCommitsTruncated = errors.New("github api: pull request commit list is truncated")

// New returns a client for the public API. An empty token sends no
// Authorization header (anonymous, lower rate limit).
func New(token string) *Client {
	return &Client{BaseURL: DefaultBaseURL, HTTP: &http.Client{Timeout: 30 * time.Second}, token: token}
}

// FromEnv returns New(os.Getenv("GITHUB_TOKEN")).
func FromEnv() *Client { return New(os.Getenv("GITHUB_TOKEN")) }

// User is the subset of a GitHub user the check needs.
type User struct {
	Login string `json:"login"`
}

// Ref is one side (head or base) of a pull request.
type Ref struct {
	SHA string `json:"sha"`
	Ref string `json:"ref"`
}

// PullRequest is the subset of a pull request the check needs.
type PullRequest struct {
	Number int    `json:"number"`
	State  string `json:"state"`
	// Commits is the total number of commits on the pull request.
	Commits int    `json:"commits"`
	Title   string `json:"title"`
	User    User   `json:"user"`
	Head    Ref    `json:"head"`
	Base    Ref    `json:"base"`
}

// GitAuthor is the git-level author or committer of a commit.
type GitAuthor struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// Commit is one entry of the PR commits list. Author is the zero User when
// GitHub could not link the commit to an account.
type Commit struct {
	SHA    string `json:"sha"`
	Commit struct {
		Message   string    `json:"message"`
		Author    GitAuthor `json:"author"`
		Committer GitAuthor `json:"committer"`
	} `json:"commit"`
	Author User `json:"author"`
}

// Review is one pull request review.
type Review struct {
	ID          int64     `json:"id"`
	User        User      `json:"user"`
	State       string    `json:"state"`
	CommitID    string    `json:"commit_id"`
	SubmittedAt time.Time `json:"submitted_at"`
}

// APIError is a non-2xx response that is not a rate limit.
type APIError struct {
	StatusCode int
	Path       string
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("github api: %s: %d %s", e.Path, e.StatusCode, e.Message)
}

// RateLimitError is a 403 or 429 caused by a primary or secondary rate limit
// (https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api).
// Reset is set when x-ratelimit-remaining is 0; RetryAfter when retry-after is present.
type RateLimitError struct {
	StatusCode int
	Path       string
	Message    string
	Reset      time.Time
	RetryAfter time.Duration
}

func (e *RateLimitError) Error() string {
	s := fmt.Sprintf("github api: %s: rate limited (%d): %s", e.Path, e.StatusCode, e.Message)
	if e.RetryAfter > 0 {
		s += fmt.Sprintf("; retry after %s", e.RetryAfter)
	}
	if !e.Reset.IsZero() {
		s += fmt.Sprintf("; resets at %s", e.Reset.UTC().Format(time.RFC3339))
	}
	return s
}

// GetPR fetches one pull request.
func (c *Client) GetPR(ctx context.Context, owner, repo string, number int) (*PullRequest, error) {
	var pr PullRequest
	if _, err := c.get(ctx, c.prURL(owner, repo, number, ""), &pr); err != nil {
		return nil, err
	}
	return &pr, nil
}

// ListCommits returns every commit on the pull request, following pagination.
// want is the PR's commit count (PullRequest.Commits); if fewer commits come
// back, the error wraps ErrCommitsTruncated instead of returning a partial list.
func (c *Client) ListCommits(ctx context.Context, owner, repo string, number, want int) ([]Commit, error) {
	all, err := list[Commit](ctx, c, c.prURL(owner, repo, number, "/commits"))
	if err != nil {
		return nil, err
	}
	if len(all) < want {
		return nil, fmt.Errorf("%w: got %d of %d commits", ErrCommitsTruncated, len(all), want)
	}
	return all, nil
}

// ListReviews returns every review on the pull request, in chronological order.
func (c *Client) ListReviews(ctx context.Context, owner, repo string, number int) ([]Review, error) {
	return list[Review](ctx, c, c.prURL(owner, repo, number, "/reviews"))
}

func (c *Client) prURL(owner, repo string, number int, suffix string) string {
	return fmt.Sprintf("%s/repos/%s/%s/pulls/%d%s?per_page=100",
		strings.TrimRight(c.BaseURL, "/"), url.PathEscape(owner), url.PathEscape(repo), number, suffix)
}

func list[T any](ctx context.Context, c *Client, u string) ([]T, error) {
	base, err := url.Parse(c.BaseURL)
	if err != nil {
		return nil, fmt.Errorf("github api: bad base URL: %w", err)
	}
	var all []T
	for u != "" {
		var page []T
		next, err := c.get(ctx, u, &page)
		if err != nil {
			return nil, err
		}
		all = append(all, page...)
		if next != "" {
			// The token goes with every request, so only follow links back to the same API host.
			n, err := url.Parse(next)
			if err != nil || n.Scheme != base.Scheme || n.Host != base.Host {
				return nil, fmt.Errorf("github api: refusing to follow next link to another host: %q", next)
			}
		}
		u = next
	}
	return all, nil
}

// get decodes one response into out and returns the rel="next" URL, if any.
func (c *Client) get(ctx context.Context, u string, out any) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", fmt.Errorf("github api: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", APIVersion)
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", errors.New(c.redact(fmt.Sprintf("github api: %v", err)))
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", c.responseError(resp)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return "", fmt.Errorf("github api: %s: decode: %w", req.URL.Path, err)
	}
	return nextLink(resp.Header.Get("Link")), nil
}

func (c *Client) responseError(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	var m struct {
		Message string `json:"message"`
	}
	msg := strings.TrimSpace(string(body))
	if json.Unmarshal(body, &m) == nil && m.Message != "" {
		msg = m.Message
	}
	msg = c.redact(msg)
	path := resp.Request.URL.Path
	h := resp.Header
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		rl := &RateLimitError{StatusCode: resp.StatusCode, Path: path, Message: msg}
		if s, err := strconv.Atoi(h.Get("Retry-After")); err == nil {
			rl.RetryAfter = time.Duration(s) * time.Second
		}
		if h.Get("X-RateLimit-Remaining") == "0" {
			if s, err := strconv.ParseInt(h.Get("X-RateLimit-Reset"), 10, 64); err == nil {
				rl.Reset = time.Unix(s, 0)
			}
		}
		// A secondary limit may come without either header; its message says so.
		if rl.RetryAfter > 0 || h.Get("X-RateLimit-Remaining") == "0" || resp.StatusCode == http.StatusTooManyRequests ||
			strings.Contains(strings.ToLower(msg), "rate limit") {
			return rl
		}
	}
	return &APIError{StatusCode: resp.StatusCode, Path: path, Message: msg}
}

// redact removes the token from text that came back from the network.
func (c *Client) redact(s string) string {
	if c.token == "" {
		return s
	}
	return strings.ReplaceAll(s, c.token, "[REDACTED]")
}

// nextLink returns the rel="next" URL of a Link header
// (https://docs.github.com/en/rest/using-the-rest-api/using-pagination-in-the-rest-api).
func nextLink(h string) string {
	for _, part := range strings.Split(h, ",") {
		seg := strings.Split(part, ";")
		if len(seg) < 2 {
			continue
		}
		target := strings.TrimSpace(seg[0])
		for _, p := range seg[1:] {
			if strings.TrimSpace(p) == `rel="next"` && strings.HasPrefix(target, "<") && strings.HasSuffix(target, ">") {
				return target[1 : len(target)-1]
			}
		}
	}
	return ""
}
