package config

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestPreferencesRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cove", "preferences.json")

	// Missing file returns first-launch defaults.
	got, err := Load(path)
	if err != nil {
		t.Fatalf("load missing file: %v", err)
	}
	if got.Onboarded || got.Locale != "" || len(got.EnabledAgents) != 3 {
		t.Fatalf("unexpected defaults: %+v", got)
	}

	want := Preferences{
		Onboarded:     true,
		Locale:        "zh-Hans",
		EnabledAgents: []string{"claude", "antigravity"},
		Threads: []SavedThread{
			{
				ID:           "th-101",
				RepoID:       "repo-1",
				Title:        "Refactor router",
				Branch:       "task/refactor-router",
				WorktreePath: "/tmp/wt/refactor-router",
				Provider:     "claude",
				SessionID:    "sess-9",
				Messages: []SavedMessage{
					{ID: "m-1", IsUser: true, Text: "Refactor router"},
					{
						ID:                "m-2",
						Text:              "Done.",
						ReasoningDuration: "3s",
						ReasoningSteps:    []string{"Inspect routes"},
						Tools:             []SavedToolItem{{ID: "t-1", Kind: "edit", Label: "Edit routes.go", Meta: "0.4s"}},
					},
				},
			},
		},
	}
	if err := Save(path, want); err != nil {
		t.Fatalf("save prefs: %v", err)
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("load saved prefs: %v", err)
	}
	if !loaded.Onboarded || loaded.Locale != "zh-Hans" || !slices.Equal(loaded.EnabledAgents, want.EnabledAgents) {
		t.Fatalf("loaded prefs mismatch: got %+v want %+v", loaded, want)
	}
	if len(loaded.Threads) != 1 || len(loaded.Threads[0].Messages) != 2 || len(loaded.Threads[0].Messages[1].Tools) != 1 {
		t.Fatalf("expected persisted thread messages and tools, got %+v", loaded.Threads)
	}
}
