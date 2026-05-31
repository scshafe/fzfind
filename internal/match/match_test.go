package match

import (
	"reflect"
	"testing"
)

func TestRankOrdersFilenameMatchesByScore(t *testing.T) {
	results := Rank("ff", []string{
		"docs/finder-file.go",
		"cmd/fuzzy_finder.go",
		"README.md",
	})

	if got, want := resultPaths(results), []string{"cmd/fuzzy_finder.go", "docs/finder-file.go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Rank() = %v, want %v", got, want)
	}
}

func TestRankUsesPathForDeterministicTies(t *testing.T) {
	results := Rank("ab", []string{
		"z/ab.go",
		"a/ab.go",
		"m/ab.go",
	})

	if got, want := resultPaths(results), []string{"a/ab.go", "m/ab.go", "z/ab.go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Rank() tie order = %v, want %v", got, want)
	}
}

func TestScoreRejectsNonSubsequence(t *testing.T) {
	if _, ok := Score("fz", "finder.go"); ok {
		t.Fatal("Score() matched non-subsequence query")
	}
}

func resultPaths(results []Result) []string {
	paths := make([]string, len(results))
	for i, result := range results {
		paths[i] = result.Path
	}
	return paths
}
