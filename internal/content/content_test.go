package content

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"fzfind/internal/query"
	"fzfind/internal/walk"
)

func TestSearchFindsMatchingLinesWithReferencesAndContext(t *testing.T) {
	root := t.TempDir()
	file := writeContentFile(t, root, "notes.txt", []byte("before\nneedle in the middle\nafter\n"))

	result, err := Search(Options{Query: "needle", Files: []walk.File{file}})
	if err != nil {
		t.Fatal(err)
	}

	if len(result.Matches) != 1 {
		t.Fatalf("matches = %v, want one match", result.Matches)
	}
	got := result.Matches[0]
	if got.Kind != KindContent || got.Path != "notes.txt" || got.LineNumber != 2 || got.Line != "needle in the middle" || got.Score <= 0 {
		t.Fatalf("match metadata = %+v, want content notes.txt line 2 with positive score", got)
	}
	if !reflect.DeepEqual(got.Before, []string{"before"}) {
		t.Fatalf("before context = %v, want [before]", got.Before)
	}
	if !reflect.DeepEqual(got.After, []string{"after"}) {
		t.Fatalf("after context = %v, want [after]", got.After)
	}
}

func TestSearchSkipsBinaryFiles(t *testing.T) {
	root := t.TempDir()
	file := writeContentFile(t, root, "image.bin", []byte{'n', 'e', 0, 'd', 'l', 'e'})

	result, err := Search(Options{Query: "needle", Files: []walk.File{file}})
	if err != nil {
		t.Fatal(err)
	}

	if len(result.Matches) != 0 {
		t.Fatalf("matches = %v, want none", result.Matches)
	}
	if got, want := result.Skipped, []SkippedFile{{Path: "image.bin", Reason: SkipBinary}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("skipped = %v, want %v", got, want)
	}
}

func TestSearchSkipsLargeFiles(t *testing.T) {
	root := t.TempDir()
	file := writeContentFile(t, root, "large.txt", []byte("needle is here but too large"))

	result, err := Search(Options{Query: "needle", Files: []walk.File{file}, MaxFileSize: 8})
	if err != nil {
		t.Fatal(err)
	}

	if len(result.Matches) != 0 {
		t.Fatalf("matches = %v, want none", result.Matches)
	}
	if got, want := result.Skipped, []SkippedFile{{Path: "large.txt", Reason: SkipLarge}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("skipped = %v, want %v", got, want)
	}
}

func TestSearchHandlesNonUTF8Gracefully(t *testing.T) {
	root := t.TempDir()
	file := writeContentFile(t, root, "latin-ish.txt", []byte{'b', 'a', 'd', ' ', 0xff, ' ', 'n', 'e', 'e', 'd', 'l', 'e', '\n'})

	result, err := Search(Options{Query: "needle", Files: []walk.File{file}})
	if err != nil {
		t.Fatal(err)
	}

	if len(result.Matches) != 1 {
		t.Fatalf("matches = %v, want one match", result.Matches)
	}
	if got, want := result.Matches[0].Line, "bad ? needle"; got != want {
		t.Fatalf("line = %q, want %q", got, want)
	}
}

func TestSearchRanksOptionalRegexBoosts(t *testing.T) {
	root := t.TempDir()
	plain := writeContentFile(t, root, "plain.txt", []byte("needle only\n"))
	boosted := writeContentFile(t, root, "boosted.txt", []byte("needle with bonus\n"))
	querySpec, err := query.Compile([]string{"needle"}, []string{"bonus:50"}, query.ScopeBoth, query.ModeBoost)
	if err != nil {
		t.Fatal(err)
	}

	result, err := Search(Options{QuerySpec: querySpec, Files: []walk.File{plain, boosted}})
	if err != nil {
		t.Fatal(err)
	}

	if got, want := resultPaths(result.Matches), []string{"boosted.txt", "plain.txt"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ranked paths = %v, want %v", got, want)
	}
}

func writeContentFile(t *testing.T, root, rel string, data []byte) walk.File {
	t.Helper()
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return walk.File{Path: rel, AbsolutePath: abs}
}

func resultPaths(results []Result) []string {
	paths := make([]string, len(results))
	for i, result := range results {
		paths[i] = result.Path
	}
	return paths
}
