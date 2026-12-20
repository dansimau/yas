package yas

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// extraFilesReservedDirs are top-level directories that are never copied into
// a worktree, even when a pattern matches them: git's own data and yas's
// (which contains the worktrees themselves).
var extraFilesReservedDirs = []string{".git", ".yas"}

// copyExtraFiles copies the files matching the configured ExtraFiles patterns
// from the primary worktree (srcRoot) into a newly created worktree (dstRoot).
// It is meant for files git does not check out, such as a gitignored ".env".
//
// Patterns are paths relative to the root of the repository and may contain
// glob characters (see filepath.Match). A pattern matching a directory copies
// it recursively, empty directories included. Files that already exist in the worktree (e.g. because they
// are tracked) are left alone, and patterns that match nothing are skipped.
//
// Symlinks are recreated rather than followed, and neither side may escape
// through one: a match reached through a symlinked directory that leads out of
// the repository (or into a reserved directory) is refused, as is writing
// through anything in the worktree that is not a real directory. Directories
// created in the worktree get the permissions of their source.
//
// It returns the relative paths of the files it copied. Problems are
// collected rather than stopping the copy, so one bad pattern or unreadable
// file does not prevent the others from being copied.
func copyExtraFiles(srcRoot, dstRoot string, patterns []string) ([]string, error) {
	var (
		copied []string
		errs   []error
	)

	realSrcRoot, err := filepath.EvalSymlinks(srcRoot)
	if err != nil {
		return nil, err
	}

	seen := map[string]bool{}

	for _, pattern := range patterns {
		clean := filepath.Clean(filepath.FromSlash(pattern))
		if clean == "." || !filepath.IsLocal(clean) {
			errs = append(errs, fmt.Errorf("%q: must be a path inside the repository", pattern))

			continue
		}

		matches, err := filepath.Glob(filepath.Join(globEscape(srcRoot), clean))
		if err != nil {
			errs = append(errs, fmt.Errorf("%q: %w", pattern, err))

			continue
		}

		for _, match := range matches {
			if err := checkExtraFileSource(realSrcRoot, match); err != nil {
				errs = append(errs, fmt.Errorf("%q: %w", pattern, err))

				continue
			}

			err := filepath.WalkDir(match, func(src string, entry fs.DirEntry, err error) error {
				if err != nil {
					// Report what could not be read and carry on with its
					// siblings.
					errs = append(errs, err)

					if entry != nil && entry.IsDir() {
						return filepath.SkipDir
					}

					return nil
				}

				rel, err := filepath.Rel(srcRoot, src)
				if err != nil {
					return err
				}

				if isExtraFilesReserved(rel) {
					if entry.IsDir() {
						return filepath.SkipDir
					}

					return nil
				}

				if entry.IsDir() {
					// Create directories as they are met, so that empty ones
					// are copied too.
					if err := ensureExtraFileDir(srcRoot, dstRoot, rel); err != nil {
						errs = append(errs, fmt.Errorf("%s: %w", rel, err))

						return filepath.SkipDir
					}

					return nil
				}

				if seen[rel] {
					return nil
				}

				seen[rel] = true

				didCopy, err := copyExtraFile(srcRoot, dstRoot, rel, entry)
				if err != nil {
					errs = append(errs, fmt.Errorf("%s: %w", rel, err))
				} else if didCopy {
					copied = append(copied, rel)
				}

				return nil
			})
			if err != nil {
				errs = append(errs, fmt.Errorf("%q: %w", pattern, err))
			}
		}
	}

	return copied, errors.Join(errs...)
}

// isExtraFilesReserved reports whether the relative path is, or is inside, one
// of the reserved top-level directories.
func isExtraFilesReserved(rel string) bool {
	first, _, _ := strings.Cut(rel, string(filepath.Separator))
	for _, reserved := range extraFilesReservedDirs {
		if first == reserved {
			return true
		}
	}

	return false
}

// globEscape escapes the glob metacharacters in a path so that filepath.Glob
// treats it literally.
func globEscape(path string) string {
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`).Replace(path)
}

// checkExtraFileSource verifies that a glob match really lives in the
// repository: following the symlinks in its parent directories must lead
// neither outside the repository nor into a reserved directory. The match
// itself may be a symlink (it is recreated, not followed).
func checkExtraFileSource(realSrcRoot, match string) error {
	realParent, err := filepath.EvalSymlinks(filepath.Dir(match))
	if err != nil {
		return err
	}

	rel, err := filepath.Rel(realSrcRoot, realParent)
	if err != nil {
		return err
	}

	if !filepath.IsLocal(rel) {
		return fmt.Errorf("%s is outside the repository (through a symlink)", match)
	}

	if isExtraFilesReserved(rel) {
		return fmt.Errorf("%s is inside %s (through a symlink)", match, rel)
	}

	return nil
}

// ensureExtraFileDir makes sure the directory relDir exists in the worktree,
// creating missing levels with the permissions of the corresponding source
// directory (plus owner access, so files can be created in it). It fails if
// an existing level is not a real directory, e.g. a symlink checked out by the
// branch, so that nothing is written outside the worktree.
func ensureExtraFileDir(srcRoot, dstRoot, relDir string) error {
	if relDir == "." {
		return nil
	}

	if err := ensureExtraFileDir(srcRoot, dstRoot, filepath.Dir(relDir)); err != nil {
		return err
	}

	dst := filepath.Join(dstRoot, relDir)

	info, err := os.Lstat(dst)
	if err == nil {
		if !info.IsDir() {
			return fmt.Errorf("%s is not a directory in the worktree", relDir)
		}

		return nil
	}

	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	srcInfo, err := os.Stat(filepath.Join(srcRoot, relDir))
	if err != nil {
		return err
	}

	return os.Mkdir(dst, srcInfo.Mode().Perm()|0o700)
}

// copyExtraFile copies a single regular file or symlink (rel, relative to both
// roots), creating parent directories as needed. It reports false without an
// error when the destination already exists or the source is neither a
// regular file nor a symlink.
func copyExtraFile(srcRoot, dstRoot, rel string, entry fs.DirEntry) (bool, error) {
	src := filepath.Join(srcRoot, rel)
	dst := filepath.Join(dstRoot, rel)

	info, err := entry.Info()
	if err != nil {
		return false, err
	}

	isSymlink := info.Mode()&fs.ModeSymlink != 0
	if !isSymlink && !info.Mode().IsRegular() {
		return false, nil
	}

	if err := ensureExtraFileDir(srcRoot, dstRoot, filepath.Dir(rel)); err != nil {
		return false, err
	}

	if _, err := os.Lstat(dst); err == nil {
		return false, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}

	if isSymlink {
		target, err := os.Readlink(src)
		if err != nil {
			return false, err
		}

		return true, os.Symlink(target, dst)
	}

	in, err := os.Open(src)
	if err != nil {
		return false, err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return false, err
	}

	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()

		return false, err
	}

	return true, out.Close()
}
