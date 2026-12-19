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
// it recursively. Files that already exist in the worktree (e.g. because they
// are tracked) are left alone, and patterns that match nothing are skipped.
//
// It returns the relative paths of the files it copied. Problems are
// collected rather than stopping the copy, so one bad pattern or unreadable
// file does not prevent the others from being copied.
func copyExtraFiles(srcRoot, dstRoot string, patterns []string) ([]string, error) {
	var (
		copied []string
		errs   []error
	)

	seen := map[string]bool{}

	for _, pattern := range patterns {
		clean := filepath.Clean(filepath.FromSlash(pattern))
		if !filepath.IsLocal(clean) {
			errs = append(errs, fmt.Errorf("%q: must be a path inside the repository", pattern))

			continue
		}

		matches, err := filepath.Glob(filepath.Join(srcRoot, clean))
		if err != nil {
			errs = append(errs, fmt.Errorf("%q: %w", pattern, err))

			continue
		}

		for _, match := range matches {
			err := filepath.WalkDir(match, func(src string, entry fs.DirEntry, err error) error {
				if err != nil {
					return err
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

				if entry.IsDir() || seen[rel] {
					return nil
				}

				seen[rel] = true

				didCopy, err := copyExtraFile(src, filepath.Join(dstRoot, rel), entry)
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

// copyExtraFile copies a single regular file or symlink, creating parent
// directories as needed. It reports false without an error when the
// destination already exists or the source is neither a regular file nor a
// symlink.
func copyExtraFile(src, dst string, entry fs.DirEntry) (bool, error) {
	if _, err := os.Lstat(dst); err == nil {
		return false, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}

	info, err := entry.Info()
	if err != nil {
		return false, err
	}

	isSymlink := info.Mode()&fs.ModeSymlink != 0
	if !isSymlink && !info.Mode().IsRegular() {
		return false, nil
	}

	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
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
