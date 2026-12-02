# agent-signoff

Signed provenance for commits made with AI coding agents, using stock
standards: an in-toto Statement in a DSSE envelope inside a Sigstore bundle.
No server, no storage platform.

> Status: pre-release. Nothing is released yet; the predicate draft is in
> [spec/](spec/README.md) and the policy file in [docs/policy.md](docs/policy.md).

## What this does not prove

Read this before anything else.

- It does not prove that the named agent or model produced the code. The record is self-reported by whoever signs it.
- It does not prove the transcript or inputs are real; only a digest is recorded.
- On a developer machine, the machine, the hook and the key are controlled by the person being audited.
- It does not say which lines an agent wrote, or that nothing was edited afterwards.
- A GitHub approval is a click; it is not proof the reviewer read the change.
- Keyless signing writes the workflow identity to the public Sigstore transparency log.

All ten non-proofs, the trust assumptions and the mitigations:
[docs/threat-model.md](docs/threat-model.md).

## Security

Report vulnerabilities privately; see [SECURITY.md](SECURITY.md).

## Licence

Code: Apache-2.0 ([LICENSE](LICENSE)). Prose in `docs/` and `spec/`:
[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/).
