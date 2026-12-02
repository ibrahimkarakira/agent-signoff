# Threat model

Version 1 (2026-12-03). This page says what an `agent-signoff` result proves,
what it does not prove, and who has to be trusted for either to hold. Read the
non-proofs before you rely on a result.

Status: this describes the v0 design. The predicate schema, the policy file
and the reviewer rule exist today; signing, `signoff verify` and
`signoff check-pr` arrive in later releases. Where this page names a check
that does not exist yet, the check is planned, not shipped.

In this project "verified" always means one thing: the signature and the
subject digest verify, and the policy checks pass. It never means "the agent
did this".

## Scope

In scope: one commit, one Sigstore bundle holding a DSSE envelope with an
in-toto Statement v1 whose predicate is
[`agent-work/v0`](../spec/agent-work-v0.md), the policy file
[`signoff.yml`](policy.md), and the reviews GitHub reports for the pull
request that contains the commit.

Out of scope: the build of anything produced from the commit (that is what
[SLSA provenance](https://slsa.dev/spec/v1.1/threats) covers), the security
of the agent itself, and the security of Sigstore's public services, which
has its own [threat model](https://docs.sigstore.dev/about/threat-model/).

## Assets

| Asset | Why it matters |
|---|---|
| Signing key, or the CI workflow identity used for keyless signing | Whoever holds it can make any claim and have it verify. |
| The commit object | The attestation's subject. A changed commit no longer matches. |
| The predicate (agent, model, session, input digests, policy digest) | The claims a consumer acts on. |
| `signoff.yml` at the pull request base | Decides which signers, agents and reviewers are accepted. |
| Sigstore bundle under `.signoff/bundles/` | The only place the signature and its verification material live. |
| Transcript and instruction files | Only their digests are recorded; the files stay with the signer. |

## Actors

| Actor | Can | Trusted for |
|---|---|---|
| Developer who runs the agent | Run the agent, edit code, run `signoff attest` with a local key | Nothing the verifier cannot check. Local claims are self-reported. |
| Coding agent | Write code and commit inside the session | Nothing. Its behaviour is not observed (NP10). |
| CI workflow that signs keyless | Sign with the workflow identity Fulcio certifies | The claims it signs, as far as the workflow definition is trusted. |
| Reviewer | Approve or request changes on GitHub | Clicking approve on the head commit (NP5). |
| Repository admin | Change branch protection, Actions settings and the policy | Not bypassing the check (NP9). |
| Verifier (`signoff verify`, stock `cosign`) | Check signatures, subjects and policy | Running unmodified code with the right trust root. |
| GitHub | Serve pull requests, commits and reviews over the REST API | Reporting reviews truthfully at check time. |
| Sigstore (Fulcio, Rekor, timestamp authority) | Issue certificates, log entries and timestamps | See the trust assumptions below. |
| Outside attacker | Push to forks, open pull requests, steal keys or tokens | Nothing. |

## Trust assumptions

1. The verifier is given the right trust material: the pinned public key for
   local-key mode, or the expected certificate identity and OIDC issuer for
   keyless mode, plus a current Sigstore trusted root.
2. For keyless signing, the OIDC issuer and Fulcio issue a certificate only to
   the identity that authenticated. Sigstore's threat model states this holds
   only while the identity provider and the account are not compromised, and
   that misuse is detectable only if someone monitors the logs.
3. GitHub reports pull request commits and reviews correctly when the check
   runs.
4. Branch protection requires the `signoff check-pr` check, and the policy
   file is read from the pull request base, not from the head.
5. SHA-256 and the signature algorithms used by Sigstore hold.

If one of these fails, a passing result may be false.

## What a passing result proves

- The holder of signing key K, or the CI workflow identity W for keyless
  signing, asserted this predicate about this exact commit object. Changing
  the commit or the predicate afterwards breaks verification (DSSE signature
  plus subject digest). This is the envelope and subject check of the in-toto
  [validation model](https://github.com/in-toto/attestation/blob/main/docs/validation.md).
- With a transparency-log entry or an RFC 3161 timestamp in the bundle, the
  assertion existed no later than the logged time.
- The policy digest in the predicate equals the digest of the policy file the
  checker was given, so a later policy edit is detectable.
- GitHub reported an approval by a required reviewer on the pull request head
  at check time.

Nothing else.

## What it does NOT prove

### NP1. That the named agent or model produced the code

The claims are self-reported by whatever process ran `signoff attest`. A
developer can attest "agent X" for code they typed, or leave out an
attestation for code an agent wrote. The absence of an attestation is not
proof of human authorship.

Mitigation: `evidence.level` is always `self-reported` in v0 and consumers
reject any other value; reports list unattested commits instead of hiding
them.

### NP2. That the transcript or inputs are real

The predicate holds the digest of the transcript and of each instruction file,
not the files. A digest proves the signer had a file with that hash, not that
the file records what happened.

Mitigation: keep the transcript if you need to audit it later; the digest then
shows it was not swapped after signing.

### NP3. Anything beyond self-attestation when the agent runs locally

On a developer machine, the machine, the hook and the key are all controlled
by the person being audited. A compromised or dishonest local environment can
forge any claim and sign it with a valid key.

Mitigation is organisational, not cryptographic: accept keyless signatures
only from a pinned CI workflow, set key custody rules, and treat local
attestations as self-reported evidence.

### NP4. That the code was not edited after the agent finished

The subject is the final commit. The record says nothing about which lines
the agent wrote. Per-line authorship is out of scope.

Mitigation: keep agent commits small and separate from human follow-up
commits, so each commit's attestation describes one session.

### NP5. That the review was competent or real

A GitHub approval is a click on a pull request head. The reviewer's identity
comes from the GitHub API at check time, so it is trusted to GitHub, and until
a signed `agent-review/v0` type exists this project does not sign it.

Mitigation: the reviewer rule ignores approvals of an older head and, when the
policy says so, approvals by the pull request author.

### NP6. That the attestation survives a squash or rebase

Attestations bind commit objects. A squash merge creates a new commit with no
attestation. The check runs on the pull request commits before the merge;
re-attesting the merge commit in CI is planned for v1.0.

Mitigation: run the check as a required status before merge.

### NP7. Privacy of the transparency log

Keyless signing writes the workflow identity, and with it the repository path,
to the public Rekor log. A private repository must either use local-key mode
with `tlog: false` or accept that leak.

Mitigation: `require.tlog: false` in `signoff.yml` for private or offline
repositories.

### NP8. Safety after a key compromise

A leaked local key can sign forgeries until it is removed from `signoff.yml`.
A timestamp helps date older signatures, but this project ships no revocation
list.

Mitigation: prefer keyless signing from CI; rotate a leaked key by removing it
from the policy at the base branch, and re-check open pull requests.

### NP9. That the check cannot be bypassed at the platform level

A user with admin rights can disable the Action, change branch protection or
edit the policy in the same pull request. The policy digest binds to the
policy at the pull request base, and branch protection must require the
check. Nothing inside the Action can enforce that.

Mitigation: require the check in branch protection and restrict who can
administer the repository. Audit those settings separately.

### NP10. That the agent behaved

The record says a session happened. It does not say the agent resisted prompt
injection, followed its instructions or stayed inside its permissions.

Mitigation: none here. Use review, sandboxing and agent permission controls.

## Mapping to SLSA threats

The [SLSA v1.1 threat list](https://slsa.dev/spec/v1.1/threats) splits source
threats into (A) producer, (B) modifying the source and (C) source code
management. The reviewer check is a control for (B1) "submit change without
review": a required reviewer other than the author must approve the head.
It does not detect one person approving through a second account, and it does
not address (A), (C) or any build, distribution or usage threat.

## Residual risk

After every mitigation above, these remain:

- A signer who controls the key can still sign false claims (NP1, NP3).
- A compromised identity provider account or workflow can produce keyless
  signatures that verify, detectable only by monitoring the logs.
- The review signal is only as strong as GitHub's account security and the
  reviewer's attention (NP5).
- Admins can switch the check off (NP9).
- Agent misbehaviour inside a session is not recorded (NP10).

## Reporting a weakness

Report a way to make a false claim verify through the private channel in
[SECURITY.md](../SECURITY.md), not in a public issue.
