package core

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"
)

// Absolute plan-mode / lifecycle tier token caps (hard budgets).
// Aliases: small→super_saver, medium→balanced, large→max.
const (
	BudgetTierSuperSaver = 1000
	BudgetTierBalanced   = 2000
	BudgetTierMax        = 8000
)

// BudgetPolicyMax is the hard cap on any resolved budget, including explicit
// budget_tokens, budget_pct and the legacy naive fractions.
const BudgetPolicyMax = BudgetTierMax

// compactTailBelow is the budget under which the call-context and security
// tail is rendered in compact form (it would otherwise crowd out the skills).
const compactTailBelow = 512

func compactTail(b BudgetResolution) bool { return b.BudgetTokens < compactTailBelow }

// Fraction-of-naive dial (legacy). Mirrors Python NAIVE_BUDGET_PRESETS for
// minimum/maximum. Prefer absolute tiers (super_saver|balanced|max|auto) for
// plan-mode UX; use budget_pct for an explicit naive fraction.
var NaiveBudgetPresets = map[string]int{
	"minimum": 30,
	"maximum": 90,
}

// AbsoluteBudgetTiers maps canonical + alias preset names to hard token caps.
// "auto" is handled separately (heuristic clamped to [SuperSaver, Max]).
var AbsoluteBudgetTiers = map[string]int{
	"super_saver": BudgetTierSuperSaver,
	"small":       BudgetTierSuperSaver,
	"balanced":    BudgetTierBalanced,
	"medium":      BudgetTierBalanced,
	"max":         BudgetTierMax,
	"large":       BudgetTierMax,
}

const (
	BudgetFloorTokens          = 256
	EmptyCatalogBudgetFallback = 2000
	DefaultBodyChars           = 1200
	NaiveBodyChars             = 50_000
	DefaultBudgetPreset        = "balanced"
)

// BudgetResolution is the resolved hard token gate for a pack.
type BudgetResolution struct {
	BudgetTokens int     `json:"budget_tokens"`
	NaiveTokens  int     `json:"naive_tokens"`
	BudgetPct    float64 `json:"budget_pct,omitempty"`
	BudgetPreset string  `json:"budget_preset,omitempty"`
	EmptyCatalog bool    `json:"empty_catalog"`
	Mode         string  `json:"mode"`
	// RequestedTokens is set when the request resolved above BudgetPolicyMax
	// and BudgetTokens was capped.
	RequestedTokens int `json:"requested_tokens,omitempty"`
}

// EstimateTokens is a heuristic (~4 chars/token). No model tokenizer required.
func EstimateTokens(text string) int {
	if text == "" {
		return 0
	}
	return max(1, (len(text)+3)/4)
}

// CanonicalBudgetPreset normalizes tier / legacy aliases to a stable name.
func CanonicalBudgetPreset(preset string) string {
	switch strings.TrimSpace(strings.ToLower(preset)) {
	case "super_saver", "small":
		return "super_saver"
	case "balanced", "medium", "":
		return "balanced"
	case "max", "large":
		return "max"
	case "auto":
		return "auto"
	case "minimum":
		return "minimum"
	case "maximum":
		return "maximum"
	default:
		return strings.TrimSpace(strings.ToLower(preset))
	}
}

// IsAbsoluteBudgetTier reports whether preset is an absolute tier (incl. auto/aliases).
func IsAbsoluteBudgetTier(preset string) bool {
	p := strings.TrimSpace(strings.ToLower(preset))
	if p == "auto" {
		return true
	}
	_, ok := AbsoluteBudgetTiers[p]
	return ok
}

// AutoBudgetTokens heuristics from task length + catalog size, clamped to tier min/max.
func AutoBudgetTokens(task string, catalogSize int) int {
	taskTok := EstimateTokens(task)
	if catalogSize < 0 {
		catalogSize = 0
	}
	// Short task + small catalog → near super_saver; grow toward max.
	raw := BudgetTierSuperSaver + taskTok*4 + catalogSize*25
	if raw < BudgetTierSuperSaver {
		raw = BudgetTierSuperSaver
	}
	if raw > BudgetTierMax {
		raw = BudgetTierMax
	}
	return raw
}

// ResolveBudget picks an absolute budget_tokens from preset / pct / absolute.
// Absolute budget_tokens is mutually exclusive with preset and budget_pct.
//
// Absolute tiers: super_saver|balanced|max|auto (+ small|medium|large aliases).
// Legacy naive fractions: minimum|maximum (or budget_pct).
//
// Every mode is capped at BudgetPolicyMax.
func ResolveBudget(entries []Entry, task string, preset string, budgetPct float64, budgetTokens int) (BudgetResolution, error) {
	res, err := resolveBudget(entries, task, preset, budgetPct, budgetTokens)
	if err == nil && res.BudgetTokens > BudgetPolicyMax {
		res.RequestedTokens = res.BudgetTokens
		res.BudgetTokens = BudgetPolicyMax
	}
	return res, err
}

func resolveBudget(entries []Entry, task string, preset string, budgetPct float64, budgetTokens int) (BudgetResolution, error) {
	absoluteSet := budgetTokens > 0
	pctSet := budgetPct > 0
	preset = strings.TrimSpace(strings.ToLower(preset))
	presetSet := preset != ""

	if absoluteSet && (pctSet || presetSet) {
		return BudgetResolution{}, fmt.Errorf("budget_tokens is mutually exclusive with preset and budget_pct")
	}
	if pctSet && presetSet {
		return BudgetResolution{}, fmt.Errorf("preset and budget_pct are mutually exclusive")
	}

	if _, legacy := NaiveBudgetPresets[preset]; presetSet && !legacy && !IsAbsoluteBudgetTier(preset) {
		return BudgetResolution{}, fmt.Errorf("invalid budget preset %q", preset)
	}
	if budgetPct < 0 || budgetPct > 100 {
		return BudgetResolution{}, fmt.Errorf("budget_pct must be in (0, 100]; got %v", budgetPct)
	}
	if budgetTokens < 0 {
		return BudgetResolution{}, fmt.Errorf("budget_tokens must be positive; got %d", budgetTokens)
	}

	if absoluteSet {
		return BudgetResolution{
			BudgetTokens: budgetTokens,
			Mode:         "absolute",
			EmptyCatalog: len(entries) == 0,
		}, nil
	}

	if len(entries) == 0 {
		if preset == "" {
			preset = DefaultBudgetPreset
		}
		canon := CanonicalBudgetPreset(preset)
		tokens := EmptyCatalogBudgetFallback
		switch {
		case canon == "auto":
			tokens = AutoBudgetTokens(task, 0)
		case IsAbsoluteBudgetTier(preset):
			tokens = AbsoluteBudgetTiers[preset]
		case canon == "super_saver" || canon == "balanced" || canon == "max":
			tokens = AbsoluteBudgetTiers[canon]
		}
		return BudgetResolution{
			BudgetTokens: tokens,
			NaiveTokens:  0,
			BudgetPreset: canon,
			EmptyCatalog: true,
			Mode:         "empty_fallback",
		}, nil
	}

	// Absolute tier presets (incl. auto). Default empty preset → balanced.
	if !pctSet {
		if preset == "" {
			preset = DefaultBudgetPreset
		}
		if IsAbsoluteBudgetTier(preset) {
			canon := CanonicalBudgetPreset(preset)
			tokens := BudgetTierBalanced
			if canon == "auto" {
				tokens = AutoBudgetTokens(task, len(entries))
			} else if t, ok := AbsoluteBudgetTiers[preset]; ok {
				tokens = t
			}
			if tokens < BudgetFloorTokens {
				tokens = BudgetFloorTokens
			}
			return BudgetResolution{
				BudgetTokens: tokens,
				NaiveTokens:  0,
				BudgetPreset: canon,
				EmptyCatalog: false,
				Mode:         "tier_absolute",
			}, nil
		}
	}

	var pct float64
	var resolvedPreset string
	if pctSet {
		pct = budgetPct
	} else {
		p, ok := NaiveBudgetPresets[preset]
		if !ok {
			return BudgetResolution{}, fmt.Errorf("invalid budget preset %q", preset)
		}
		resolvedPreset = preset
		pct = float64(p)
	}
	if pct <= 0 || pct > 100 {
		return BudgetResolution{}, fmt.Errorf("budget_pct must be in (0, 100]; got %v", pct)
	}

	naiveTokens := estimateNaiveTokens(entries, task)
	resolved := int(math.Floor(float64(naiveTokens) * pct / 100.0))
	if resolved < BudgetFloorTokens {
		resolved = BudgetFloorTokens
	}
	return BudgetResolution{
		BudgetTokens: resolved,
		NaiveTokens:  naiveTokens,
		BudgetPct:    pct,
		BudgetPreset: resolvedPreset,
		EmptyCatalog: false,
		Mode:         "naive_fraction",
	}, nil
}

func estimateNaiveTokens(entries []Entry, task string) int {
	var b strings.Builder
	b.WriteString("# Naive full corpus pack\nTask: ")
	b.WriteString(task)
	b.WriteString("\n")
	for _, e := range entries {
		body := readBodySnippet(e.Path, NaiveBodyChars)
		b.WriteString(fmt.Sprintf("## [%s] %s\n", e.Kind, e.Name))
		b.WriteString(fmt.Sprintf("Path: %s\n", e.Path))
		b.WriteString(body)
		b.WriteString("\n")
	}
	return EstimateTokens(b.String())
}

// fitter renders packs to measure their real size: the budget covers the whole
// markdown (stable header, cards, bodies, call context and security tail).
type fitter struct {
	task          string
	version       string
	roots         []string
	budget        BudgetResolution
	reserveTokens int
	includeBodies bool
	bodyChars     int
	redact        bool
}

// measuredScanTime stands in for ScrubReport.ScannedAt while measuring: the
// real timestamp has a variable width, which must not change what fits.
const measuredScanTime = "2006-01-02T15:04:05.999999999Z"

// dynamicQuantumBytes rounds the measured dynamic tail up, so small wording
// changes in the task rarely move body truncation (and so markdown_stable).
const dynamicQuantumBytes = 256

func (f fitter) limitBytes() int { return f.budget.BudgetTokens * 4 }

// size is an upper bound on the rendered markdown bytes for items.
func (f fitter) size(items []PackItem, scrub ScrubReport) int {
	scrub.ScannedAt = measuredScanTime
	dyn := len(formatPackMarkdownDynamic(f.task, items, CollectRelatedNames(items), f.roots, false, f.budget, f.budget.BudgetTokens, scrub))
	if !compactTail(f.budget) {
		dyn = (dyn + dynamicQuantumBytes - 1) / dynamicQuantumBytes * dynamicQuantumBytes
	}
	return len(formatPackMarkdownStable(items, f.version, false)) + dyn + 4*f.reserveTokens
}

// fit keeps candidates in order (cards, then optional bodies) while the whole
// rendered pack stays within the budget. The first card may have its
// description clipped to fit; when not even that fits, no item is returned.
func (f fitter) fit(selected []scoredEntry) ([]PackItem, ScrubReport) {
	if f.bodyChars <= 0 {
		f.bodyChars = DefaultBodyChars
	}
	report := emptyScrubReport(f.redact)
	items := make([]PackItem, 0, len(selected))
	limit := f.limitBytes()

	for _, s := range selected {
		item := PackItem{
			Name:        s.entry.Name,
			Kind:        s.entry.Kind,
			Path:        s.entry.Path,
			Description: s.entry.Description,
			Score:       s.score,
			Related:     append([]string(nil), s.entry.Related...),
			Sticky:      s.sticky,
		}
		n := len(items)
		items = append(items, item)
		if over := f.size(items, report) - limit; over > 0 {
			const mark = "…"
			keep := len(item.Description) - over - len(mark)
			if n > 0 || keep <= 0 {
				items = items[:n]
				break
			}
			items[n].Description = clipUTF8(item.Description, keep) + mark
		}
		if f.includeBodies {
			if room := limit - f.size(items, report); room > 160 {
				report = f.addBody(&items[n], items, report, room)
			}
		}
		items[n].EstimatedTokens = EstimateTokens(formatPackItem(items[n]))
	}
	return items, report
}

// addBody sets item.Body (an element of items) to as much of the scrubbed body
// as room allows and returns the merged scrub report.
func (f fitter) addBody(item *PackItem, items []PackItem, report ScrubReport, room int) ScrubReport {
	const marker = "\n… [truncated for token budget]"
	raw := readBodySnippet(item.Path, f.bodyChars)
	full, bodyReport := ScrubBody(raw, item.Name, item.Path, f.redact)
	merged := report
	mergeScrubReports(&merged, bodyReport)

	keep := min(len(full), room)
	for range 8 {
		body := full
		if keep < len(full) {
			body = clipUTF8(full, keep-len(marker))
			if body == "" {
				break
			}
			body += marker
		}
		item.Body = body
		over := f.size(items, merged) - f.limitBytes()
		if over <= 0 {
			return merged
		}
		keep = min(keep, len(body)) - over
	}
	item.Body = ""
	return report
}

// clipUTF8 cuts s to at most n bytes without splitting a rune.
func clipUTF8(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
