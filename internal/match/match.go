package match

import (
	"path/filepath"
	"slices"
	"strings"
)

// Result is a ranked filename match.
type Result struct {
	Path  string
	Name  string
	Score int
}

// Rank scores candidate paths against query and returns matching paths ordered
// by descending score, then path for deterministic ties.
func Rank(query string, paths []string) []Result {
	var results []Result
	for _, path := range paths {
		name := filepath.Base(path)
		score, ok := Score(query, name)
		if !ok {
			continue
		}
		results = append(results, Result{Path: path, Name: name, Score: score})
	}
	slices.SortFunc(results, func(a, b Result) int {
		if a.Score != b.Score {
			return b.Score - a.Score
		}
		return strings.Compare(a.Path, b.Path)
	})
	return results
}

// Score returns a positive score when query is a case-insensitive subsequence of
// name. Consecutive and word-boundary matches score higher; earlier and tighter
// matches score higher.
func Score(query, name string) (int, bool) {
	query = strings.TrimSpace(query)
	if query == "" {
		return 0, false
	}

	queryRunes := []rune(strings.ToLower(query))
	nameRunes := []rune(name)
	lowerName := []rune(strings.ToLower(name))

	score := 0
	prev := -1
	first := -1
	searchFrom := 0
	for _, want := range queryRunes {
		idx := -1
		for i := searchFrom; i < len(lowerName); i++ {
			if lowerName[i] == want {
				idx = i
				break
			}
		}
		if idx == -1 {
			return 0, false
		}
		if first == -1 {
			first = idx
		}

		score += 20
		if idx == 0 || isBoundary(nameRunes[idx-1]) {
			score += 12
		}
		if prev >= 0 {
			gap := idx - prev - 1
			if gap == 0 {
				score += 18
			} else {
				score -= gap
			}
		}

		prev = idx
		searchFrom = idx + 1
	}

	if strings.EqualFold(query, name) {
		score += 100
	}
	score -= first * 2
	score -= len(nameRunes) - len(queryRunes)
	if score < 1 {
		score = 1
	}
	return score, true
}

func isBoundary(r rune) bool {
	switch r {
	case '-', '_', '.', ' ', '/', '\\':
		return true
	default:
		return false
	}
}
