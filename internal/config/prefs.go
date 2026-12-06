// Package config persists lightweight local user preferences (onboarding
// completion, language preference, and enabled coding agents) as atomic JSON.
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// SavedRepo persists a user-registered local Git repository across launches.
type SavedRepo struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	BaseBranch string `json:"base_branch"`
}

// SavedToolItem persists one completed tool execution row in a chat turn.
type SavedToolItem struct {
	ID       string `json:"id"`
	ParentID string `json:"parent_id,omitempty"`
	Kind     string `json:"kind"`
	Label    string `json:"label"`
	Meta     string `json:"meta,omitempty"`
	Detail   string `json:"detail,omitempty"`
	ExitCode *int   `json:"exit_code,omitempty"`
	Failed   bool   `json:"failed,omitempty"`
	Approval string `json:"approval,omitempty"`
}

type SavedPlanStep struct {
	Title  string `json:"title"`
	Status string `json:"status"`
}

type SavedUsage struct {
	InputTokens    int     `json:"input_tokens,omitempty"`
	OutputTokens   int     `json:"output_tokens,omitempty"`
	CachedTokens   int     `json:"cached_tokens,omitempty"`
	ThinkingTokens int     `json:"thinking_tokens,omitempty"`
	TotalTokens    int     `json:"total_tokens,omitempty"`
	CostUSD        float64 `json:"cost_usd,omitempty"`
}

type SavedApproval struct {
	ToolID   string `json:"tool_id,omitempty"`
	Headline string `json:"headline"`
	Decision string `json:"decision"`
}

type SavedChangedFile struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	ChangeKind string `json:"change_kind,omitempty"`
	Added      int    `json:"added,omitempty"`
	Deleted    int    `json:"deleted,omitempty"`
}

type SavedPRBadge struct {
	Repo   string `json:"repo"`
	Number string `json:"number"`
	Title  string `json:"title,omitempty"`
	URL    string `json:"url"`
}

// SavedMessage persists a chat turn (user prompt or assistant reply with
// reasoning and tool summary) so real worktree conversations survive restarts.
type SavedMessage struct {
	ID                string             `json:"id"`
	IsUser            bool               `json:"is_user,omitempty"`
	Text              string             `json:"text,omitempty"`
	ReasoningDuration string             `json:"reasoning_duration,omitempty"`
	ReasoningSteps    []string           `json:"reasoning_steps,omitempty"`
	Tools             []SavedToolItem    `json:"tools,omitempty"`
	Plan              []SavedPlanStep    `json:"plan,omitempty"`
	Usage             *SavedUsage        `json:"usage,omitempty"`
	Approvals         []SavedApproval    `json:"approvals,omitempty"`
	ChangedFiles      []SavedChangedFile `json:"changed_files,omitempty"`
	CreatedPR         *SavedPRBadge      `json:"created_pr,omitempty"`
	WorkDuration      string             `json:"work_duration,omitempty"`
}

// SavedThread persists a real Git worktree conversation and its CLI session ID.
type SavedThread struct {
	ID           string         `json:"id"`
	RepoID       string         `json:"repo_id"`
	Title        string         `json:"title"`
	Branch       string         `json:"branch"`
	BaseBranch   string         `json:"base_branch"`
	WorktreePath string         `json:"worktree_path"`
	Provider     string         `json:"provider"`
	ModelID      string         `json:"model_id,omitempty"`
	Effort       string         `json:"effort,omitempty"`
	ModelLabel   string         `json:"model_label"`
	SessionID    string         `json:"session_id,omitempty"`
	Mode         int            `json:"mode,omitempty"`
	ModeKey      string         `json:"mode_key,omitempty"`
	Messages     []SavedMessage `json:"messages,omitempty"`
}

// Preferences stores Cove's first-launch and workspace settings.
type Preferences struct {
	Onboarded         bool              `json:"onboarded"`
	Locale            string            `json:"locale"` // "" = follow system, "en", "zh-Hans"
	EnabledAgents     []string          `json:"enabled_agents"`
	LastProvider      string            `json:"last_provider,omitempty"`
	DefaultModels     map[string]string `json:"default_models,omitempty"`
	DefaultEfforts    map[string]string `json:"default_efforts,omitempty"`
	LastBaseBranches  map[string]string `json:"last_base_branches,omitempty"`
	Repos             []SavedRepo       `json:"repos,omitempty"`
	Threads           []SavedThread     `json:"threads,omitempty"`
	WorkspaceName     string            `json:"workspace_name,omitempty"`
	ExternalEditor    int               `json:"external_editor,omitempty"` // 0 VS Code, 1 Cursor, 2 Zed
	ThemeMode         int               `json:"theme_mode,omitempty"`      // 0 System, 1 Light, 2 Dark
	CompactDensity    bool              `json:"compact_density,omitempty"`
	DiffLayout        int               `json:"diff_layout,omitempty"` // 0 Unified, 1 Split
	WorktreeRoot      string            `json:"worktree_root,omitempty"`
	BaseBranch        string            `json:"base_branch,omitempty"`
	RunSetupScript    bool              `json:"run_setup_script"`
	TmuxPersist       bool              `json:"tmux_persist"`
	NotifyApproval    bool              `json:"notify_approval"`
	NotifyComplete    bool              `json:"notify_complete"`
	HookPort          string            `json:"hook_port,omitempty"`
	DisableAutoUpdate bool              `json:"disable_auto_update,omitempty"`
	SkippedVersion    string            `json:"skipped_version,omitempty"`
}

// DefaultPreferences returns initial first-launch defaults (follow system
// language, all supported agents pre-selected for quick confirmation).
func DefaultPreferences() Preferences {
	return Preferences{
		Onboarded:      false,
		Locale:         "",
		EnabledAgents:  []string{"claude", "codex", "antigravity"},
		WorkspaceName:  "Cove Workspace",
		WorktreeRoot:   "~/.worktrees",
		BaseBranch:     "main",
		RunSetupScript: true,
		TmuxPersist:    false,
		NotifyApproval: true,
		NotifyComplete: true,
		HookPort:       "54912",
	}
}

// DefaultPath returns the OS-standard preferences file path for Cove.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "cove", "preferences.json"), nil
}

// Load reads preferences from path, falling back to DefaultPreferences when
// the file does not exist yet.
func Load(path string) (Preferences, error) {
	def := DefaultPreferences()
	if path == "" {
		return def, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return def, nil
		}
		return def, err
	}
	var p Preferences
	if err := json.Unmarshal(raw, &p); err != nil {
		return def, err
	}
	if len(p.EnabledAgents) == 0 {
		p.EnabledAgents = def.EnabledAgents
	}
	if p.WorkspaceName == "" {
		p.WorkspaceName = def.WorkspaceName
	}
	if p.WorktreeRoot == "" {
		p.WorktreeRoot = def.WorktreeRoot
	}
	if p.BaseBranch == "" {
		p.BaseBranch = def.BaseBranch
	}
	if p.HookPort == "" {
		p.HookPort = def.HookPort
	}
	return p, nil
}

// Save writes preferences atomically via a temporary file and rename.
func Save(path string, p Preferences) error {
	if path == "" {
		return nil
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
