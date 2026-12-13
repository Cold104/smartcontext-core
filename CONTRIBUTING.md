# Contributing to SmartContext Core

Thanks for your interest in SmartContext Core, the Go MCP skill/rule packer.

## Scope

Contributions are welcome for:

- The stdio MCP server and its tools (`pack_context`, `discover_skills`,
  `host_info`, `session_start`, `skills_refine_list`, `offload_tool_result`)
- Skill/rule discovery, ranking, budgets, sticky selection, and scrubbing
- Prompt-cache aligned `markdown_stable` / `markdown_dynamic` behavior
- Tool-result offload
- Local telemetry
- Tests, benchmarks, evaluation harnesses, docs, and baseline skills

Some features belong to the commercial SmartContext Pro edition and won't be
accepted into Core: skill authoring/harvest, self-learning loops, and
orchestration. If you're unsure whether an idea fits, open an issue first.

## Development

Requires Go 1.27+.

```bash
go test ./...
go vet ./...
gofmt -l .
```

On Windows, `scripts/run_mcp_smoke.ps1` runs an end-to-end MCP smoke test.

## Pull requests

1. Keep PRs focused, and add tests for behavior changes.
2. Run `gofmt`, `go vet`, and `go test ./...` before pushing. CI runs all three
   on Linux and Windows.
3. Never add raw task text, skill bodies, or home-directory paths to telemetry
   events.
4. Update `CHANGELOG.md` under `[Unreleased]` for user-visible changes.

## License

By contributing, you agree that your contributions are licensed under the
Apache License 2.0 (see [LICENSE](LICENSE) and [NOTICE](NOTICE)).

## Security

Please don't report vulnerabilities in public issues. See
[SECURITY.md](SECURITY.md).
