package test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dansimau/yas/pkg/gocmdtester"
	"github.com/dansimau/yas/pkg/stringutil"
	"github.com/dansimau/yas/pkg/testutil"
	"github.com/dansimau/yas/pkg/yas"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

func TestWorktree_SwitchToExistingWorktree(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()

	cli := gocmdtester.FromPath(t, "../cmd/yas/main.go",
		gocmdtester.WithWorkingDir(tempDir),
	)

	// Create main repo with two branches and worktree
	worktreePath := filepath.Join(tempDir, "worktrees", "feature-a")
	testutil.ExecOrFail(t, tempDir, `
		git init --initial-branch=main
		touch main
		git add main
		git commit -m "main-0"

		git checkout -b feature-a
		touch a
		git add a
		git commit -m "feature-a-0"

		git checkout main
		git worktree add `+worktreePath+` feature-a
	`)

	// Initialize yas
	assert.NilError(t, cli.Run("config", "set", "--trunk-branch=main").Err())
	assert.NilError(t, cli.Run("add", "feature-a", "--parent=main").Err())

	// Try to switch to feature-a with YAS_SHELL_EXEC set
	tempFile := filepath.Join(t.TempDir(), "shell-exec")

	cliWithEnv := gocmdtester.FromPath(t, "../cmd/yas/main.go",
		gocmdtester.WithWorkingDir(tempDir),
		gocmdtester.WithEnv("YAS_SHELL_EXEC", tempFile),
	)

	assert.NilError(t, cliWithEnv.Run("branch", "feature-a").Err())

	// Verify the temp file contains the cd command
	content, err := os.ReadFile(tempFile)
	assert.NilError(t, err)

	contentStr := string(content)
	assert.Assert(t, cmp.Contains(contentStr, "cd "))
	assert.Assert(t, cmp.Contains(contentStr, "worktrees/feature-a"))
	assert.Assert(t, cmp.Contains(contentStr, "echo "))
	assert.Assert(t, cmp.Contains(contentStr, "Switched to branch"))
}

func TestWorktree_FallbackToCheckoutWhenNoWorktree(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()

	cli := gocmdtester.FromPath(t, "../cmd/yas/main.go",
		gocmdtester.WithWorkingDir(tempDir),
	)

	// Create main repo with two branches but no worktrees
	testutil.ExecOrFail(t, tempDir, `
		git init --initial-branch=main
		touch main
		git add main
		git commit -m "main-0"

		git checkout -b feature-a
		touch a
		git add a
		git commit -m "feature-a-0"

		git checkout main
	`)

	// Initialize yas
	assert.NilError(t, cli.Run("config", "set", "--trunk-branch=main").Err())
	assert.NilError(t, cli.Run("add", "feature-a", "--parent=main").Err())

	// Try to switch to feature-a (should fall back to normal checkout)
	tempFile := filepath.Join(t.TempDir(), "shell-exec")

	cliWithEnv := gocmdtester.FromPath(t, "../cmd/yas/main.go",
		gocmdtester.WithWorkingDir(tempDir),
		gocmdtester.WithEnv("YAS_SHELL_EXEC", tempFile),
	)

	assert.NilError(t, cliWithEnv.Run("branch", "feature-a").Err())

	// Verify we're on feature-a branch now (normal checkout happened)
	output := mustExecOutput(tempDir, "git", "branch", "--show-current")
	assert.Equal(t, strings.TrimSpace(output), "feature-a")

	// Verify the temp file is empty or doesn't exist (no cd command was written)
	content, err := os.ReadFile(tempFile)
	if err == nil {
		assert.Equal(t, string(content), "")
	}
	// If file doesn't exist, that's also fine - it means nothing was written
}

func TestWorktree_ErrorWhenHookNotInstalled(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()

	cli := gocmdtester.FromPath(t, "../cmd/yas/main.go",
		gocmdtester.WithWorkingDir(tempDir),
	)

	// Create main repo with worktree
	testutil.ExecOrFail(t, tempDir, `
		git init --initial-branch=main
		touch main
		git add main
		git commit -m "main-0"

		git checkout -b feature-a
		touch a
		git add a
		git commit -m "feature-a-0"

		git checkout main

		# Add worktree
		git worktree add worktrees feature-a
	`)

	// Initialize yas
	assert.NilError(t, cli.Run("config", "set", "--trunk-branch=main").Err())
	assert.NilError(t, cli.Run("add", "feature-a", "--parent=main").Err())

	// Try to switch to feature-a WITHOUT YAS_SHELL_EXEC set
	result := cli.Run("branch", "feature-a")
	assert.Equal(t, result.ExitCode(), 1)

	stderr := result.Stderr()
	assert.Assert(t, cmp.Contains(stderr, "YAS_SHELL_EXEC environment variable not set"))
	assert.Assert(t, cmp.Contains(stderr, "install the yas shell hook"))
	assert.Assert(t, cmp.Contains(stderr, "yas hook bash"))
	assert.Assert(t, cmp.Contains(stderr, "yas hook zsh"))
}

func TestHook_BashOutputsHookCode(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()

	cli := gocmdtester.FromPath(t, "../cmd/yas/main.go",
		gocmdtester.WithWorkingDir(tempDir),
	)

	result := cli.Run("hook", "bash")
	assert.NilError(t, result.Err())
	assert.Equal(t, result.Stderr(), "")

	stdout := result.Stdout()
	// Verify the hook code contains expected elements
	assert.Assert(t, cmp.Contains(stdout, "yas() {"))
	assert.Assert(t, cmp.Contains(stdout, "YAS_SHELL_EXEC"))
	assert.Assert(t, cmp.Contains(stdout, "mktemp"))
	assert.Assert(t, cmp.Contains(stdout, "command yas"))
	assert.Assert(t, cmp.Contains(stdout, "source"))
	assert.Assert(t, cmp.Contains(stdout, "rm -f"))
}

func TestHook_ZshOutputsHookCode(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()

	cli := gocmdtester.FromPath(t, "../cmd/yas/main.go",
		gocmdtester.WithWorkingDir(tempDir),
	)

	result := cli.Run("hook", "zsh")
	assert.NilError(t, result.Err())
	assert.Equal(t, result.Stderr(), "")

	stdout := result.Stdout()
	// Verify the hook code contains expected elements
	assert.Assert(t, cmp.Contains(stdout, "yas() {"))
	assert.Assert(t, cmp.Contains(stdout, "YAS_SHELL_EXEC"))
	assert.Assert(t, cmp.Contains(stdout, "mktemp"))
	assert.Assert(t, cmp.Contains(stdout, "command yas"))
	assert.Assert(t, cmp.Contains(stdout, "source"))
	assert.Assert(t, cmp.Contains(stdout, "rm -f"))
}

func TestWorktree_SwitchFromWorktreeToMainBranch(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()

	cli := gocmdtester.FromPath(t, "../cmd/yas/main.go",
		gocmdtester.WithWorkingDir(tempDir),
	)

	// Create main repo with a branch that has a worktree
	worktreePath := filepath.Join(tempDir, "worktrees", "feature-a")
	testutil.ExecOrFail(t, tempDir, `
		git init --initial-branch=main
		touch main
		git add main
		git commit -m "main-0"

		git checkout -b feature-a
		touch a
		git add a
		git commit -m "feature-a-0"

		git checkout main
		git worktree add `+worktreePath+` feature-a
	`)

	// Initialize yas
	assert.NilError(t, cli.Run("config", "set", "--trunk-branch=main").Err())
	assert.NilError(t, cli.Run("add", "feature-a", "--parent=main").Err())

	// Now try to switch to main from within the worktree
	tempFile := filepath.Join(t.TempDir(), "shell-exec")

	cliInWorktree := gocmdtester.FromPath(t, "../cmd/yas/main.go",
		gocmdtester.WithWorkingDir(worktreePath),
		gocmdtester.WithEnv("YAS_SHELL_EXEC", tempFile),
	)

	// Run yas branch from worktree directory
	assert.NilError(t, cliInWorktree.Run("branch", "main").Err())

	// Verify the temp file contains switch to main branch
	content, err := os.ReadFile(tempFile)
	assert.NilError(t, err)

	contentStr := string(content)
	// "yas br main" happens when we need to switch back to the main branch
	assert.Assert(t, cmp.Contains(contentStr, "yas br main"))
}

func TestWorktree_SwitchFromWorktreeToAnotherNonWorktreeBranch(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()

	cli := gocmdtester.FromPath(t, "../cmd/yas/main.go",
		gocmdtester.WithWorkingDir(tempDir),
	)

	// Create main repo with multiple branches and worktree for feature-a
	worktreePath := filepath.Join(tempDir, "worktrees", "feature-a")
	testutil.ExecOrFail(t, tempDir, `
		git init --initial-branch=main
		touch main
		git add main
		git commit -m "main-0"

		git checkout -b feature-a
		touch a
		git add a
		git commit -m "feature-a-0"

		git checkout main
		git checkout -b feature-b
		touch b
		git add b
		git commit -m "feature-b-0"

		git checkout main
		git worktree add `+worktreePath+` feature-a
	`)

	// Initialize yas
	assert.NilError(t, cli.Run("config", "set", "--trunk-branch=main").Err())
	assert.NilError(t, cli.Run("add", "feature-a", "--parent=main").Err())
	assert.NilError(t, cli.Run("add", "feature-b", "--parent=main").Err())

	// Now try to switch to feature-b from within feature-a worktree
	tempFile := filepath.Join(t.TempDir(), "shell-exec")

	cliInWorktree := gocmdtester.FromPath(t, "../cmd/yas/main.go",
		gocmdtester.WithWorkingDir(worktreePath),
		gocmdtester.WithEnv("YAS_SHELL_EXEC", tempFile),
	)

	// Run yas branch from worktree directory
	assert.NilError(t, cliInWorktree.Run("branch", "feature-b").Err())

	// Verify the temp file contains cd to primary repo and yas br command
	content, err := os.ReadFile(tempFile)
	assert.NilError(t, err)

	contentStr := string(content)
	assert.Assert(t, cmp.Contains(contentStr, "cd "))
	assert.Assert(t, cmp.Contains(contentStr, tempDir))
	assert.Assert(t, cmp.Contains(contentStr, "yas"))
	assert.Assert(t, cmp.Contains(contentStr, "br"))
	assert.Assert(t, cmp.Contains(contentStr, "feature-b"))
}

func TestWorktree_CreateBranchWithWorktreeFlag(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()

	// Create main repo
	testutil.ExecOrFail(t, tempDir, `
		git init --initial-branch=main
		touch main
		git add main
		git commit -m "main-0"
	`)

	// Set up shell exec env
	tempFile := filepath.Join(t.TempDir(), "shell-exec")

	cli := gocmdtester.FromPath(t, "../cmd/yas/main.go",
		gocmdtester.WithWorkingDir(tempDir),
		gocmdtester.WithEnv("YAS_SHELL_EXEC", tempFile),
	)

	// Initialize yas
	assert.NilError(t, cli.Run("config", "set", "--trunk-branch=main").Err())

	// Create a new branch with --worktree flag
	assert.NilError(t, cli.Run("branch", "feature-a", "--worktree").Err())

	// Verify the worktree was created at the correct path
	worktreePath := filepath.Join(tempDir, ".yas", "worktrees", "feature-a")
	info, err := os.Stat(worktreePath)
	assert.NilError(t, err)
	assert.Assert(t, info.IsDir())

	// Verify the branch was created
	output := mustExecOutput(tempDir, "git", "branch", "--list", "feature-a")
	assert.Assert(t, cmp.Contains(output, "feature-a"))

	// Verify the shell exec file contains cd command to the worktree
	content, err := os.ReadFile(tempFile)
	assert.NilError(t, err)

	contentStr := string(content)
	assert.Assert(t, cmp.Contains(contentStr, "cd "))
	assert.Assert(t, cmp.Contains(contentStr, ".yas/worktrees/feature-a"))
}

func TestWorktree_CreateBranchWithWorktreeFlagAndPrefix(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()

	// Create main repo
	testutil.ExecOrFail(t, tempDir, `
		git init --initial-branch=main
		git config user.email "testuser@example.com"
		touch main
		git add main
		git commit -m "main-0"
	`)

	// Set up shell exec env
	tempFile := filepath.Join(t.TempDir(), "shell-exec")

	cli := gocmdtester.FromPath(t, "../cmd/yas/main.go",
		gocmdtester.WithWorkingDir(tempDir),
		gocmdtester.WithEnv("YAS_SHELL_EXEC", tempFile),
	)

	// Initialize yas with AutoPrefixBranch enabled
	assert.NilError(t, cli.Run("config", "set", "--trunk-branch=main", "--auto-prefix-branch").Err())

	// Create a new branch with --worktree flag
	assert.NilError(t, cli.Run("branch", "feature-a", "--worktree").Err())

	// Verify the worktree was created with prefixed name
	worktreePath := filepath.Join(tempDir, ".yas", "worktrees", "testuser", "feature-a")
	info, err := os.Stat(worktreePath)
	assert.NilError(t, err)
	assert.Assert(t, info.IsDir())

	// Verify the branch was created with prefix
	output := mustExecOutput(tempDir, "git", "branch", "--list", "testuser/feature-a")
	assert.Assert(t, cmp.Contains(output, "testuser/feature-a"))

	// Verify the parent relationship was tracked
	assert.NilError(t, cli.Run("stack").Err())
}

func TestWorktree_CreateBranchWithWorktreeAndStagedChanges(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()

	// Create main repo
	testutil.ExecOrFail(t, tempDir, `
		git init --initial-branch=main
		touch main
		git add main
		git commit -m "main-0"
	`)

	// Set up shell exec env
	tempFile := filepath.Join(t.TempDir(), "shell-exec")

	cli := gocmdtester.FromPath(t, "../cmd/yas/main.go",
		gocmdtester.WithWorkingDir(tempDir),
		gocmdtester.WithEnv("YAS_SHELL_EXEC", tempFile),
		// Set editor to be non-interactive to prevent the command from hanging
		gocmdtester.WithEnv("EDITOR", `sh -c 'echo "Add staged changes" > "$1"' --`),
	)

	// Initialize yas
	assert.NilError(t, cli.Run("config", "set", "--trunk-branch=main").Err())

	// Create a staged change
	testutil.ExecOrFail(t, tempDir, `
		touch staged-file
		git add staged-file
	`)

	// Create a new branch with --worktree flag
	assert.NilError(t, cli.Run("branch", "feature-a", "--worktree").Err())

	// Verify the worktree was created at the correct path
	worktreePath := filepath.Join(tempDir, ".yas", "worktrees", "feature-a")
	info, err := os.Stat(worktreePath)
	assert.NilError(t, err)
	assert.Assert(t, info.IsDir())

	// Verify the branch was created
	output := mustExecOutput(tempDir, "git", "branch", "--list", "feature-a")
	assert.Assert(t, cmp.Contains(output, "feature-a"))

	// Verify the staged changes were committed
	output = mustExecOutput(tempDir, "git", "log", "--oneline", "feature-a")
	assert.Assert(t, cmp.Contains(output, "Add staged changes"))

	// Verify the shell exec file contains cd command to the worktree
	content, err := os.ReadFile(tempFile)
	assert.NilError(t, err)

	contentStr := string(content)
	assert.Assert(t, cmp.Contains(contentStr, "cd "))
	assert.Assert(t, cmp.Contains(contentStr, ".yas/worktrees/feature-a"))
}

func TestWorktree_CreateWorktreeForExistingBranch(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()

	// Create main repo with an existing branch
	testutil.ExecOrFail(t, tempDir, `
		git init --initial-branch=main
		touch main
		git add main
		git commit -m "main-0"

		git checkout -b feature-a
		touch a
		git add a
		git commit -m "feature-a-0"

		git checkout main
	`)

	// Set up shell exec env
	tempFile := filepath.Join(t.TempDir(), "shell-exec")

	cli := gocmdtester.FromPath(t, "../cmd/yas/main.go",
		gocmdtester.WithWorkingDir(tempDir),
		gocmdtester.WithEnv("YAS_SHELL_EXEC", tempFile),
	)

	// Initialize yas
	assert.NilError(t, cli.Run("config", "set", "--trunk-branch=main").Err())
	assert.NilError(t, cli.Run("add", "feature-a", "--parent=main").Err())

	// Create worktree for existing branch with --worktree flag
	assert.NilError(t, cli.Run("branch", "feature-a", "--worktree").Err())

	// Verify worktree WAS created
	worktreePath := filepath.Join(tempDir, ".yas", "worktrees", "feature-a")
	info, err := os.Stat(worktreePath)
	assert.NilError(t, err)
	assert.Assert(t, info.IsDir())

	// Verify the shell exec file contains cd command to the worktree
	content, err := os.ReadFile(tempFile)
	assert.NilError(t, err)

	contentStr := string(content)
	assert.Assert(t, cmp.Contains(contentStr, "cd "))
	assert.Assert(t, cmp.Contains(contentStr, ".yas/worktrees/feature-a"))
}

func TestWorktree_CreateWorktreeForRemoteOnlyBranchMiddleOfStack(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	fakeOrigin := t.TempDir()

	testutil.ExecOrFail(t, tempDir, stringutil.MustInterpolate(`
		# Set up "remote" bare repository
		git init --bare {{.fakeOrigin}}

		# Initialize local repo with main branch
		git init --initial-branch=main
		git remote add origin {{.fakeOrigin}}

		touch main
		git add main
		git commit -m "main-0"

		# Create topic-a branch and push to origin
		git checkout -b topic-a
		touch a
		git add a
		git commit -m "topic-a-0"
		git push origin topic-a

		# Create topic-c branch and push to origin
		git checkout -b topic-b
		touch b
		git add b
		git commit -m "topic-b-0"
		git push origin topic-b

		# Delete local branches to simulate remote-only branch
		git checkout main
		git branch -D topic-a
		git branch -D topic-b

		# Fetch remote refs so local repo knows about origin/topic-a
		git fetch origin
	`, map[string]string{
		"fakeOrigin": fakeOrigin,
	}))

	// Verify topic-b doesn't exist locally
	localBranchExists := strings.TrimSpace(mustExecOutput(tempDir, "sh", "-c", "git branch --list topic-b"))
	assert.Equal(t, localBranchExists, "")

	// Set up shell exec env
	tempFile := filepath.Join(t.TempDir(), "shell-exec")

	cli := gocmdtester.FromPath(t, "../cmd/yas/main.go",
		gocmdtester.WithWorkingDir(tempDir),
		gocmdtester.WithEnv("YAS_SHELL_EXEC", tempFile),
	)

	mockGitHubPRForBranch(cli, "topic-b", yas.PullRequestMetadata{
		URL:         "https://github.com/test/test/pull/42",
		BaseRefName: "topic-a",
	})

	// Initialize yas
	assert.NilError(t, cli.Run("config", "set", "--trunk-branch=main").Err())

	// Create worktree for remote-only branch with --worktree flag
	assert.NilError(t, cli.Run("branch", "topic-b", "--worktree").Err())

	// Verify worktree was created at correct path
	worktreePath := filepath.Join(tempDir, ".yas", "worktrees", "topic-b")
	info, err := os.Stat(worktreePath)
	assert.NilError(t, err)
	assert.Assert(t, info.IsDir())

	// Verify local branch now exists
	localBranch := strings.TrimSpace(mustExecOutput(tempDir, "git", "branch", "--list", "topic-b"))
	assert.Assert(t, cmp.Contains(localBranch, "topic-b"))

	// Verify local branch tracks remote
	remote := strings.TrimSpace(mustExecOutput(tempDir, "git", "config", "branch.topic-b.remote"))
	assert.Equal(t, remote, "origin")

	// Verify the shell exec file contains cd command to the worktree
	content, err := os.ReadFile(tempFile)
	assert.NilError(t, err)

	contentStr := string(content)
	assert.Assert(t, cmp.Contains(contentStr, "cd "))
	assert.Assert(t, cmp.Contains(contentStr, ".yas/worktrees/topic-b"))

	// Verify the branch is now tracked in YAS metadata by checking list output
	result := cli.Run("list")
	assert.NilError(t, result.Err())
	stdout := result.Stdout()

	// The branch should appear in the list output and have the associated PR URL
	assert.Assert(t, cmp.Contains(stdout, "topic-b"), "branch should appear in list output")
	assert.Assert(t, cmp.Contains(stdout, "[https://github.com/test/test/pull/42]"), "PR URL should appear in list output")
}

func TestWorktree_CreateWorktreeFromInsideWorktree(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()

	// Create main repo with feature-a branch and a worktree for it
	worktreePathA := filepath.Join(tempDir, ".yas", "worktrees", "feature-a")
	testutil.ExecOrFail(t, tempDir, `
		git init --initial-branch=main
		touch main
		git add main
		git commit -m "main-0"

		git checkout -b feature-a
		touch a
		git add a
		git commit -m "feature-a-0"

		git checkout main
		mkdir -p .yas/worktrees
		git worktree add `+worktreePathA+` feature-a
	`)

	// Initialize yas from main repo
	cliMain := gocmdtester.FromPath(t, "../cmd/yas/main.go",
		gocmdtester.WithWorkingDir(tempDir),
	)
	assert.NilError(t, cliMain.Run("config", "set", "--trunk-branch=main").Err())
	assert.NilError(t, cliMain.Run("add", "feature-a", "--parent=main").Err())

	// Now run branch --worktree from inside the worktree
	tempFile := filepath.Join(t.TempDir(), "shell-exec")
	cliInWorktree := gocmdtester.FromPath(t, "../cmd/yas/main.go",
		gocmdtester.WithWorkingDir(worktreePathA),
		gocmdtester.WithEnv("YAS_SHELL_EXEC", tempFile),
	)

	// Create a new branch with --worktree flag from inside existing worktree
	assert.NilError(t, cliInWorktree.Run("branch", "feature-b", "--worktree").Err())

	// This tests the bug fix: the new worktree should be created in the primary repo,
	// NOT nested inside the current worktree
	// Previously it would create at: tempDir/.yas/worktrees/feature-a/.yas/worktrees/feature-b
	// Fixed behavior creates at: tempDir/.yas/worktrees/feature-b
	worktreePathB := filepath.Join(tempDir, ".yas", "worktrees", "feature-b")
	info, err := os.Stat(worktreePathB)
	assert.NilError(t, err, "worktree should be created in primary repo location")
	assert.Assert(t, info.IsDir())

	// Verify the worktree was NOT created nested inside the current worktree
	nestedPath := filepath.Join(worktreePathA, ".yas", "worktrees", "feature-b")
	_, err = os.Stat(nestedPath)
	assert.Assert(t, os.IsNotExist(err), "worktree should NOT be nested inside current worktree")

	// Verify the branch was created
	output := mustExecOutput(tempDir, "git", "branch", "--list", "feature-b")
	assert.Assert(t, cmp.Contains(output, "feature-b"))

	// Verify the shell exec file contains cd command to the correct worktree path
	content, err := os.ReadFile(tempFile)
	assert.NilError(t, err)

	contentStr := string(content)
	assert.Assert(t, cmp.Contains(contentStr, "cd "))
	// The path should be in the primary repo, not nested
	assert.Assert(t, cmp.Contains(contentStr, tempDir+"/.yas/worktrees/feature-b"))
}

// TestWorktree_SwitchToTrunkWithWorktreeBranchConfig tests that switching to the trunk
// branch with worktree-branch config enabled does NOT try to create a new worktree.
// This was a bug where `yas br master` would fail with:
// "fatal: 'master' is already used by worktree at '/path/to/primary'".
func TestWorktree_SwitchToTrunkWithWorktreeBranchConfig(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()

	// Create main repo with a feature branch
	testutil.ExecOrFail(t, tempDir, `
		git init --initial-branch=main
		touch main
		git add main
		git commit -m "main-0"

		git checkout -b feature-a
		touch a
		git add a
		git commit -m "feature-a-0"

		git checkout main
	`)

	// Initialize yas with worktree-branch config enabled
	cli := gocmdtester.FromPath(t, "../cmd/yas/main.go",
		gocmdtester.WithWorkingDir(tempDir),
	)
	assert.NilError(t, cli.Run("config", "set", "--trunk-branch=main").Err())
	assert.NilError(t, cli.Run("config", "set", "--worktree-branch").Err())
	assert.NilError(t, cli.Run("add", "feature-a", "--parent=main").Err())

	// Create worktree for feature-a (this should work)
	tempFile := filepath.Join(t.TempDir(), "shell-exec")
	cliWithEnv := gocmdtester.FromPath(t, "../cmd/yas/main.go",
		gocmdtester.WithWorkingDir(tempDir),
		gocmdtester.WithEnv("YAS_SHELL_EXEC", tempFile),
	)
	assert.NilError(t, cliWithEnv.Run("branch", "feature-a").Err())

	// Verify worktree was created for feature-a
	worktreePathA := filepath.Join(tempDir, ".yas", "worktrees", "feature-a")
	_, err := os.Stat(worktreePathA)
	assert.NilError(t, err, "worktree should be created for feature-a")

	// Now try to switch to trunk (main) from the feature-a worktree
	// This should NOT try to create a worktree - trunk stays in primary
	tempFile2 := filepath.Join(t.TempDir(), "shell-exec2")
	cliInWorktree := gocmdtester.FromPath(t, "../cmd/yas/main.go",
		gocmdtester.WithWorkingDir(worktreePathA),
		gocmdtester.WithEnv("YAS_SHELL_EXEC", tempFile2),
	)

	// This should succeed (previously would fail with "branch already used by worktree")
	assert.NilError(t, cliInWorktree.Run("branch", "main").Err())

	// Verify no worktree was created for main
	worktreePathMain := filepath.Join(tempDir, ".yas", "worktrees", "main")
	_, err = os.Stat(worktreePathMain)
	assert.Assert(t, os.IsNotExist(err), "worktree should NOT be created for trunk branch")

	// Verify the shell exec contains command to switch to primary repo
	content, err := os.ReadFile(tempFile2)
	assert.NilError(t, err)

	contentStr := string(content)
	// Should switch to primary repo and run yas br main there
	assert.Assert(t, cmp.Contains(contentStr, "yas br main"))
}

// TestWorktree_CreateBranchFromTrunkInsideWorktree reproduces
// https://github.com/dansimau/yas/issues/109: running `yas br <new> --parent
// main` from inside a linked worktree (with worktree-branch enabled) must not
// touch the current worktree's checkout. Previously the new branch was checked
// out in place, and yas then failed trying to switch back to main (held by the
// primary worktree), leaving the current worktree on the wrong branch.
func TestWorktree_CreateBranchFromTrunkInsideWorktree(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()

	worktreePathA := filepath.Join(tempDir, ".yas", "worktrees", "feature-a")
	testutil.ExecOrFail(t, tempDir, `
		git init --initial-branch=main
		touch main
		git add main
		git commit -m "main-0"

		git checkout -b feature-a
		touch a
		git add a
		git commit -m "feature-a-0"

		git checkout main
		mkdir -p .yas/worktrees
		git worktree add `+worktreePathA+` feature-a
	`)

	cliMain := gocmdtester.FromPath(t, "../cmd/yas/main.go",
		gocmdtester.WithWorkingDir(tempDir),
	)
	assert.NilError(t, cliMain.Run("config", "set", "--trunk-branch=main").Err())
	assert.NilError(t, cliMain.Run("config", "set", "--worktree-branch").Err())
	assert.NilError(t, cliMain.Run("add", "feature-a", "--parent=main").Err())

	tempFile := filepath.Join(t.TempDir(), "shell-exec")
	cliInWorktree := gocmdtester.FromPath(t, "../cmd/yas/main.go",
		gocmdtester.WithWorkingDir(worktreePathA),
		gocmdtester.WithEnv("YAS_SHELL_EXEC", tempFile),
	)

	result := cliInWorktree.Run("branch", "feature-b", "--parent=main")
	assert.NilError(t, result.Err(), result.Stderr())

	// The worktree we ran from must still be on its own branch
	output := mustExecOutput(worktreePathA, "git", "branch", "--show-current")
	assert.Equal(t, strings.TrimSpace(output), "feature-a")

	// The primary worktree must still be on main
	output = mustExecOutput(tempDir, "git", "branch", "--show-current")
	assert.Equal(t, strings.TrimSpace(output), "main")

	// The new branch got its own worktree, based on main (not feature-a)
	worktreePathB := filepath.Join(tempDir, ".yas", "worktrees", "feature-b")
	output = mustExecOutput(worktreePathB, "git", "branch", "--show-current")
	assert.Equal(t, strings.TrimSpace(output), "feature-b")

	output = mustExecOutput(tempDir, "git", "rev-parse", "feature-b")
	mainHash := mustExecOutput(tempDir, "git", "rev-parse", "main")
	assert.Equal(t, strings.TrimSpace(output), strings.TrimSpace(mainHash))

	// And the shell is sent to the new worktree
	content, err := os.ReadFile(tempFile)
	assert.NilError(t, err)
	assert.Assert(t, cmp.Contains(string(content), "cd "))
	assert.Assert(t, cmp.Contains(string(content), ".yas/worktrees/feature-b"))
}

func TestWorktree_CopiesExtraFiles(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()

	testutil.ExecOrFail(t, tempDir, `
		git init --initial-branch=main
		printf '.env\n*.local\nsecrets/\n' > .gitignore
		echo tracked-committed > tracked
		git add .gitignore tracked
		git commit -m "main-0"

		echo SECRET=1 > .env
		chmod 600 .env
		echo a > a.local
		mkdir -p secrets/nested
		echo key > secrets/nested/key
		ln -s nested/key secrets/link
		echo tracked-modified > tracked
	`)

	cli := gocmdtester.FromPath(t, "../cmd/yas/main.go",
		gocmdtester.WithWorkingDir(tempDir),
		gocmdtester.WithEnv("YAS_SHELL_EXEC", filepath.Join(t.TempDir(), "shell-exec")),
	)

	assert.NilError(t, cli.Run("config", "set", "--trunk-branch=main",
		"--extra-files=.env, *.local,secrets,tracked,missing,../outside,.yas").Err())

	// The setting is stored as a list in the config file
	configBytes, err := os.ReadFile(filepath.Join(tempDir, ".yas", "yas.yaml"))
	assert.NilError(t, err)
	assert.Assert(t, cmp.Contains(string(configBytes), "extraFiles:\n- .env\n"))

	result := cli.Run("branch", "feature-a", "--worktree")
	assert.NilError(t, result.Err())
	assert.Assert(t, result.StderrContains("Copied extra files into worktree"), result.Stderr())
	assert.Assert(t, result.StderrContains(`"../outside": must be a path inside the repository`), result.Stderr())

	worktreePath := filepath.Join(tempDir, ".yas", "worktrees", "feature-a")

	content, err := os.ReadFile(filepath.Join(worktreePath, ".env"))
	assert.NilError(t, err)
	assert.Equal(t, string(content), "SECRET=1\n")

	info, err := os.Stat(filepath.Join(worktreePath, ".env"))
	assert.NilError(t, err)
	assert.Equal(t, info.Mode().Perm(), os.FileMode(0o600))

	content, err = os.ReadFile(filepath.Join(worktreePath, "a.local"))
	assert.NilError(t, err)
	assert.Equal(t, string(content), "a\n")

	content, err = os.ReadFile(filepath.Join(worktreePath, "secrets", "nested", "key"))
	assert.NilError(t, err)
	assert.Equal(t, string(content), "key\n")

	target, err := os.Readlink(filepath.Join(worktreePath, "secrets", "link"))
	assert.NilError(t, err)
	assert.Equal(t, target, "nested/key")

	// Files git checked out are not overwritten
	content, err = os.ReadFile(filepath.Join(worktreePath, "tracked"))
	assert.NilError(t, err)
	assert.Equal(t, string(content), "tracked-committed\n")

	// yas's own directory is never copied
	_, err = os.Lstat(filepath.Join(worktreePath, ".yas"))
	assert.Assert(t, os.IsNotExist(err))

	// Clearing the setting removes it from the config
	assert.NilError(t, cli.Run("config", "set", "--extra-files=").Err())

	configBytes, err = os.ReadFile(filepath.Join(tempDir, ".yas", "yas.yaml"))
	assert.NilError(t, err)
	assert.Assert(t, !strings.Contains(string(configBytes), "extraFiles"))
}
