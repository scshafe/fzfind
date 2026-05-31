package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRunHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := run([]string{"--help"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("run returned %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), "Usage: fzfind") {
		t.Fatalf("help output missing usage: %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := run([]string{"--version"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("run returned %d, want 0", code)
	}
	if got := strings.TrimSpace(stdout.String()); got != "fzfind "+version {
		t.Fatalf("version output = %q, want %q", got, "fzfind "+version)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunSearchPrintsRankedFileNames(t *testing.T) {
	root := t.TempDir()
	writeSearchFile(t, root, "cmd/fuzzy_finder.go")
	writeSearchFile(t, root, "docs/finder-file.go")
	writeSearchFile(t, root, "vendor/fuzzy_finder.go")
	writeSearchFile(t, root, ".fuzzy_finder.go")

	var stdout, stderr bytes.Buffer
	code := run([]string{"--path", root, "f.*f"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("run returned %d, want 0; stderr=%q", code, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	const want = "score=    1.00  kind=filename  path=cmd/fuzzy_finder.go\n" +
		"score=    1.00  kind=filename  path=docs/finder-file.go\n"
	if got := stdout.String(); got != want {
		t.Fatalf("search output = %q, want %q", got, want)
	}
}

func TestRunSearchSupportsIncludeExcludeAndHidden(t *testing.T) {
	root := t.TempDir()
	writeSearchFile(t, root, ".fuzzy_finder.go")
	writeSearchFile(t, root, "cmd/fuzzy_finder.go")
	writeSearchFile(t, root, "cmd/fuzzy_finder_test.go")

	var stdout, stderr bytes.Buffer
	code := run([]string{"--path", root, "--hidden", "--include", "*.go", "--exclude", "*_test.go", "f.*f"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("run returned %d, want 0; stderr=%q", code, stderr.String())
	}
	if got, want := humanPaths(stdout.String()), []string{".fuzzy_finder.go", "cmd/fuzzy_finder.go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("search output = %v, want %v", got, want)
	}
}

func TestRunConfigPrecedenceDefaultsFileAndFlags(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	writeSearchConfig(t, root, `{
		"include": ["*.md"],
		"search": {"optional_mode": "any", "optional_weight": 50},
		"ranking": {"max_results": 1}
	}`)
	writeSearchFile(t, root, "alpha.go")
	writeSearchFile(t, root, "alpha_test.go")
	writeSearchFile(t, root, "alpha.md")
	writeSearchFile(t, root, "alpha_test.md")

	var stdout, stderr bytes.Buffer
	code := run([]string{"--path", root, "--require", "alpha", "--optional", "test"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("run returned %d, want 0; stderr=%q", code, stderr.String())
	}
	if got, want := humanPaths(stdout.String()), []string{"alpha_test.md"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("config output = %v, want %v", got, want)
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"--path", root, "--include", "*.go", "--optional-mode", "boost", "--max-results", "2", "--require", "alpha", "--optional", "test"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run returned %d, want 0; stderr=%q", code, stderr.String())
	}
	if got, want := humanPaths(stdout.String()), []string{"alpha_test.go", "alpha.go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("flag override output = %v, want %v", got, want)
	}
}

func TestRunRejectsInvalidConfig(t *testing.T) {
	root := t.TempDir()
	configPath := filepath.Join(root, "fzfind.json")
	if err := os.WriteFile(configPath, []byte(`{"search":{"optional_mode":"sometimes"}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{"--path", root, "--config", configPath, "alpha"}, &stdout, &stderr)

	if code != 2 {
		t.Fatalf("run returned %d, want 2", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "optional_mode") {
		t.Fatalf("stderr = %q, want config validation error", stderr.String())
	}
}

func TestRunContentSearchPrintsFileLineAndMatch(t *testing.T) {
	root := t.TempDir()
	writeSearchFileWithContent(t, root, "docs/guide.txt", []byte("intro\nfind this needle\n"))
	writeSearchFileWithContent(t, root, "docs/skip.md", []byte("needle in markdown\n"))
	writeSearchFileWithContent(t, root, "vendor/guide.txt", []byte("needle in vendor\n"))

	var stdout, stderr bytes.Buffer
	code := run([]string{"--path", root, "--content", "--include", "*.txt", "needle"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("run returned %d, want 0; stderr=%q", code, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	if got := stdout.String(); !strings.Contains(got, "kind=content") || !strings.Contains(got, "path=docs/guide.txt  line=2:find this needle") {
		t.Fatalf("content output = %q, want stable content path and line context", got)
	}
}

func TestRunRegexQueryRanksOptionalBoosts(t *testing.T) {
	root := t.TempDir()
	writeSearchFile(t, root, "alpha.go")
	writeSearchFile(t, root, "alpha_test.go")
	writeSearchFile(t, root, "beta_test.go")

	var stdout, stderr bytes.Buffer
	code := run([]string{"--path", root, "--require", "alpha", "--optional", "test:100"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("run returned %d, want 0; stderr=%q", code, stderr.String())
	}
	if got, want := humanPaths(stdout.String()), []string{"alpha_test.go", "alpha.go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("search output = %v, want %v", got, want)
	}
}

func TestRunRegexQueryOptionalModes(t *testing.T) {
	root := t.TempDir()
	writeSearchFile(t, root, "alpha.go")
	writeSearchFile(t, root, "alpha_test.go")
	writeSearchFile(t, root, "alpha_doc.go")

	var stdout, stderr bytes.Buffer
	code := run([]string{"--path", root, "-r", "alpha", "-o", "test", "--optional-mode", "any"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("run returned %d, want 0; stderr=%q", code, stderr.String())
	}
	if got, want := humanPaths(stdout.String()), []string{"alpha_test.go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("any-mode output = %v, want %v", got, want)
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"--path", root, "-r", "alpha", "-o", "test", "-o", "doc", "--optional-mode", "all"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run returned %d, want 0; stderr=%q", code, stderr.String())
	}
	if got := humanPaths(stdout.String()); len(got) != 0 {
		t.Fatalf("all-mode output = %v, want no matches", got)
	}
}

func TestRunRegexQueryScopesContentSearch(t *testing.T) {
	root := t.TempDir()
	writeSearchFileWithContent(t, root, "docs/guide.txt", []byte("needle here\n"))
	writeSearchFileWithContent(t, root, "docs/notes.txt", []byte("guide needle here\n"))

	var stdout, stderr bytes.Buffer
	code := run([]string{"--path", root, "--content", "--require", "name:guide", "--require", "content:needle"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("run returned %d, want 0; stderr=%q", code, stderr.String())
	}
	if got, want := humanPaths(stdout.String()), []string{"docs/guide.txt"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("scoped content output = %v, want %v", got, want)
	}
}

func TestRunJSONOutputIsValidStableAndDocumented(t *testing.T) {
	root := t.TempDir()
	writeSearchFileWithContent(t, root, "docs/guide.txt", []byte("needle here\n"))
	writeSearchFileWithContent(t, root, "image.bin", []byte{'n', 'e', 0, 'd', 'l', 'e'})

	var stdout, stderr bytes.Buffer
	args := []string{"--path", root, "--content", "--json", "needle"}
	code := run(args, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("run returned %d, want 0; stderr=%q stdout=%q", code, stderr.String(), stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	var doc jsonDocument
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("json output is invalid: %v\n%s", err, stdout.String())
	}
	if len(doc.Errors) != 0 {
		t.Fatalf("errors = %v, want none", doc.Errors)
	}
	if len(doc.Matches) != 1 {
		t.Fatalf("matches = %+v, want one", doc.Matches)
	}
	match := doc.Matches[0]
	if match.Path != "docs/guide.txt" || match.Kind != "content" || match.Line == nil || *match.Line != 1 || match.MatchedText != "needle here" || match.Score <= 0 {
		t.Fatalf("match = %+v, want documented content fields", match)
	}
	if got, want := doc.Skips, []jsonSkip{{Path: "image.bin", Reason: "binary"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("skips = %+v, want %+v", got, want)
	}

	first := stdout.String()
	stdout.Reset()
	stderr.Reset()
	code = run(args, &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("second run returned %d stderr=%q", code, stderr.String())
	}
	if got := stdout.String(); got != first {
		t.Fatalf("json output changed between runs:\nfirst=%s\nsecond=%s", first, got)
	}
}

type jsonDocument struct {
	Matches []jsonMatch `json:"matches"`
	Skips   []jsonSkip  `json:"skips"`
	Errors  []jsonError `json:"errors"`
}

type jsonMatch struct {
	Path        string  `json:"path"`
	Score       float64 `json:"score"`
	Kind        string  `json:"kind"`
	Line        *int    `json:"line"`
	MatchedText string  `json:"matched_text"`
}

type jsonSkip struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

type jsonError struct {
	Message string `json:"message"`
}

func TestRunRejectsInvalidRegex(t *testing.T) {
	root := t.TempDir()
	writeSearchFile(t, root, "alpha.go")

	var stdout, stderr bytes.Buffer
	code := run([]string{"--path", root, "--require", "["}, &stdout, &stderr)

	if code != 2 {
		t.Fatalf("run returned %d, want 2", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "required pattern") {
		t.Fatalf("stderr = %q, want invalid required regex error", stderr.String())
	}
}

func writeSearchFile(t *testing.T, root, rel string) {
	writeSearchFileWithContent(t, root, rel, []byte("x"))
}

func writeSearchFileWithContent(t *testing.T, root, rel string, data []byte) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeSearchConfig(t *testing.T, root, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, ".fzfind.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func nonEmptyLines(s string) []string {
	var lines []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func humanPaths(s string) []string {
	var paths []string
	for _, line := range nonEmptyLines(s) {
		_, after, ok := strings.Cut(line, "path=")
		if !ok {
			continue
		}
		path, _, _ := strings.Cut(after, "  ")
		paths = append(paths, path)
	}
	return paths
}
