package content

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"fzfind/internal/match"
	"fzfind/internal/walk"
)

const (
	// DefaultMaxFileSize is the per-file cap for in-document search.
	DefaultMaxFileSize  int64 = 1 << 20
	defaultContextLines       = 1
)

const (
	KindContent = "content"
	SkipBinary  = "binary"
	SkipLarge   = "large"
)

// Options controls in-document search over an already scoped file list.
type Options struct {
	Query        string
	Files        []walk.File
	MaxFileSize  int64
	ContextLines int
}

// Result is a content match with file and line metadata.
type Result struct {
	Kind       string
	Path       string
	LineNumber int
	Line       string
	Before     []string
	After      []string
	Score      int
}

// SkippedFile records a file that was intentionally not searched.
type SkippedFile struct {
	Path   string
	Reason string
}

// SearchResult is the complete content search outcome.
type SearchResult struct {
	Matches []Result
	Skipped []SkippedFile
}

// Search scans text files for fuzzy line matches. The caller supplies files from
// walk.Files so include/exclude and hidden-file scoping stays shared.
func Search(opts Options) (SearchResult, error) {
	query := strings.TrimSpace(opts.Query)
	if query == "" {
		return SearchResult{}, errors.New("content query is empty")
	}
	maxSize := opts.MaxFileSize
	if maxSize <= 0 {
		maxSize = DefaultMaxFileSize
	}
	contextLines := opts.ContextLines
	if contextLines < 0 {
		contextLines = 0
	}
	if opts.ContextLines == 0 {
		contextLines = defaultContextLines
	}

	var result SearchResult
	for _, file := range opts.Files {
		matches, skipped, err := searchFile(query, file, maxSize, contextLines)
		if err != nil {
			return SearchResult{}, err
		}
		if skipped != nil {
			result.Skipped = append(result.Skipped, *skipped)
			continue
		}
		result.Matches = append(result.Matches, matches...)
	}
	return result, nil
}

func searchFile(query string, file walk.File, maxSize int64, contextLines int) ([]Result, *SkippedFile, error) {
	info, err := os.Stat(file.AbsolutePath)
	if err != nil {
		return nil, nil, err
	}
	if info.Size() > maxSize {
		return nil, &SkippedFile{Path: file.Path, Reason: SkipLarge}, nil
	}

	data, err := os.ReadFile(file.AbsolutePath)
	if err != nil {
		return nil, nil, err
	}
	if isBinary(data) {
		return nil, &SkippedFile{Path: file.Path, Reason: SkipBinary}, nil
	}

	lines := splitLines(strings.ToValidUTF8(string(data), "?"))
	var results []Result
	for i, line := range lines {
		score, ok := match.Score(query, line)
		if !ok {
			continue
		}
		results = append(results, Result{
			Kind:       KindContent,
			Path:       filepath.ToSlash(file.Path),
			LineNumber: i + 1,
			Line:       line,
			Before:     contextBefore(lines, i, contextLines),
			After:      contextAfter(lines, i, contextLines),
			Score:      score,
		})
	}
	return results, nil, nil
}

func isBinary(data []byte) bool {
	limit := min(len(data), 8000)
	return bytes.IndexByte(data[:limit], 0) >= 0
}

func splitLines(text string) []string {
	if text == "" {
		return nil
	}
	parts := strings.Split(text, "\n")
	if parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	for i := range parts {
		parts[i] = strings.TrimSuffix(parts[i], "\r")
	}
	return parts
}

func contextBefore(lines []string, index, count int) []string {
	start := max(index-count, 0)
	return append([]string(nil), lines[start:index]...)
}

func contextAfter(lines []string, index, count int) []string {
	end := min(index+1+count, len(lines))
	return append([]string(nil), lines[index+1:end]...)
}
