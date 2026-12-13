package lifecycle

import (
	"os"
	"path/filepath"
)

// Home resolves the local SmartContext state root.
// Override with SMARTCONTEXT_HOME; default ~/.smartcontext.
func Home(override string) string {
	if override != "" {
		return override
	}
	if env := os.Getenv("SMARTCONTEXT_HOME"); env != "" {
		return env
	}
	h, err := os.UserHomeDir()
	if err != nil || h == "" {
		return ".smartcontext"
	}
	return filepath.Join(h, ".smartcontext")
}

// EnsureLayout creates the standard local state directories.
func EnsureLayout(home string) string {
	root := Home(home)
	for _, rel := range []string{
		"telemetry",
		"prefs",
		"refine/queue",
		"session",
		"offload",
		"factory/quarantine",
		"factory/audit",
		"factory/sandbox/.cursor/skills",
	} {
		_ = os.MkdirAll(filepath.Join(root, rel), 0o755)
	}
	return root
}

// EnvTelemetryDir overrides the folder that holds events.jsonl.
// Default: <SMARTCONTEXT_HOME>/telemetry.
const EnvTelemetryDir = "SMARTCONTEXT_TELEMETRY_DIR"

// TelemetryDir resolves the local telemetry folder: SMARTCONTEXT_TELEMETRY_DIR
// when set, otherwise <home>/telemetry. Core never sends telemetry anywhere.
func TelemetryDir(home string) string {
	if dir := os.Getenv(EnvTelemetryDir); dir != "" {
		_ = os.MkdirAll(dir, 0o755)
		return dir
	}
	return filepath.Join(EnsureLayout(home), "telemetry")
}

func eventsPath(home string) string {
	return filepath.Join(TelemetryDir(home), "events.jsonl")
}

func triagePrefsPath(home string) string {
	return filepath.Join(EnsureLayout(home), "prefs", "triage.json")
}

func aliasPrefsPath(home string) string {
	return filepath.Join(EnsureLayout(home), "prefs", "skill_aliases.json")
}

func refineQueueDir(home string) string {
	return filepath.Join(EnsureLayout(home), "refine", "queue")
}

func sessionWatermarkPath(home string) string {
	return filepath.Join(EnsureLayout(home), "session", "last_cursor_start.json")
}

func sessionDeltaPath(home string) string {
	return filepath.Join(EnsureLayout(home), "session", "last_delta.json")
}
