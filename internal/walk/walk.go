package walk

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

var defaultIgnoredDirs = []string{
	".git",
	".hg",
	".svn",
	".cache",
	"node_modules",
	"vendor",
	"dist",
	"build",
	"target",
}

// File is a candidate file discovered under a root.
type File struct {
	// Path is the clean slash-separated path relative to the root.
	Path string
	// AbsolutePath is the filesystem path suitable for opening the file.
	AbsolutePath string
}

// Options controls local filesystem traversal.
type Options struct {
	Root          string
	Includes      []string
	Excludes      []string
	IncludeHidden bool
	IgnoredDirs   []string
}

// DefaultIgnoredDirs returns the ignored directory names used when Options does
// not provide an explicit IgnoredDirs list.
func DefaultIgnoredDirs() []string {
	return slices.Clone(defaultIgnoredDirs)
}

// Files returns all regular files under opts.Root that pass include/exclude
// filters. Results are sorted by relative path for deterministic callers.
func Files(opts Options) ([]File, error) {
	root := opts.Root
	if root == "" {
		root = "."
	}

	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(absRoot)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("walk root is not a directory")
	}

	ignoredDirs := opts.IgnoredDirs
	if ignoredDirs == nil {
		ignoredDirs = defaultIgnoredDirs
	}
	ignored := make(map[string]struct{}, len(ignoredDirs))
	for _, dir := range ignoredDirs {
		ignored[dir] = struct{}{}
	}

	var files []File
	err = filepath.WalkDir(absRoot, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == absRoot {
			return nil
		}

		rel, err := filepath.Rel(absRoot, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(filepath.Clean(rel))
		name := entry.Name()

		if entry.IsDir() {
			if _, ok := ignored[name]; ok {
				return filepath.SkipDir
			}
			if !opts.IncludeHidden && isHiddenPath(rel) {
				return filepath.SkipDir
			}
			if matchesAny(opts.Excludes, rel, name) {
				return filepath.SkipDir
			}
			return nil
		}

		if entry.Type()&fs.ModeType != 0 {
			return nil
		}
		if !opts.IncludeHidden && isHiddenPath(rel) {
			return nil
		}
		if matchesAny(opts.Excludes, rel, name) {
			return nil
		}
		if len(opts.Includes) > 0 && !matchesAny(opts.Includes, rel, name) {
			return nil
		}

		files = append(files, File{Path: rel, AbsolutePath: path})
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(files, func(a, b File) int {
		return strings.Compare(a.Path, b.Path)
	})
	return files, nil
}

func isHiddenPath(path string) bool {
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		if strings.HasPrefix(part, ".") && part != "." && part != ".." {
			return true
		}
	}
	return false
}

func matchesAny(patterns []string, relPath, name string) bool {
	for _, pattern := range patterns {
		if matchPattern(pattern, relPath, name) {
			return true
		}
	}
	return false
}

func matchPattern(pattern, relPath, name string) bool {
	pattern = filepath.ToSlash(filepath.Clean(strings.TrimSpace(pattern)))
	if pattern == "." || pattern == "" {
		return false
	}

	target := name
	if strings.Contains(pattern, "/") {
		target = relPath
	}
	matched, err := filepath.Match(pattern, target)
	if err == nil && matched {
		return true
	}
	if !strings.ContainsAny(pattern, "*?[") {
		return target == pattern || relPath == pattern || strings.HasPrefix(relPath, strings.TrimSuffix(pattern, "/")+"/")
	}
	return false
}
