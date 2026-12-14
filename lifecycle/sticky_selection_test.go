package lifecycle

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Cold104/smartcontext-core/core"
)

// Regression: a different task's persisted skills took the slots of the top fresh hit.
func TestCarriedStickyDoesNotDisplaceFreshHits(t *testing.T) {
	home := stickyExpiryFixture(t)
	writeStickyState(t, home, []string{"goal-skill", "other-skill"}, HashTask("goal objective workflow"), time.Now())

	res := PackContext(core.PackRequest{Task: noiseTask, TopN: 2, BudgetTokens: 4000})
	if len(res.Items) != 2 || res.Items[0].Name != "noise-skill" || res.Items[1].Name != "goal-skill" {
		t.Fatalf("fresh hit first, then one carried skill: %v", res.SelectedNames)
	}
	if res.Items[0].Sticky || !res.Items[1].Sticky {
		t.Fatalf("sticky flags: %+v", res.Items)
	}
}

func TestCarriedStickyDoesNotTakeFreshBudget(t *testing.T) {
	home := stickyExpiryFixture(t)
	fresh := PackContext(core.PackRequest{Task: noiseTask, TopN: 3, BudgetTokens: 300, IncludeBodies: true})
	writeStickyState(t, home, []string{"goal-skill", "other-skill"}, HashTask("goal objective workflow"), time.Now())
	res := PackContext(core.PackRequest{Task: noiseTask, TopN: 3, BudgetTokens: 300, IncludeBodies: true})
	if len(fresh.Items) == 0 || len(res.Items) == 0 || res.Items[0].Name != "noise-skill" || res.Items[0].Body != fresh.Items[0].Body {
		t.Fatalf("carried sticky changed the fresh top hit: %v vs %v", fresh.Items, res.Items)
	}
}

// Regression: a pack that matched nothing must not persist skills for the next task,
// and unmatched skills must not be persisted next to a match.
func TestZeroScoreSkillsAreNotPersisted(t *testing.T) {
	home := stickyExpiryFixture(t)
	res := PackContext(core.PackRequest{Task: "qqxx zzyy", TopN: 5, BudgetTokens: 4000})
	if len(res.SelectedNames) != 0 || len(LoadStickyNames(home)) != 0 {
		t.Fatalf("selected=%v sticky=%v", res.SelectedNames, LoadStickyNames(home))
	}
	PackContext(core.PackRequest{Task: noiseTask, TopN: 5, BudgetTokens: 4000})
	if got := LoadStickyNames(home); len(got) != 1 || got[0] != "noise-skill" {
		t.Fatalf("sticky=%v", got)
	}
}

// The same task re-packed stays byte-identical: across a process restart (memo
// reset), after a carried first pack, with triage pins reordering the result,
// under truncation, and with a tool-result offload in between.
func TestSameTaskRepackIsByteIdentical(t *testing.T) {
	// Budgets sweep the sizes where the last body gets truncated or a card cut.
	for budget := 300; budget <= 2400; budget += 37 {
		t.Run(fmt.Sprint(budget), func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("SMARTCONTEXT_HOME", home)
			t.Setenv("SMARTCONTEXT_LIFECYCLE", "1")
			t.Setenv("SMARTCONTEXT_STICKY_SESSION", "1")
			t.Setenv("SMARTCONTEXT_STICKY_TTL", "")
			root := t.TempDir()
			for i := range 4 {
				writeLCSkill(t, root, fmt.Sprintf("docker-%d", i), "docker compose notes", strings.Repeat(fmt.Sprintf("line %d\n", i), 100))
			}
			writeLCSkill(t, root, "old-skill", "terraform state", strings.Repeat("old\n", 100))
			writeLCSkill(t, root, "pinned-skill", "nothing relevant", strings.Repeat("pin\n", 100))
			t.Setenv("SMARTCONTEXT_SKILL_ROOTS", root)
			t.Setenv("SMARTCONTEXT_WORKSPACE_ROOTS", "")
			for name, status := range map[string]string{"docker-2": "pin", "pinned-skill": "pin", "docker-3": "deprecate"} {
				if _, err := SetTriageStatus(name, status, "", home, "test"); err != nil {
					t.Fatal(err)
				}
			}
			writeStickyState(t, home, []string{"old-skill"}, HashTask("terraform state"), time.Now())

			req := core.PackRequest{Task: "docker compose notes", TopN: 5, BudgetTokens: budget, IncludeBodies: true}
			core.ResetMarkdownStableCache()
			first := PackContext(req)
			if _, err := OffloadToolResult(OffloadRequest{Content: strings.Repeat("log\n", 5000), Label: "l"}); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				core.ResetMarkdownStableCache()
				again := PackContext(req)
				if again.MarkdownStable != first.MarkdownStable {
					t.Fatalf("stable changed\n%v\n%v", first.SelectedNames, again.SelectedNames)
				}
				if again.EstimatedTokens > budget {
					t.Fatalf("estimated %d > %d", again.EstimatedTokens, budget)
				}
			}
			if strings.Contains(first.Markdown, "docker-3") {
				t.Fatal("deprecated skill rendered")
			}
		})
	}
}

// A deprecated skill was dropped from items but stayed in the markdown.
func TestDeprecatedSkillLeavesItemsAndMarkdown(t *testing.T) {
	home := stickyExpiryFixture(t)
	if _, err := SetTriageStatus("goal-skill", "deprecate", "", home, "test"); err != nil {
		t.Fatal(err)
	}
	for name, sticky := range map[string][]string{"ranked": nil, "sticky": {"goal-skill"}} {
		res := PackContext(core.PackRequest{Task: "goal objective docker noise", TopN: 5, BudgetTokens: 4000, StickyNames: sticky})
		if containsName(res.SelectedNames, "goal-skill") || strings.Contains(res.Markdown, "goal-skill") {
			t.Fatalf("%s: deprecated skill still packed: %v\n%s", name, res.SelectedNames, res.Markdown)
		}
		for _, it := range res.Items {
			if !strings.Contains(res.MarkdownStable, "### "+it.Name+"\n") {
				t.Fatalf("%s: item %s missing from stable", name, it.Name)
			}
		}
		if got := strings.Count(res.MarkdownStable, "\n### "); got != len(res.Items) || got == 0 {
			t.Fatalf("%s: %d stable blocks, %d items", name, got, len(res.Items))
		}
	}
}

// The recall hint is part of the pack and must fit the budget too.
func TestOffloadHintFitsBudget(t *testing.T) {
	stickyExpiryFixture(t)
	root := t.TempDir()
	for i := range 6 { // enough bodies to fill every budget below
		writeLCSkill(t, root, fmt.Sprintf("noise-%d", i), "docker kubernetes noise", strings.Repeat("noise line\n", 120))
	}
	t.Setenv("SMARTCONTEXT_SKILL_ROOTS", root)
	for i := range 3 {
		if _, err := OffloadToolResult(OffloadRequest{Content: strings.Repeat("log line\n", 5000), Label: fmt.Sprint(i), PreviewBytes: 2048}); err != nil {
			t.Fatal(err)
		}
	}
	for _, budget := range []int{1000, 1200, 2000} {
		res := PackContext(core.PackRequest{Task: noiseTask, BudgetTokens: budget, IncludeBodies: true})
		if res.EstimatedTokens > budget {
			t.Fatalf("budget %d: estimated %d", budget, res.EstimatedTokens)
		}
		if !strings.Contains(res.MarkdownDynamic, "Tool-result recall") {
			t.Fatalf("budget %d: hint dropped", budget)
		}
	}
}
