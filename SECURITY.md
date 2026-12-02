# Security policy

## Reporting a vulnerability

Report vulnerabilities privately through GitHub private vulnerability
reporting:
<https://github.com/ibrahimkarakira/agent-signoff/security/advisories/new>
(or the "Report a vulnerability" button on the repository's Security tab).

Do not open a public issue, pull request or discussion for a vulnerability.

Please include:

- what an attacker can do, for example make a false claim verify or make
  `signoff` accept a bundle it should reject;
- the version or commit you tested;
- the smallest steps, files or bundle that reproduce it. Use synthetic data,
  not real keys, tokens or transcripts.

This is a personal open-source project maintained by Ibrahim Karakira in his
own time, so there is no response-time commitment. Reports are acknowledged
in the advisory thread, fixed on the latest release, and credited in the
advisory unless you ask not to be named.

## Supported versions

Only the latest release receives fixes. There is no release yet; until then,
fixes land on `main`.

## Scope

In scope: the `signoff` CLI, the predicate specification and schema in
`spec/`, and the documented verification steps.

Not vulnerabilities: the limits listed as non-proofs NP1 to NP10 in
[docs/threat-model.md](docs/threat-model.md). A way around one of the
mitigations listed there is in scope.

Vulnerabilities in Sigstore, cosign, in-toto or GitHub belong to those
projects; report them upstream.
