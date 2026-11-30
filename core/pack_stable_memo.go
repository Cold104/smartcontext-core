package core

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
)

var (
	stableMemoMu   sync.Mutex
	lastStableKey  string
	lastStableMD   string
	stableMemoHits int
)

// StableMemoKey identifies a selection: version + NUL + sorted selected_names
// (order-independent set). PackContext extends it with a content hash
// (stableContentKey) before reusing prior stable bytes.
func StableMemoKey(selectedNames []string, version string) string {
	names := append([]string(nil), selectedNames...)
	sort.Strings(names)
	return version + "\x00" + strings.Join(names, "\x00")
}

// stableContentKey is StableMemoKey plus a hash of everything the stable block
// renders. Names alone are not enough: the same names with other bodies (a
// smaller budget, include_bodies off, an edited skill) must not reuse old bytes.
func stableContentKey(items []PackItem, names []string, version string, empty bool) string {
	sorted := append([]PackItem(nil), items...)
	sort.SliceStable(sorted, func(i, j int) bool { return lessStable(sorted[i], sorted[j]) })
	h := sha256.New()
	enc := json.NewEncoder(h)
	for _, it := range sorted {
		_ = enc.Encode([]any{it.Kind, it.Name, it.Path, it.Description, it.Related, it.Body})
	}
	return StableMemoKey(names, version) + fmt.Sprintf("\x00%v\x00", empty) + hex.EncodeToString(h.Sum(nil))
}

func lessStable(a, b PackItem) bool {
	if a.Name == b.Name {
		return a.Kind < b.Kind
	}
	return a.Name < b.Name
}

func lookupStableMemo(key string) (string, bool) {
	stableMemoMu.Lock()
	defer stableMemoMu.Unlock()
	if key != "" && key == lastStableKey && lastStableMD != "" {
		stableMemoHits++
		return lastStableMD, true
	}
	return "", false
}

func storeStableMemo(key, stable string) {
	if key == "" || stable == "" {
		return
	}
	stableMemoMu.Lock()
	lastStableKey = key
	lastStableMD = stable
	stableMemoMu.Unlock()
}

// ResetMarkdownStableCache clears the process-local G-1 markdown_stable memo (tests).
func ResetMarkdownStableCache() {
	stableMemoMu.Lock()
	lastStableKey = ""
	lastStableMD = ""
	stableMemoHits = 0
	stableMemoMu.Unlock()
}

// MarkdownStableCacheHits returns how many packs reused cached markdown_stable bytes.
func MarkdownStableCacheHits() int {
	stableMemoMu.Lock()
	defer stableMemoMu.Unlock()
	return stableMemoHits
}
