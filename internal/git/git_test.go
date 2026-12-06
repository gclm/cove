package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func initSyntheticRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Cove Test",
			"GIT_AUTHOR_EMAIL=test@cove.local",
			"GIT_COMMITTER_NAME=Cove Test",
			"GIT_COMMITTER_EMAIL=test@cove.local",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}

	run("init", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "hello.go"), []byte("package demo\n\nfunc Hello() string { return \"old\" }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "remove_me.txt"), []byte("bye\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("DEMO_FLAG=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "hello.go", "remove_me.txt")
	run("commit", "-m", "initial commit")
	return dir
}

func TestWorktreeLifecycleAndDiffs(t *testing.T) {
	ctx := context.Background()
	repoDir := initSyntheticRepo(t)

	info, err := InspectRepo(ctx, repoDir)
	if err != nil {
		t.Fatalf("InspectRepo failed: %v", err)
	}
	if info.BaseBranch != "main" {
		t.Fatalf("expected base branch main, got %q", info.BaseBranch)
	}

	wtDir := filepath.Join(t.TempDir(), "wt-rate-limit")
	branch, actualWt, logs, err := CreateWorktree(ctx, info.Root, wtDir, "task/rate-limit", info.BaseBranch, true)
	if err != nil {
		t.Fatalf("CreateWorktree failed: %v (logs: %v)", err, logs)
	}
	if branch != "task/rate-limit" || actualWt != wtDir {
		t.Fatalf("expected branch task/rate-limit at %s, got %q at %s", wtDir, branch, actualWt)
	}

	// Creating a second worktree with the exact same branch & target path must
	// automatically pick a non-colliding suffix for both branch and directory.
	branch2, actualWt2, _, err := CreateWorktree(ctx, info.Root, wtDir, "task/rate-limit", info.BaseBranch, false)
	if err != nil {
		t.Fatalf("second CreateWorktree collision fallback failed: %v", err)
	}
	if branch2 == branch || actualWt2 == actualWt {
		t.Fatalf("expected unique branch & path on collision, got %q / %s", branch2, actualWt2)
	}
	if err := RemoveWorktree(ctx, info.Root, actualWt2, branch2); err != nil {
		t.Fatalf("RemoveWorktree(2) failed: %v", err)
	}

	// Verify ListWorktrees discovers the linked worktree (and excludes main root).
	wts, err := ListWorktrees(ctx, info.Root)
	if err != nil {
		t.Fatalf("ListWorktrees failed: %v", err)
	}
	if len(wts) != 1 || wts[0].Branch != "task/rate-limit" {
		t.Fatalf("expected 1 linked worktree on task/rate-limit, got %+v", wts)
	}

	// Verify .env was symlinked into the worktree.
	if fi, err := os.Lstat(filepath.Join(wtDir, ".env")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("expected .env symlink in worktree, err=%v", err)
	}

	// Modify one file, add one new untracked file, delete one file.
	if err := os.WriteFile(filepath.Join(wtDir, "hello.go"), []byte("package demo\n\nfunc Hello() string { return \"new\" }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wtDir, "added.go"), []byte("package demo\n\nconst Added = true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(wtDir, "remove_me.txt")); err != nil {
		t.Fatal(err)
	}

	changes, err := StatusAndDiffs(ctx, wtDir, info.BaseBranch)
	if err != nil {
		t.Fatalf("StatusAndDiffs failed: %v", err)
	}
	byPath := map[string]FileChange{}
	for _, ch := range changes {
		byPath[ch.Path] = ch
	}
	if ch, ok := byPath["hello.go"]; !ok || ch.ChangeKind != "M" || ch.OldContent == ch.NewContent {
		t.Fatalf("expected modified hello.go diff, got %+v", ch)
	}
	if ch, ok := byPath["added.go"]; !ok || ch.ChangeKind != "A" || ch.OldContent != "" || ch.NewContent == "" {
		t.Fatalf("expected added added.go diff, got %+v", ch)
	}
	if ch, ok := byPath["remove_me.txt"]; !ok || ch.ChangeKind != "D" || ch.OldContent == "" || ch.NewContent != "" {
		t.Fatalf("expected deleted remove_me.txt diff, got %+v", ch)
	}

	// Clean up the worktree and branch.
	if err := RemoveWorktree(ctx, info.Root, wtDir, branch); err != nil {
		t.Fatalf("RemoveWorktree failed: %v", err)
	}
	if _, err := os.Stat(wtDir); !os.IsNotExist(err) {
		t.Fatalf("expected worktree directory to be removed")
	}
}

func TestCreateWorktreeOnEmptyUnbornRepo(t *testing.T) {
	ctx := context.Background()
	emptyRepo := t.TempDir()
	cmd := exec.Command("git", "init", "-b", "main")
	cmd.Dir = emptyRepo
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, string(out))
	}

	wtDir := filepath.Join(t.TempDir(), "orphan-task")
	branch, actualWt, logs, err := CreateWorktree(ctx, emptyRepo, wtDir, "task/new-task", "main", false)
	if err != nil {
		t.Fatalf("CreateWorktree on unborn repo failed: %v (logs: %v)", err, logs)
	}
	if branch != "task/new-task" || actualWt != wtDir {
		t.Fatalf("unexpected branch/path: %q / %s", branch, actualWt)
	}
	if err := os.WriteFile(filepath.Join(actualWt, "README.md"), []byte("# demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	changes, err := StatusAndDiffs(ctx, actualWt, "main")
	if err != nil {
		t.Fatalf("StatusAndDiffs on orphan worktree failed: %v", err)
	}
	if len(changes) != 1 || changes[0].Path != "README.md" || changes[0].ChangeKind != "A" {
		t.Fatalf("expected added README.md in orphan worktree, got %+v", changes)
	}
}

func TestCreateWorktreeRejectsRelativePath(t *testing.T) {
	ctx := context.Background()
	repo := t.TempDir()
	cmd := exec.Command("git", "init", "-b", "main")
	cmd.Dir = repo
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, string(out))
	}

	// Passing a branch name like "main" as worktreePath (e.g. swapped args) must fail cleanly.
	if _, _, _, err := CreateWorktree(ctx, repo, "main", "feat/demo", "main", false); err == nil {
		t.Fatalf("expected CreateWorktree to reject relative worktreePath")
	}
}

func TestStatusAndDiffsIgnoresCommittedBranchHistoryFromOtherBase(t *testing.T) {
	ctx := context.Background()
	repo := initSyntheticRepo(t)
	run := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Cove Test",
			"GIT_AUTHOR_EMAIL=test@cove.local",
			"GIT_COMMITTER_NAME=Cove Test",
			"GIT_COMMITTER_EMAIL=test@cove.local",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, string(out))
		}
	}

	// Create a diverged release branch "v2" with several committed files unrelated to the user's task.
	run(repo, "checkout", "-b", "v2")
	for name, body := range map[string]string{
		"ci.yml":       "on: [push]\n",
		"release.yml":  "name: Release\n",
		"CHANGELOG.md": "# v2.0.0\n",
	} {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run(repo, "add", "-A")
	run(repo, "commit", "-m", "v2 branch commits")
	run(repo, "checkout", "main")

	// Create a worktree forked from v2, then query StatusAndDiffs with repo default baseBranch="main".
	wtDir := filepath.Join(t.TempDir(), "swift-harbor")
	_, actualWt, _, err := CreateWorktree(ctx, repo, wtDir, "feat/swift-harbor", "v2", false)
	if err != nil {
		t.Fatalf("CreateWorktree from v2: %v", err)
	}

	// Clean working tree must report 0 changes even though v2 differs from main.
	changes, err := StatusAndDiffs(ctx, actualWt, "main")
	if err != nil {
		t.Fatalf("StatusAndDiffs clean: %v", err)
	}
	if len(changes) != 0 {
		t.Fatalf("expected 0 working tree changes on clean v2 worktree, got %d (%+v)", len(changes), changes)
	}

	// Editing a single file must surface ONLY that file, never historical v2 commits.
	if err := os.WriteFile(filepath.Join(actualWt, "hello.go"), []byte("package demo\n\nfunc Hello() string { return \"v2-edit\" }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	changes, err = StatusAndDiffs(ctx, actualWt, "main")
	if err != nil {
		t.Fatalf("StatusAndDiffs dirty: %v", err)
	}
	if len(changes) != 1 || changes[0].Path != "hello.go" || changes[0].ChangeKind != "M" {
		t.Fatalf("expected only hello.go modified, got %+v", changes)
	}
}

func TestDiffSinceRefCapturesCommittedTurnEdits(t *testing.T) {
	ctx := context.Background()
	repo := initSyntheticRepo(t)
	beforeHead := HeadSHA(ctx, repo)
	if beforeHead == "" {
		t.Fatal("expected non-empty initial HEAD SHA")
	}

	if err := os.WriteFile(filepath.Join(repo, "hello.go"), []byte("package demo\n\nfunc Hello() string { return \"committed\" }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "added.go"), []byte("package demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "hello.go", "added.go"}, {"commit", "-m", "turn edits"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Cove Test",
			"GIT_AUTHOR_EMAIL=test@cove.local",
			"GIT_COMMITTER_NAME=Cove Test",
			"GIT_COMMITTER_EMAIL=test@cove.local",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}

	afterHead := HeadSHA(ctx, repo)
	if afterHead == "" || afterHead == beforeHead {
		t.Fatalf("expected HEAD to advance, before=%q after=%q", beforeHead, afterHead)
	}
	if !IsAncestor(ctx, repo, beforeHead, afterHead) {
		t.Fatalf("expected beforeHead %q to be ancestor of afterHead %q", beforeHead, afterHead)
	}

	// Working tree is clean vs HEAD (only untracked .env exists), so hello.go and added.go aren't in StatusAndDiffs,
	// while DiffSinceRef(beforeHead) captures both committed files cleanly.
	committed, err := DiffSinceRef(ctx, repo, beforeHead)
	if err != nil {
		t.Fatalf("DiffSinceRef: %v", err)
	}
	found := map[string]bool{}
	for _, ch := range committed {
		found[ch.Path] = true
	}
	if !found["hello.go"] || !found["added.go"] {
		t.Fatalf("expected hello.go and added.go in DiffSinceRef, got %+v", committed)
	}
}
