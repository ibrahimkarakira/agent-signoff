# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## Unreleased

- Go module skeleton, `signoff version`, and the local check scripts `scripts/check.sh` and `scripts/check-linux.sh` (#3).
- Draft `agent-work/v0` predicate specification and ADR 0001 on why SCAI and Runtime Traces were not extended (#4).
- `signoff.yml` policy parser with strict YAML decoding, `signoff policy lint`, and `docs/policy.md` (#13).
- `internal/ghapi`: reads a pull request, its commits and its reviews from the GitHub REST API with pagination, typed rate-limit errors, an error instead of a partial list past the 250-commit cap, and token redaction in errors and when the client is printed (#18).
- Reviewer rule: counts required reviewers whose latest standing review approves the PR head, rejects stale approvals with both SHAs, and excludes the PR author when configured (#19).
- `spec/agent-work-v0.schema.json` and `internal/predicate`: predicate types and `Validate`, which checks a Statement against the schema, rejects duplicate JSON member names, endedAt before startedAt and unclean paths, and accepts unknown fields (#5).
- `docs/threat-model.md` (assets, actors, trust assumptions, ten non-proofs with mitigations, residual risk), `SECURITY.md` with a private reporting channel, a README with the "What this does not prove" list, and `scripts/overclaim-check.sh`, a wording audit run by `scripts/check.sh` (#11).
