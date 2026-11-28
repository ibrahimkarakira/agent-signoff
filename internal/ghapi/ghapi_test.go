// Copyright 2026 Ibrahim Karakira
// SPDX-License-Identifier: Apache-2.0

package ghapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// sentinel is a fake token; it must never show up in an error string.
const sentinel = "ghp_SENTINEL_do_not_leak_0123456789"

func newServer(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c := New(sentinel)
	c.BaseURL = srv.URL
	c.HTTP = srv.Client()
	return c
}

func TestGetPR(t *testing.T) {
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/example-org/example-repo/pulls/7" {
			http.NotFound(w, r)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+sentinel {
			t.Errorf("Authorization = %q", got)
		}
		if got := r.Header.Get("Accept"); got != "application/vnd.github+json" {
			t.Errorf("Accept = %q", got)
		}
		if got := r.Header.Get("X-GitHub-Api-Version"); got != APIVersion {
			t.Errorf("X-GitHub-Api-Version = %q", got)
		}
		fmt.Fprint(w, `{"number":7,"state":"open","title":"Add widget",
			"user":{"login":"alice-example"},
			"head":{"sha":"aaaa000000000000000000000000000000000001","ref":"feat/widget"},
			"base":{"sha":"bbbb000000000000000000000000000000000002","ref":"main"}}`)
	})
	pr, err := c.GetPR(context.Background(), "example-org", "example-repo", 7)
	if err != nil {
		t.Fatalf("GetPR: %v", err)
	}
	if pr.Number != 7 || pr.User.Login != "alice-example" || pr.Head.SHA != "aaaa000000000000000000000000000000000001" || pr.Base.Ref != "main" {
		t.Errorf("unexpected PR: %+v", pr)
	}
}

func TestListCommitsPaginates(t *testing.T) {
	var base string
	pages := 0
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/example-org/example-repo/pulls/7/commits" {
			http.NotFound(w, r)
			return
		}
		pages++
		page := r.URL.Query().Get("page")
		if page == "" {
			page = "1"
			if r.URL.Query().Get("per_page") != "100" {
				t.Errorf("first request per_page = %q, want 100", r.URL.Query().Get("per_page"))
			}
		}
		next := map[string]string{"1": "2", "2": "3"}[page]
		if next != "" {
			w.Header().Set("Link", fmt.Sprintf(`<%s%s?per_page=100&page=%s>; rel="next", <%s%s?per_page=100&page=3>; rel="last"`,
				base, r.URL.Path, next, base, r.URL.Path))
		}
		fmt.Fprintf(w, `[{"sha":"c%s-1","commit":{"message":"m%s-1","author":{"name":"Alice","email":"alice@example.com"}},"author":{"login":"alice-example"}},
			{"sha":"c%s-2","commit":{"message":"m%s-2"},"author":null}]`, page, page, page, page)
	})
	base = c.BaseURL
	commits, err := c.ListCommits(context.Background(), "example-org", "example-repo", 7, 6)
	if err != nil {
		t.Fatalf("ListCommits: %v", err)
	}
	if pages != 3 {
		t.Errorf("fetched %d pages, want 3", pages)
	}
	var shas []string
	for _, cm := range commits {
		shas = append(shas, cm.SHA)
	}
	if got, want := strings.Join(shas, ","), "c1-1,c1-2,c2-1,c2-2,c3-1,c3-2"; got != want {
		t.Errorf("shas = %s, want %s", got, want)
	}
	if commits[0].Commit.Author.Email != "alice@example.com" || commits[0].Author.Login != "alice-example" {
		t.Errorf("commit fields not decoded: %+v", commits[0])
	}
}

func TestListCommitsTruncated(t *testing.T) {
	// GitHub stops at 250 commits; here 3 pages arrive but the PR reports 300.
	var base string
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		page := r.URL.Query().Get("page")
		if page == "" {
			page = "1"
		}
		if next := map[string]string{"1": "2", "2": "3"}[page]; next != "" {
			w.Header().Set("Link", fmt.Sprintf(`<%s%s?per_page=100&page=%s>; rel="next"`, base, r.URL.Path, next))
		}
		fmt.Fprintf(w, `[{"sha":"c%s"}]`, page)
	})
	base = c.BaseURL
	commits, err := c.ListCommits(context.Background(), "example-org", "example-repo", 7, 300)
	if !errors.Is(err, ErrCommitsTruncated) || commits != nil {
		t.Fatalf("err = %v, commits = %d, want ErrCommitsTruncated and no commits", err, len(commits))
	}
	if !strings.Contains(err.Error(), "got 3 of 300") {
		t.Errorf("err = %v, want counts in message", err)
	}
}

func TestClientFormatHidesToken(t *testing.T) {
	c := New(sentinel)
	if s := fmt.Sprintf("%v %+v %#v %v %+v %#v %s", c, c, c, *c, *c, *c, c); strings.Contains(s, sentinel) {
		t.Errorf("token leaked when formatting Client: %s", s)
	}
}

func TestPRCommitsDecoded(t *testing.T) {
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"number":7,"commits":300}`)
	})
	pr, err := c.GetPR(context.Background(), "example-org", "example-repo", 7)
	if err != nil || pr.Commits != 300 {
		t.Fatalf("pr = %+v, err = %v, want Commits 300", pr, err)
	}
}

func TestListReviews(t *testing.T) {
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/example-org/example-repo/pulls/7/reviews" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `[{"id":11,"user":{"login":"bob-example"},"state":"APPROVED",
			"commit_id":"aaaa000000000000000000000000000000000001","submitted_at":"2026-11-20T10:00:00Z"}]`)
	})
	reviews, err := c.ListReviews(context.Background(), "example-org", "example-repo", 7)
	if err != nil {
		t.Fatalf("ListReviews: %v", err)
	}
	if len(reviews) != 1 || reviews[0].User.Login != "bob-example" || reviews[0].State != "APPROVED" ||
		!reviews[0].SubmittedAt.Equal(time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("unexpected reviews: %+v", reviews)
	}
}

func TestRateLimitIsTyped(t *testing.T) {
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", "1795000000")
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"message":"API rate limit exceeded"}`)
	})
	_, err := c.GetPR(context.Background(), "example-org", "example-repo", 7)
	var rl *RateLimitError
	if !errors.As(err, &rl) {
		t.Fatalf("err = %v (%T), want *RateLimitError", err, err)
	}
	if rl.StatusCode != 403 || !rl.Reset.Equal(time.Unix(1795000000, 0)) {
		t.Errorf("unexpected rate limit error: %+v", rl)
	}
}

func TestSecondaryRateLimitRetryAfter(t *testing.T) {
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusTooManyRequests)
		fmt.Fprint(w, `{"message":"You have exceeded a secondary rate limit"}`)
	})
	_, err := c.ListReviews(context.Background(), "example-org", "example-repo", 7)
	var rl *RateLimitError
	if !errors.As(err, &rl) || rl.RetryAfter != 60*time.Second {
		t.Fatalf("err = %v, want *RateLimitError with RetryAfter 60s", err)
	}
}

func TestPlainForbiddenIsNotRateLimit(t *testing.T) {
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "4999")
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"message":"Resource not accessible by integration"}`)
	})
	_, err := c.GetPR(context.Background(), "example-org", "example-repo", 7)
	var rl *RateLimitError
	var api *APIError
	if errors.As(err, &rl) || !errors.As(err, &api) || api.StatusCode != 403 {
		t.Fatalf("err = %v (%T), want *APIError 403", err, err)
	}
}

func TestTokenNeverInErrors(t *testing.T) {
	// A hostile or buggy server echoes the Authorization header back.
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprintf(w, `{"message":"bad credentials: %s"}`, r.Header.Get("Authorization"))
	})
	_, err := c.GetPR(context.Background(), "example-org", "example-repo", 7)
	if err == nil {
		t.Fatal("want error")
	}
	if s := fmt.Sprintf("%v %+v %#v", err, err, err); strings.Contains(s, sentinel) {
		t.Errorf("token leaked into error: %s", s)
	}
}

func TestNextLinkToOtherHostIsRefused(t *testing.T) {
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Link", `<https://attacker.example/steal?page=2>; rel="next"`)
		fmt.Fprint(w, `[]`)
	})
	_, err := c.ListCommits(context.Background(), "example-org", "example-repo", 7, 0)
	if err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Fatalf("err = %v, want refusal to follow a cross-host next link", err)
	}
}

func TestNextLink(t *testing.T) {
	cases := map[string]string{
		``: ``,
		`<https://api.github.com/x?page=2>; rel="next"`:                                                `https://api.github.com/x?page=2`,
		`<https://api.github.com/x?page=1>; rel="prev", <https://api.github.com/x?page=3>; rel="next"`: `https://api.github.com/x?page=3`,
		`<https://api.github.com/x?page=1>; rel="first"`:                                               ``,
	}
	for in, want := range cases {
		if got := nextLink(in); got != want {
			t.Errorf("nextLink(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFromEnv(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", sentinel)
	if c := FromEnv(); c.token != sentinel || c.BaseURL != DefaultBaseURL {
		t.Errorf("FromEnv did not pick up GITHUB_TOKEN or default base URL")
	}
}
