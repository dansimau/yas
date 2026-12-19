package yas

import (
	"os"
	"path/filepath"
	"testing"

	"gotest.tools/v3/assert"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()

	assert.NilError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	assert.NilError(t, os.WriteFile(path, []byte(content), 0o644))
}

func assertNotExists(t *testing.T, path string) {
	t.Helper()

	_, err := os.Lstat(path)
	assert.Assert(t, os.IsNotExist(err), "expected %s not to exist", path)
}

func TestCopyExtraFiles_SourceSymlinkedDirOutsideRepo(t *testing.T) {
	t.Parallel()

	src, dst, outside := t.TempDir(), t.TempDir(), t.TempDir()
	writeTestFile(t, filepath.Join(outside, "secret"), "x")
	writeTestFile(t, filepath.Join(src, ".git", "config"), "x")
	writeTestFile(t, filepath.Join(src, "real", "file"), "x")
	assert.NilError(t, os.Symlink(outside, filepath.Join(src, "out")))
	assert.NilError(t, os.Symlink(".git", filepath.Join(src, "gitalias")))
	assert.NilError(t, os.Symlink("real", filepath.Join(src, "inside")))

	copied, err := copyExtraFiles(src, dst, []string{"out/*", "gitalias/*", "inside/*"})
	assert.ErrorContains(t, err, "outside the repository")
	assert.ErrorContains(t, err, "is inside .git")
	assert.DeepEqual(t, copied, []string{filepath.Join("inside", "file")})
	assertNotExists(t, filepath.Join(dst, "out"))
	assertNotExists(t, filepath.Join(dst, "gitalias"))
}

func TestCopyExtraFiles_LeafSymlinkIsRecreated(t *testing.T) {
	t.Parallel()

	src, dst, outside := t.TempDir(), t.TempDir(), t.TempDir()
	assert.NilError(t, os.Symlink(outside, filepath.Join(src, "out")))

	copied, err := copyExtraFiles(src, dst, []string{"out"})
	assert.NilError(t, err)
	assert.DeepEqual(t, copied, []string{"out"})

	target, err := os.Readlink(filepath.Join(dst, "out"))
	assert.NilError(t, err)
	assert.Equal(t, target, outside)
}

func TestCopyExtraFiles_DestinationSymlinkedDir(t *testing.T) {
	t.Parallel()

	src, dst, outside := t.TempDir(), t.TempDir(), t.TempDir()
	writeTestFile(t, filepath.Join(src, "config", "nested", "secret"), "x")
	assert.NilError(t, os.Symlink(outside, filepath.Join(dst, "config")))

	copied, err := copyExtraFiles(src, dst, []string{"config"})
	assert.ErrorContains(t, err, "config is not a directory in the worktree")
	assert.Equal(t, len(copied), 0)

	entries, err := os.ReadDir(outside)
	assert.NilError(t, err)
	assert.Equal(t, len(entries), 0)
}

func TestCopyExtraFiles_RootWithGlobCharacters(t *testing.T) {
	t.Parallel()

	src := filepath.Join(t.TempDir(), "repo[1]*?")
	dst := t.TempDir()
	writeTestFile(t, filepath.Join(src, ".env"), "x")
	writeTestFile(t, filepath.Join(src, "a.local"), "x")

	copied, err := copyExtraFiles(src, dst, []string{".env", "*.local"})
	assert.NilError(t, err)
	assert.DeepEqual(t, copied, []string{".env", "a.local"})
}

func TestCopyExtraFiles_PreservesDirectoryPermissions(t *testing.T) {
	t.Parallel()

	src, dst := t.TempDir(), t.TempDir()
	writeTestFile(t, filepath.Join(src, "secrets", "nested", "token"), "x")
	assert.NilError(t, os.Chmod(filepath.Join(src, "secrets"), 0o700))
	assert.NilError(t, os.Chmod(filepath.Join(src, "secrets", "nested"), 0o750))

	_, err := copyExtraFiles(src, dst, []string{"secrets"})
	assert.NilError(t, err)

	info, err := os.Stat(filepath.Join(dst, "secrets"))
	assert.NilError(t, err)
	assert.Equal(t, info.Mode().Perm(), os.FileMode(0o700))

	info, err = os.Stat(filepath.Join(dst, "secrets", "nested"))
	assert.NilError(t, err)
	assert.Equal(t, info.Mode().Perm(), os.FileMode(0o750))
}

func TestCopyExtraFiles_RejectsRepositoryRoot(t *testing.T) {
	t.Parallel()

	src, dst := t.TempDir(), t.TempDir()
	writeTestFile(t, filepath.Join(src, "file"), "x")

	copied, err := copyExtraFiles(src, dst, []string{"", "."})
	assert.ErrorContains(t, err, "must be a path inside the repository")
	assert.Equal(t, len(copied), 0)
}

func TestCopyExtraFiles_CopiesEmptyDirectories(t *testing.T) {
	t.Parallel()

	src, dst := t.TempDir(), t.TempDir()
	assert.NilError(t, os.MkdirAll(filepath.Join(src, "runtime", "cache"), 0o755))
	assert.NilError(t, os.Chmod(filepath.Join(src, "runtime", "cache"), 0o700))
	assert.NilError(t, os.MkdirAll(filepath.Join(src, "empty"), 0o755))

	copied, err := copyExtraFiles(src, dst, []string{"runtime", "empty"})
	assert.NilError(t, err)
	assert.Equal(t, len(copied), 0)

	info, err := os.Stat(filepath.Join(dst, "runtime", "cache"))
	assert.NilError(t, err)
	assert.Assert(t, info.IsDir())
	assert.Equal(t, info.Mode().Perm(), os.FileMode(0o700))

	info, err = os.Stat(filepath.Join(dst, "empty"))
	assert.NilError(t, err)
	assert.Assert(t, info.IsDir())
}

func TestCopyExtraFiles_ContinuesAfterUnreadableDirectory(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root can read any directory")
	}

	src, dst := t.TempDir(), t.TempDir()
	private := filepath.Join(src, "config", "a-private")
	writeTestFile(t, filepath.Join(private, "hidden"), "x")
	writeTestFile(t, filepath.Join(src, "config", "z.env"), "x")
	assert.NilError(t, os.Chmod(private, 0o000))
	t.Cleanup(func() { _ = os.Chmod(private, 0o755) })

	copied, err := copyExtraFiles(src, dst, []string{"config"})
	assert.ErrorContains(t, err, "a-private")
	assert.DeepEqual(t, copied, []string{filepath.Join("config", "z.env")})
	assertNotExists(t, filepath.Join(dst, "config", "a-private", "hidden"))
}
