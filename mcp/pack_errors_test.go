package mcp_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Cold104/smartcontext-core/core"
	smcp "github.com/Cold104/smartcontext-core/mcp"
)

func callPack(t *testing.T, args map[string]any, opts ...smcp.ServerOptions) *mcp.CallToolResult {
	t.Helper()
	t.Setenv("SMARTCONTEXT_HOME", t.TempDir())
	root := filepath.Join(filepath.Dir(t.TempDir()), "skills") // same path for every call in one test
	dir := filepath.Join(root, "docker-ops")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: docker-ops\ndescription: docker\n---\nb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SMARTCONTEXT_SKILL_ROOTS", root)
	t.Setenv("SMARTCONTEXT_WORKSPACE_ROOTS", "")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := smcp.NewServer(opts...).Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "c", Version: "0"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "pack_context", Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestPackContextBudgetErrorSetsIsError(t *testing.T) {
	for _, args := range []map[string]any{
		{"task": "docker", "budget_preset": "bogus"},
		{"task": "docker", "budget_pct": 150},
		{"task": "docker", "budget_preset": "max", "budget_tokens": 500},
	} {
		if res := callPack(t, args); !res.IsError {
			t.Fatalf("%v: isError not set", args)
		}
	}
}

// The stable memo holds unprocessed bytes: a post-processor must neither leak
// into a server without one nor be skipped after one without.
func TestStableMemoIgnoresPostProcessor(t *testing.T) {
	core.ResetMarkdownStableCache()
	with := smcp.ServerOptions{PostProcessStable: func(_ core.PackRequest, p core.PackResult) string {
		return "<!-- post -->\n" + p.MarkdownStable
	}}
	args := map[string]any{"task": "docker", "format": "json"}
	for i, post := range []bool{false, true, true, false} {
		var opts []smcp.ServerOptions
		if post {
			opts = append(opts, with)
		}
		var out core.PackResult
		if err := json.Unmarshal([]byte(callPack(t, args, opts...).Content[0].(*mcp.TextContent).Text), &out); err != nil {
			t.Fatal(err)
		}
		want := 0
		if post {
			want = 1
		}
		if got := strings.Count(out.MarkdownStable, "<!-- post -->"); got != want || !strings.Contains(out.MarkdownStable, "docker-ops") {
			t.Fatalf("call %d: post=%v got %d markers", i, post, got)
		}
	}
}

func TestPackContextUnknownFormatRejected(t *testing.T) {
	if res := callPack(t, map[string]any{"task": "docker", "format": "yaml"}); !res.IsError {
		t.Fatal("unknown format accepted")
	}
	for format, texts := range map[string]int{"": 2, "full": 2, "JSON": 1} {
		if res := callPack(t, map[string]any{"task": "docker", "format": format}); res.IsError || len(res.Content) != texts {
			t.Fatalf("format %q: %+v", format, res)
		}
	}
}
