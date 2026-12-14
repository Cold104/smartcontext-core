// Package lifecycle holds triage, aliases, telemetry, session, and refine
// glue between MCP tools and Core. Pro features stay out of this package.
// Skill factory writes are not part of Core.
package lifecycle

import (
	"sort"
	"strings"
	"time"

	"github.com/Cold104/smartcontext-core/core"
	"github.com/Cold104/smartcontext-core/version"
)

// PackContext wraps Core pack with triage prefs, alias expansion, sticky names, and telemetry.
func PackContext(req core.PackRequest) core.PackResult {
	ApplyBudgetTier(&req)
	home := Home("")
	if Enabled() {
		EnsureLayout(home)
		aliases := LoadAliasMap(home)
		req.Task = ExpandTaskTokens(req.Task, aliases)
		// Explicit caller sticky_names always win; otherwise reuse persisted names
		// only for the same task (task_hash) or within StickyTTL (mid-task drift).
		if StickySessionEnabled() && len(req.StickyNames) == 0 {
			names, sameTask := LoadStickyCarry(home, HashTask(req.Task), time.Now())
			if sameTask {
				req.StickyNames = names
			} else {
				req.CarriedNames = names
			}
		}
		prefs := LoadTriagePrefs(home)
		pinned, excluded := triageNames(prefs)
		// Merge with caller-set names (e.g. a PreparePack policy) rather than replace them.
		req.PinnedNames = append(req.PinnedNames, pinned...)
		req.ExcludeNames = append(req.ExcludeNames, excluded...)
		req.ReserveTokens = offloadHintReserve(req)

		start := time.Now()
		result := core.PackContext(req, version.Version)
		if result.Error != "" {
			return result
		}
		// Save in selection order, not triage display order: a same-task re-pack
		// must spend the budget in the same order to stay byte-identical.
		stickyNames := result.SelectedNames
		result = applyTriageToPack(result, prefs)
		result = applyOffloadRecallHint(result, home)
		latencyMS := float64(time.Since(start).Microseconds()) / 1000.0

		RecordPackEvent(NewPackEvent(result, latencyMS, SourceMCP, HashTask(req.Task)), home)
		if StickySessionEnabled() && len(stickyNames) > 0 {
			_ = SaveStickyNames(stickyNames, HashTask(req.Task), home)
		}

		if result.Note == "" {
			result.Note = "lifecycle: triage + aliases + sticky + local telemetry"
		} else {
			result.Note = result.Note + "; lifecycle: triage+aliases+sticky+telemetry"
		}
		return result
	}

	result := core.PackContext(req, version.Version)
	if result.Note == "" {
		result.Note = "lifecycle disabled (SMARTCONTEXT_LIFECYCLE)"
	}
	return result
}

// triageNames returns pinned and deprecated skill names (sorted).
func triageNames(prefs TriagePrefs) (pinned, deprecated []string) {
	for name, e := range prefs.Skills {
		switch e.Status {
		case "pin":
			pinned = append(pinned, name)
		case "deprecate":
			deprecated = append(deprecated, name)
		}
	}
	sort.Strings(pinned)
	sort.Strings(deprecated)
	return pinned, deprecated
}

// offloadHintReserveTokens is kept free for the offload recall hint in normal
// budgets. It is reserved whether or not a hint exists, so an offload between
// two packs of the same task does not change markdown_stable.
const offloadHintReserveTokens = 128

func offloadHintReserve(req core.PackRequest) int {
	if !OffloadEnabled() || (req.BudgetTokens > 0 && req.BudgetTokens < core.BudgetTierSuperSaver) {
		return 0
	}
	return offloadHintReserveTokens
}

func applyTriageToPack(result core.PackResult, prefs TriagePrefs) core.PackResult {
	if prefs.Skills == nil || len(result.Items) == 0 {
		return result
	}
	var pinned, rest []core.PackItem
	for _, item := range result.Items {
		st := "keep"
		if t, ok := prefs.Skills[item.Name]; ok && t.Status != "" {
			st = t.Status
		}
		if st == "deprecate" {
			continue
		}
		if st == "pin" {
			pinned = append(pinned, item)
		} else {
			rest = append(rest, item)
		}
	}
	items := append(pinned, rest...)
	core.RenumberItems(items)
	names := make([]string, 0, len(items))
	for _, it := range items {
		names = append(names, it.Name)
	}
	result.Items = items
	result.SelectedNames = names
	result.SelectedCount = len(items)
	return result
}

// applyOffloadRecallHint injects last offload path+preview into markdown_dynamic.
func applyOffloadRecallHint(result core.PackResult, home string) core.PackResult {
	// Core's budget gate left ReserveTokens free; never push the pack over it.
	hint := formatOffloadRecallHintWithin(home, result.BudgetTokens*4-len(result.Markdown)-1)
	if hint == "" {
		return result
	}
	dyn := result.MarkdownDynamic
	if dyn != "" && !strings.HasSuffix(dyn, "\n") {
		dyn += "\n"
	}
	dyn += hint
	result.MarkdownDynamic = dyn
	result.Markdown = result.MarkdownStable + dyn
	result.EstimatedTokens = core.EstimateTokens(result.Markdown)
	return result
}
