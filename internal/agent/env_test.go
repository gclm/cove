package agent

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestExtractMarkedPATHHandlesNoisyShellOutput(t *testing.T) {
	noisy := "\x1b[32mWelcome to zsh\x1b[0m\nNow using node v20.0.0\n" +
		pathMarkerBegin + "/opt/custom/bin:/Users/demo/.local/bin:/usr/bin" + pathMarkerEnd +
		"\ntrailing warning\n"
	got := extractMarkedPATH(noisy)
	want := "/opt/custom/bin:/Users/demo/.local/bin:/usr/bin"
	if got != want {
		t.Fatalf("extractMarkedPATH() = %q, want %q", got, want)
	}
	if extractMarkedPATH("no markers at all") != "" {
		t.Fatalf("expected empty string when markers missing")
	}
	if extractMarkedPATH(pathMarkerEnd+pathMarkerBegin) != "" {
		t.Fatalf("expected empty string when markers are inverted")
	}
}

func TestMergePATHPrecedenceAndDedup(t *testing.T) {
	tmp := t.TempDir()
	existingFallback := filepath.Join(tmp, "existing-bin")
	missingFallback := filepath.Join(tmp, "missing-bin")
	if err := os.MkdirAll(existingFallback, 0o755); err != nil {
		t.Fatal(err)
	}

	sep := string(os.PathListSeparator)
	shellPATH := strings.Join([]string{"/opt/homebrew/bin", "/usr/bin", "/opt/homebrew/bin"}, sep)
	currentPATH := strings.Join([]string{"/usr/bin", "/bin", "/sbin"}, sep)
	merged := mergePATH(shellPATH, currentPATH, []string{existingFallback, missingFallback, "/opt/homebrew/bin"})

	parts := filepath.SplitList(merged)
	want := []string{"/opt/homebrew/bin", "/usr/bin", "/bin", "/sbin", existingFallback}
	if len(parts) != len(want) {
		t.Fatalf("mergePATH() = %v, want %v", parts, want)
	}
	for i := range want {
		if parts[i] != want[i] {
			t.Fatalf("part[%d] = %q, want %q (all=%v)", i, parts[i], want[i], parts)
		}
	}
}

func TestHydratePATHFindsCLIsFromMinimalGUIPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX PATH hydration test")
	}

	fakeHome := t.TempDir()
	localBin := filepath.Join(fakeHome, ".local", "bin")
	if err := os.MkdirAll(localBin, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, bin := range []string{"claude", "codex", "agy"} {
		p := filepath.Join(localBin, bin)
		if err := os.WriteFile(p, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// Simulate a macOS Finder .app launch with minimal launchd PATH and a failing shell probe.
	t.Setenv("HOME", fakeHome)
	t.Setenv("PATH", "/usr/bin:/bin:/usr/sbin:/sbin")

	merged := hydratePATHWithProbe(fakeHome, func() string { return "" })
	t.Setenv("PATH", merged)

	clis := DetectCLIs()
	for _, prov := range []Provider{ProviderClaude, ProviderCodex, ProviderAntigravity} {
		st := clis[prov]
		if !st.Installed {
			t.Fatalf("expected %s to be detected after PATH hydration, got %+v (PATH=%q)", prov, st, merged)
		}
		if filepath.Dir(st.Path) != localBin {
			t.Fatalf("expected %s path under %s, got %q", prov, localBin, st.Path)
		}
	}
}

func TestShellProbeArgsSupportsPOSIXAndFish(t *testing.T) {
	argsPOSIX := shellProbeArgs("/bin/zsh", true)
	if len(argsPOSIX) < 3 || argsPOSIX[0] != "-l" || argsPOSIX[1] != "-i" || argsPOSIX[2] != "-c" {
		t.Fatalf("unexpected zsh interactive args: %v", argsPOSIX)
	}
	if !strings.Contains(argsPOSIX[3], "$PATH") {
		t.Fatalf("expected POSIX PATH command, got %q", argsPOSIX[3])
	}

	argsFish := shellProbeArgs("/opt/homebrew/bin/fish", false)
	if len(argsFish) < 2 || argsFish[0] != "-l" || argsFish[1] != "-c" {
		t.Fatalf("unexpected fish login args: %v", argsFish)
	}
	if !strings.Contains(argsFish[2], "string join :") {
		t.Fatalf("expected fish PATH join command, got %q", argsFish[2])
	}
}
