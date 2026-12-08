# Policy file (`signoff.yml`)

A policy file states who may sign, which agents are accepted, what every agent
commit must carry and how many humans must approve. It is a small declarative
file, not a policy language.

Check a file:

```sh
signoff policy lint signoff.yml
signoff policy lint --strict signoff.yml   # warnings fail too
```

`policy lint` parses the file (see [Parsing rules](#parsing-rules)), then
applies the [lint rules](#lint-rules) for settings that are valid but weak.
Each finding is one line, `<file>: <severity> <rule>: <message>`; a clean file
prints `policy ok: <file>`.

Exit codes: `0` the file is valid and has no error findings (warnings are
allowed unless `--strict`), `1` the file is invalid, has an error finding, or
has a warning with `--strict`, `2` usage error or unreadable file.

Evaluating a policy against attestations and pull requests comes in later
releases; the reviewer part of that evaluation is described in
[Reviewer rule](#reviewer-rule).

## Example

The names below are invented.

```yaml
version: 1
signers:                      # who may sign attestations
  - keyless:
      issuer: https://token.actions.githubusercontent.com
      identity_regexp: '^https://github\.com/example-org/example-repo/\.github/workflows/attest\.yml@refs/heads/main$'
  - key: keys/team.pub        # local-key mode
agents:
  allow:
    - name: claude-code
    - name: codex
require:
  attestation: every-agent-commit
  policy_digest: true
  tlog: true
reviewers:
  required: [priya-example, marcus-example]
  min_approvals: 1
  author_may_not_approve: true
```

## Keys

| Key | Type | Meaning |
|---|---|---|
| `version` | integer, required | Policy format version. Only `1` is accepted. |
| `signers[]` | list | Identities allowed to sign attestations. Each entry has exactly one of `keyless` or `key`. |
| `signers[].keyless.issuer` | string, required | OIDC issuer of a Sigstore keyless certificate. |
| `signers[].keyless.identity_regexp` | string, required | Regular expression (Go RE2 syntax) the whole certificate identity must match. It must be anchored as `^...$`. |
| `signers[].key` | string, non-empty | Path to a local public key. A blank or whitespace-only value counts as unset. |
| `agents.allow[].name` | string, non-empty | An agent whose attestations are accepted. Surrounding whitespace is trimmed; each name is listed once (names are case-sensitive). |
| `require.attestation` | string, required | Which commits must carry a verifying attestation. The only accepted value is `every-agent-commit`. Unattested commits are listed, never hidden. |
| `require.policy_digest` | boolean, required | The attestation must record the sha256 of this file at the PR base. |
| `require.tlog` | boolean, required | Require a transparency-log entry. Use `false` for private or offline repositories. |
| `reviewers.required` | list of logins | Reviewers whose approval counts. Each login is non-empty and listed once. |
| `reviewers.min_approvals` | integer | How many of `required` must approve. |
| `reviewers.author_may_not_approve` | boolean, required when `required` is not empty | The PR author's own approval does not count. |

## Parsing rules

The parser is strict, so a typo or an omitted key cannot silently switch a check off:

- An unknown key is an error, reported with its line number (`line 4: field tlogs not found`).
- A key repeated in the same mapping is an error.
- The file must hold exactly one YAML document; a second `---` document is an error.
- `version` must be present and equal to `1`. An omitted key and `version: 0` are reported differently.
- `reviewers.min_approvals` must not be negative, and must be at least `1` when `reviewers.required` is not empty, and must not exceed the length of `reviewers.required`. With no `required` list, `min_approvals` must be `0` (or omitted): no reviewer approval is required.
- `reviewers.required` must not hold an empty login or the same login twice, so `min_approvals` is always compared against distinct reviewers. Logins are compared case-insensitively, as GitHub treats them (`[Priya-Example, priya-example]` is a duplicate), and surrounding whitespace is trimmed.
- When `reviewers.required` is not empty, `reviewers.author_may_not_approve` must be written out as `true` or `false`: an omitted key is an error, not a silent `false` that would let the PR author approve their own PR.
- Each `signers[]` entry sets exactly one of `keyless` or `key`; an empty entry (`- {}`) or one with both is an error naming its index (`signers[0]`).
- A `keyless` entry needs a non-empty `issuer` and `identity_regexp`. The regexp must compile and must be anchored to the whole identity: the pattern is a sequence that starts with `^` and ends with `$`. Write alternatives as `^(?:a|b)$`; `^a|b$`, `^a\$` (a literal dollar) and `(?m)^a$` are rejected because they can match part of an identity.
- The `require` block is mandatory. `require.attestation` must be `every-agent-commit`; any other value, including a misspelling, is an error. `require.policy_digest` and `require.tlog` must each be written out as `true` or `false`: an omitted key is an error, not a silent `false`.
- The parser does not require `signers` or `agents.allow` to be present; an empty `agents.allow` is a lint error (`no-agents`).

## Lint rules

These rules flag a policy that parses but protects less than it appears to.
`testdata/policy/lint/` holds one fixture per rule.

| Rule | Severity | Triggers on | Why |
|---|---|---|---|
| `signer-wildcard` | error | a `keyless.identity_regexp` that can end in a run of two or more of nearly any character (`.*`, `.+`, `.{0,}`, `.{0,500}`, `.{2}`, `[\s\S]*`, `\S*`, `[^/]+`, `..`); a single `.` or optional `.?` is not flagged | The identity is the signing workflow and ref. A trailing wildcard accepts any workflow, branch or tag under that prefix, including one added by anyone who can push to a repository under that prefix. Workflows on a pull request from a fork get a read-only `GITHUB_TOKEN` ([Events that trigger workflows](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#workflows-in-forked-repositories)); only private repositories have a setting, *Send write tokens to workflows from pull requests*, that changes this ([Managing GitHub Actions settings for a repository](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/enabling-features-for-your-repository/managing-github-actions-settings-for-a-repository#enabling-workflows-for-forks-of-private-repositories)). [UNCLEAR] GitHub's OIDC docs do not say whether a fork pull request can request the `id-token: write` permission keyless signing needs, so do not rely on forks being unable to sign. Pin the full identity, as cosign's `--certificate-identity` does ([Sigstore: verifying signatures](https://docs.sigstore.dev/cosign/verifying/verify/)). The check reads the regexp's meaning, not its spelling: groups and alternatives are inspected, and trailing parts that can match nothing (`x?`, `()`, `\b`) are skipped, so `^(prefix/.*)$`, `^(?:a\|.*)$` and `^prefix/.*x?$` are all detected. One more any-character after the wildcard does not hide it (`^prefix/.*.$`, `^prefix/.+\S$`), and a repeat counts when any path through it takes an any-character (`^prefix/(?:..)+$`, `^prefix/(?:.\|..)*$`, `^prefix/(?:.x?)*$`). Known limit: a wildcard in the middle, such as `^https://github\.com/org/.*/\.github/workflows/x\.yml@refs/heads/main$` (any repository in the org), is not flagged; review such patterns by hand. |
| `identity-unanchored` | error | a `keyless.identity_regexp` not anchored as `^...$` | An unanchored pattern matches any identity that contains it. Enforced by the parser, so the finding is reported as a parse error with this rule name. |
| `no-agents` | error | `agents.allow` absent or empty | No agent's attestation can be accepted, so the policy cannot pass for agent work. |
| `tlog-off` | warning | `require.tlog: false` | Signatures are not checked against a transparency log, so a signature cannot be audited publicly. Expected for private or offline repositories. |
| `no-reviewers` | warning | `reviewers.required` absent or empty | Agent work can merge with no human approval. |
| `author-may-approve` | warning | `reviewers.author_may_not_approve: false` | The PR author's own approval counts towards `min_approvals`. |

## Reviewer rule

The `reviewers` block is checked against the pull request's reviews, read from
[List reviews for a pull request](https://docs.github.com/en/rest/pulls/reviews#list-reviews-for-a-pull-request)
in the chronological order GitHub returns them.

- Each user's standing is their latest `APPROVED` or `CHANGES_REQUESTED` review.
  `COMMENTED` and `PENDING` reviews do not change it, as on GitHub.
- A `DISMISSED` review clears that user's standing; an approval given before a
  dismissal does not come back.
- A required reviewer counts only when their standing is `APPROVED` and the
  review's `commit_id` equals the PR head SHA. An approval of an older head is
  stale.
- With `author_may_not_approve: true`, a required reviewer who is the PR author
  never counts. Logins are compared case-insensitively. If the PR author is
  unknown (the API returns no user), the rule fails rather than letting the
  author check pass by default.
- The rule passes when at least `min_approvals` required reviewers count. With
  `min_approvals: 0` it always passes.

| Review sequence (one required reviewer, `min_approvals: 1`) | Result | Message names |
|---|---|---|
| approve, then the approval is dismissed | fail | the reviewer: "has not approved" |
| approve on an older head, then a new commit is pushed | fail | the reviewer, the approved SHA and the head SHA |
| comment only | fail | the reviewer: "has not approved" |
| approve, then request changes | fail | the reviewer: "requested changes" |
| approve, then comment | pass | |

A failing result ends with `N of M required approvals on head <sha>`.
