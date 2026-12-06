package agent

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	pathMarkerBegin = "__COVE_PATH_BEGIN__"
	pathMarkerEnd   = "__COVE_PATH_END__"
)

// HydrateShellPATH enriches the current process PATH with the user's login
// shell PATH plus common CLI installation directories on macOS/Linux.
//
// GUI apps launched from Finder/Spotlight inherit only launchd's minimal
// `/usr/bin:/bin:/usr/sbin:/sbin`, which causes exec.LookPath to miss claude,
// codex, agy, gh, node, and Homebrew tools unless we hydrate PATH at startup.
func HydrateShellPATH() {
	if runtime.GOOS == "windows" {
		return
	}
	home, _ := os.UserHomeDir()
	merged := hydratePATHWithProbe(home, probeLoginShellPATH)
	if merged != "" && merged != os.Getenv("PATH") {
		_ = os.Setenv("PATH", merged)
	}
}

func hydratePATHWithProbe(home string, probe func() string) string {
	var shellPATH string
	if probe != nil {
		shellPATH = probe()
	}
	return mergePATH(shellPATH, os.Getenv("PATH"), commonCLIDirs(home))
}

func commonCLIDirs(home string) []string {
	var dirs []string
	if home != "" {
		dirs = append(dirs,
			filepath.Join(home, ".local", "bin"),
			filepath.Join(home, ".antigravity", "antigravity", "bin"),
			filepath.Join(home, ".codex", "packages", "standalone", "current", "bin"),
			filepath.Join(home, "bin"),
			filepath.Join(home, ".volta", "bin"),
			filepath.Join(home, ".bun", "bin"),
			filepath.Join(home, ".npm-global", "bin"),
			filepath.Join(home, "Library", "pnpm"),
			filepath.Join(home, ".local", "share", "pnpm"),
			filepath.Join(home, ".cargo", "bin"),
			filepath.Join(home, "go", "bin"),
			filepath.Join(home, ".asdf", "shims"),
			filepath.Join(home, ".mise", "shims"),
		)
	}
	dirs = append(dirs,
		"/opt/homebrew/bin",
		"/opt/homebrew/sbin",
		"/usr/local/bin",
		"/usr/local/sbin",
	)
	if runtime.GOOS == "darwin" {
		dirs = append(dirs, "/Applications/Antigravity.app/Contents/Resources/app/bin")
	}
	return dirs
}

func probeLoginShellPATH() string {
	shell := strings.TrimSpace(os.Getenv("SHELL"))
	if shell == "" {
		if runtime.GOOS == "darwin" {
			shell = "/bin/zsh"
		} else {
			shell = "/bin/sh"
		}
	}
	// Try interactive login shell first because macOS users commonly export
	// PATH additions (nvm, brew shellenv, ~/.local/bin) in ~/.zshrc or ~/.bashrc.
	if p := runShellPATHProbe(shell, true, 2500*time.Millisecond); p != "" {
		return p
	}
	// Fallback to non-interactive login shell if an interactive rc plugin hangs/fails.
	return runShellPATHProbe(shell, false, 1500*time.Millisecond)
}

func shellProbeArgs(shell string, interactive bool) []string {
	base := filepath.Base(shell)
	var script string
	if base == "fish" {
		script = `printf '` + pathMarkerBegin + `%s` + pathMarkerEnd + `' (string join : -- $PATH)`
	} else {
		script = `printf '` + pathMarkerBegin + `%s` + pathMarkerEnd + `' "$PATH"`
	}
	if interactive {
		return []string{"-l", "-i", "-c", script}
	}
	return []string{"-l", "-c", script}
}

func runShellPATHProbe(shell string, interactive bool, timeout time.Duration) string {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, shell, shellProbeArgs(shell, interactive)...)
	// Detached EOF stdin prevents interactive prompts in user rc files from hanging.
	cmd.Stdin = bytes.NewReader(nil)
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		return ""
	}
	return extractMarkedPATH(string(out))
}

func extractMarkedPATH(out string) string {
	start := strings.Index(out, pathMarkerBegin)
	if start < 0 {
		return ""
	}
	rest := out[start+len(pathMarkerBegin):]
	end := strings.Index(rest, pathMarkerEnd)
	if end < 0 {
		return ""
	}
	return strings.TrimSpace(rest[:end])
}

func mergePATH(shellPATH, currentPATH string, fallbackDirs []string) string {
	seen := make(map[string]bool)
	var out []string
	addEntry := func(dir string, mustExist bool) {
		dir = strings.TrimSpace(dir)
		if dir == "" || seen[dir] {
			return
		}
		if mustExist {
			fi, err := os.Stat(dir)
			if err != nil || !fi.IsDir() {
				return
			}
		}
		seen[dir] = true
		out = append(out, dir)
	}
	// Login shell entries come first so user-installed toolchains (nvm, Homebrew,
	// ~/.local/bin) take precedence over Apple's /usr/bin shims.
	for _, dir := range filepath.SplitList(shellPATH) {
		addEntry(dir, false)
	}
	for _, dir := range filepath.SplitList(currentPATH) {
		addEntry(dir, false)
	}
	for _, dir := range fallbackDirs {
		addEntry(dir, true)
	}
	return strings.Join(out, string(os.PathListSeparator))
}
