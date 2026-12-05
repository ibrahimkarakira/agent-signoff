---
title: Predicate versioning policy
---

# Predicate versioning policy

This page applies to every predicate type this project publishes under
`https://ibrahimkarakira.github.io/agent-signoff/predicate/`. The Type URI of a
predicate is the address of its specification, and the same address plus
`.schema.json` is its JSON Schema. The repository's `docs/` folder holds the
GitHub Pages copies of both; the URIs resolve once Pages publishes `docs/`
from `main`. A test in `internal/predicate` fails when the
copies there drift from `spec/`.

## v0: drafts may break

- Every 0.x draft of a predicate shares the `/v0` Type URI. A new draft may
  rename, remove or change the meaning of fields without a new URI.
- The page at a `/v0` URI always shows the latest draft. Older drafts stay
  readable in the git history of `spec/`, under the release tag that shipped
  them.
- Producers write the exact draft in the required `predicate.specVersion`
  field. Consumers reject a `specVersion` they do not support and never read
  a predicate under the rules of another draft.

This deviates from the in-toto
[versioning rules](https://github.com/in-toto/attestation/blob/main/spec/versioning.md),
which give each 0.X version its own Type URI.

## v1 and later: the in-toto rules apply

- The Type URI carries the major version only (`/v1`, `/v2`).
- A minor or patch version keeps the URI. It may only add optional fields whose
  absence has no meaning, so a message parses the same under any version with
  the same major number.
- Any backwards incompatible change, including a changed meaning of an
  existing field, takes a new major version and a new Type URI.
- A published major-version URI and its schema stay served and are not
  changed in incompatible ways. Consumers treat the URI as an opaque string.
