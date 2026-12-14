package mcp_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Cold104/smartcontext-core/core"
	smcp "github.com/Cold104/smartcontext-core/mcp"
)

// PreparePack sees the request before packing and its edits take effect.
func TestPreparePackAdjustsRequest(t *testing.T) {
	var seen core.PackRequest
	res := callPack(t, map[string]any{"task": "docker", "budget_tokens": 2000},
		smcp.ServerOptions{PreparePack: func(req *core.PackRequest) error {
			seen = *req
			req.ExcludeNames = append(req.ExcludeNames, "docker-ops")
			return nil
		}})
	if res.IsError {
		t.Fatalf("unexpected error: %+v", res)
	}
	if seen.Task != "docker" || seen.BudgetTokens != 2000 {
		t.Fatalf("hook saw %+v", seen)
	}
	if text := res.Content[0].(*mcp.TextContent).Text; strings.Contains(text, `"name": "docker-ops"`) {
		t.Fatalf("excluded skill was packed:\n%s", text)
	}
}

// A PreparePack error rejects the call before any lifecycle state changes:
// clear_sticky is not applied and no telemetry is written.
func TestPreparePackErrorRejectsWithoutSideEffects(t *testing.T) {
	res := callPack(t, map[string]any{"task": "docker", "clear_sticky": true},
		smcp.ServerOptions{PreparePack: func(*core.PackRequest) error {
			return errors.New("denied by policy")
		}})
	if !res.IsError {
		t.Fatal("want isError")
	}
	if text := res.Content[0].(*mcp.TextContent).Text; !strings.Contains(text, "denied by policy") {
		t.Fatalf("error text: %q", text)
	}
	home := os.Getenv("SMARTCONTEXT_HOME")
	if _, err := os.Stat(filepath.Join(home, "telemetry", "events.jsonl")); err == nil {
		t.Fatal("rejected pack wrote telemetry")
	}
}
