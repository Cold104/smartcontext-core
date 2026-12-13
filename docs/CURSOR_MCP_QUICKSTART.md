# Cursor MCP quickstart (stdio)

SmartContext Core is an MCP server over **stdio**. Cursor launches the binary
directly — **no ports, no HTTP daemon, no wrapper scripts**.

## 1. Install the binary

**From GitHub Releases:** download the archive for your platform from
https://github.com/Cold104/smartcontext-core/releases and extract
`smartcontext` (or `smartcontext.exe`).

**With Go (1.27+):**

```bash
go install github.com/Cold104/smartcontext-core/cmd/smartcontext@latest
# Windows: avoid a console flash under GUI hosts
go install -ldflags="-H windowsgui" github.com/Cold104/smartcontext-core/cmd/smartcontext@latest
```

**From source:**

```powershell
# Windows: GUI subsystem avoids a console flash under Cursor
go build -ldflags="-H windowsgui" -o smartcontext.exe ./cmd/smartcontext
# Linux / macOS:
# go build -o smartcontext ./cmd/smartcontext
```

## 2. Wire Cursor `mcp.json`

Put the absolute path to the binary in `command`, with `args: ["mcp"]`.
Reload MCP / restart Cursor after changes.

**User global:** `~/.cursor/mcp.json` (Windows: `%USERPROFILE%\.cursor\mcp.json`)  
**Project local:** `<workspace>/.cursor/mcp.json`

```json
{
  "mcpServers": {
    "smartcontext": {
      "command": "/absolute/path/to/smartcontext",
      "args": ["mcp"],
      "env": {
        "SMARTCONTEXT_WORKSPACE_ROOTS": "/absolute/path/to/your/project"
      }
    }
  }
}
```

Windows example:

```json
{
  "mcpServers": {
    "smartcontext": {
      "command": "C:\\Users\\you\\.local\\bin\\smartcontext.exe",
      "args": ["mcp"],
      "env": {
        "SMARTCONTEXT_WORKSPACE_ROOTS": "C:\\Users\\you\\Projects\\myapp"
      }
    }
  }
}
```

### Rules

| Do | Don't |
|----|--------|
| Point `command` at the binary | Use `.bat` / `.cmd` / `powershell -c` wrappers |
| Pass `args: ["mcp"]` only | Open TCP ports or run a background daemon |
| Set `SMARTCONTEXT_WORKSPACE_ROOTS` when Cursor cwd is `$HOME` | Rely on home-only skill dirs for project work |

See [`SKILL_ROOT_DISCOVERY.md`](SKILL_ROOT_DISCOVERY.md) for root resolution and
cwd-is-home warnings.

## 3. Smoke check

```bash
smartcontext version
# Leaves process waiting on stdio (Ctrl+C to stop):
smartcontext mcp
```

In Cursor, call `discover_skills` or `host_info` once after reload.

## Prompt-Cache Aligned hosts

Pin `markdown_stable` across turns; mutate `markdown_dynamic` per turn.
Details: [`PREFIX_CACHE_PACK.md`](PREFIX_CACHE_PACK.md).

## Release automation

Pushing a `v*` tag runs [`.github/workflows/release.yml`](../.github/workflows/release.yml),
which builds Linux, macOS, and Windows binaries and attaches them to a GitHub
Release.
