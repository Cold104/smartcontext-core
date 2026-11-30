# SmartContext Core

[![ci](https://github.com/Cold104/smartcontext-core/actions/workflows/ci.yml/badge.svg)](https://github.com/Cold104/smartcontext-core/actions/workflows/ci.yml)
[![License: Apache-2.0](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)

A local MCP server that gives coding agents **only the skills and rules they
need for the current task**, under a token budget, laid out so provider prompt
caches keep hitting.

It works with any MCP host that can launch a stdio server: Cursor, Claude Code,
Codex, and others. It runs as a single Go binary: no ports, no background daemon, and no network
access. Core never sends data anywhere.

## What it does

- **Finds your skills and rules.** Scans workspace roots (`.cursor/skills`,
  `.claude/skills`, and similar) for `SKILL.md` / `RULE.md` files.
- **Picks the relevant ones.** Ranks them against the task (IDF ranking, OS
  awareness, stopword and noise filtering) and keeps the top results.
- **Packs them under a budget.** Budget tiers trim the pack to a token limit
  instead of failing.
- **Keeps the prompt cache warm.** `pack_context` returns two blocks:

  | Field | Contents | Host should |
  |-------|----------|-------------|
  | `markdown_stable` | Skill and rule bodies | Inject once; re-inject only when `selected_names` changes |
  | `markdown_dynamic` | Task and session details | Replace every turn |

  When the selected skills and their contents are unchanged, Core reuses the
  previous stable bytes exactly, so the provider's prefix cache is not broken. See
  [docs/PREFIX_CACHE_PACK.md](docs/PREFIX_CACHE_PACK.md).
- **Keeps the selection steady mid-task.** Sticky selection stops skills from
  flapping in and out as the task wording drifts.
- **Moves large tool output out of context.** `offload_tool_result` writes big
  tool results to disk and returns a path plus a short preview (observation
  masking). See [docs/TOOL_RESULT_OFFLOAD.md](docs/TOOL_RESULT_OFFLOAD.md).
- **Scrubs secrets.** High-confidence secret patterns are redacted at pack time,
  and prompt-injection markers are flagged.

SmartContext packs **skills and rules**. It is not a source-code compressor or
a replacement for your editor's codebase index.

## Install

**Prebuilt binaries:** download the archive for your OS from
[Releases](https://github.com/Cold104/smartcontext-core/releases) and put
`smartcontext` (or `smartcontext.exe`) somewhere on disk.

**With Go (1.27+):**

```bash
go install github.com/Cold104/smartcontext-core/cmd/smartcontext@latest
```

On Windows, build with the GUI subsystem so GUI hosts don't flash a console
window (stdio MCP still works):

```powershell
go install -ldflags="-H windowsgui" github.com/Cold104/smartcontext-core/cmd/smartcontext@latest
```

**From source:**

```bash
git clone https://github.com/Cold104/smartcontext-core.git
cd smartcontext-core
go build -o smartcontext ./cmd/smartcontext          # Linux / macOS
go build -ldflags="-H windowsgui" -o smartcontext.exe ./cmd/smartcontext   # Windows
./smartcontext version
```

## Connect it to your agent

Always use the absolute path to the binary and the single argument `mcp`. Set
`SMARTCONTEXT_WORKSPACE_ROOTS` to your project folder. Many hosts start MCP
servers from your home directory, and without this Core only sees home-level
skill folders.

**Cursor:** `~/.cursor/mcp.json` (global) or `<project>/.cursor/mcp.json`:

```json
{
  "mcpServers": {
    "smartcontext": {
      "command": "/absolute/path/to/smartcontext",
      "args": ["mcp"],
      "env": { "SMARTCONTEXT_WORKSPACE_ROOTS": "/absolute/path/to/your/project" }
    }
  }
}
```

**Claude Code:**

```bash
claude mcp add smartcontext --env SMARTCONTEXT_WORKSPACE_ROOTS=/absolute/path/to/your/project -- /absolute/path/to/smartcontext mcp
```

**Codex CLI:** `~/.codex/config.toml`:

```toml
[mcp_servers.smartcontext]
command = "/absolute/path/to/smartcontext"
args = ["mcp"]
env = { SMARTCONTEXT_WORKSPACE_ROOTS = "/absolute/path/to/your/project" }
```

**Other MCP hosts:** launch `smartcontext mcp` as a stdio server. Don't wrap
it in `.bat`, `.cmd`, or `powershell -c` on Windows; point the host at the
binary directly.

More detail: [docs/CURSOR_MCP_QUICKSTART.md](docs/CURSOR_MCP_QUICKSTART.md) and
[docs/SKILL_ROOT_DISCOVERY.md](docs/SKILL_ROOT_DISCOVERY.md).

## MCP tools

| Tool | Purpose |
|------|---------|
| `pack_context` | Discover, rank, budget, scrub, and pack skills/rules for a task. Returns `markdown_stable` + `markdown_dynamic` (or JSON with `format=json`). |
| `discover_skills` | Read-only: resolved roots, host summary, and skill names. Warns when the server's working directory is your home folder. |
| `host_info` | Read-only: full host snapshot plus root-resolution diagnostics. |
| `session_start` | Catalog changes since the last session, plus pending refine proposals. |
| `skills_refine_list` | List refine-queue proposals. |
| `offload_tool_result` | Store a large tool result on disk; return its path and a preview. |

## Configuration

| Variable | Effect |
|----------|--------|
| `SMARTCONTEXT_WORKSPACE_ROOTS` | Project folder(s) to scan; semicolon-separated. Recommended. |
| `SMARTCONTEXT_SKILL_ROOTS` | Exact skill trees to scan (overrides discovery). |
| `SMARTCONTEXT_HOME` | State folder (default `~/.smartcontext`): sticky state, telemetry, offloaded results. |
| `SMARTCONTEXT_OFFLOAD` | Set to `0`/`off` to disable tool-result offload (on by default). |
| `SMARTCONTEXT_STICKY_TTL` | How long sticky selections survive task rewording (default `30m`; `0` = same task only). |
| `SMARTCONTEXT_TELEMETRY_DIR` | Folder for local telemetry (`events.jsonl`). Default `<SMARTCONTEXT_HOME>/telemetry`. |
| `SMARTCONTEXT_LIFECYCLE` | Set to `0`/`off` to disable lifecycle features, including telemetry. |

Telemetry stays on your machine: aggregate JSONL (`events.jsonl`) in
`~/.smartcontext/telemetry/`, or in the folder you set with
`SMARTCONTEXT_TELEMETRY_DIR`. It contains no task text, skill bodies, or home
paths, and Core never uploads it. Point your own tools at that file if you want
dashboards. See
[docs/TELEMETRY_CONTRACT.md](docs/TELEMETRY_CONTRACT.md).

## Documentation

- [Prompt-cache aligned packs](docs/PREFIX_CACHE_PACK.md)
- [Budget tiers](docs/BUDGET_TIERS.md)
- [Skill root discovery](docs/SKILL_ROOT_DISCOVERY.md)
- [Skill and rule format](docs/SKILL_RULE_FORMAT.md)
- [Tool-result offload](docs/TOOL_RESULT_OFFLOAD.md)
- [Lifecycle](docs/LIFECYCLE.md) · [Host info](docs/HOST_INFO.md)
- [Latency budgets](docs/LATENCY.md) · [IPC overhead](docs/IPC_OVERHEAD.md)
- [Telemetry contract](docs/TELEMETRY_CONTRACT.md)

## Development

```bash
go test ./...
go vet ./...
```

On Windows, `scripts/run_mcp_smoke.ps1` runs an end-to-end MCP smoke test, and
`go run ./scripts/spawn_noflash_probe.go` checks that no console window appears.

```
cmd/smartcontext/   main: mcp | version | help
mcp/                stdio MCP server (official go-sdk)
lifecycle/          triage, aliases, telemetry, session, refine list, offload
core/               roots, discovery, catalog, IDF rank, budget, scrub
core/ast/           Filter interface (stub)
winproc/            Windows console handling
eval/, scripts/     evaluation harnesses and smoke tools
baseline/           starter skill/rule scaffolding
docs/               design and usage docs
```

## SmartContext Pro

A commercial edition, SmartContext Pro, builds on this module and adds features
that are not part of Core. Core is complete on its own and stays Apache-2.0.

## Contributing and security

- [CONTRIBUTING.md](CONTRIBUTING.md)
- [SECURITY.md](SECURITY.md): report vulnerabilities privately, not in public
  issues.
- [CHANGELOG.md](CHANGELOG.md)

## License

Apache License 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
