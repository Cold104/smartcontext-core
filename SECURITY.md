# Security Policy

## Reporting a vulnerability

Please **do not** open a public issue for security problems.

Report privately through GitHub:
**[Report a vulnerability](https://github.com/Cold104/smartcontext-core/security/advisories/new)**
(Security tab → Advisories → Report a vulnerability).

Please include:

1. The affected version (`smartcontext version`) and OS.
2. The affected tool or component (for example `pack_context`, discovery, scrub,
   offload).
3. Reproduction steps using **synthetic** secrets only (for example AWS's
   documented `AKIA...EXAMPLE` test keys). Redact real credentials from logs
   and packs.

You should get an acknowledgement within 7 days. Fixes are released as patch
versions and noted in [CHANGELOG.md](CHANGELOG.md).

## Supported versions

Only the latest release receives security fixes.

## Security controls in Core

SmartContext Core builds token-budgeted context packs from local skill and rule
files. Its controls follow least-privilege principles for context. They are
aligned with Zero Trust *principles* (NIST SP 800-207), but Core is not a
complete Zero Trust architecture.

- **Task-ranked selection:** only the top relevant catalog entries enter a pack.
- **Token budgets:** packs truncate instead of growing without bound.
- **Root allowlists:** only configured workspace/skill roots are scanned. Don't
  configure untrusted folders as roots.
- **Pack-time secret redaction (on by default):** high-confidence secret
  patterns are replaced with placeholders. Prompt-injection markers are flagged
  in the pack's report but not removed.
- **Provenance:** included bodies record path, hash, and length where applicable.
- **Telemetry:** local JSONL aggregates only, with no task text, skill bodies,
  or home paths, written to `SMARTCONTEXT_TELEMETRY_DIR` or
  `~/.smartcontext/telemetry/`. Core has no upload code.
- **No network:** the MCP server uses stdio only, opens no ports, and makes no
  outbound connections. A test fails the build if any Core package imports
  `net` or `net/*`.

## Trust boundaries

| Zone | Access |
|------|--------|
| Skill/rule roots | Read-only to Core |
| `SMARTCONTEXT_HOME` (default `~/.smartcontext`) | Core writes sticky state, telemetry, and offloaded tool results here |
| MCP host | Receives pack output; decides what enters the model's context |

Skill files are treated as untrusted text. Injection markers are reported, but
a host that injects packs into a model is still responsible for deciding how far
to trust that content.

## References

- NIST SP 800-207, Zero Trust Architecture: https://doi.org/10.6028/NIST.SP.800-207
- NIST SP 800-218, SSDF 1.1: https://doi.org/10.6028/NIST.SP.800-218
- OWASP Top 10 for LLM Applications 2025: https://genai.owasp.org/llm-top-10/
