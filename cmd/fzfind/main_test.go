package main

import (
	"bytes"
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
	if got, want := nonEmptyLines(stdout.String()), []string{"cmd/fuzzy_finder.go", "docs/finder-file.go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("search output = %v, want %v", got, want)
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
	if got, want := nonEmptyLines(stdout.String()), []string{".fuzzy_finder.go", "cmd/fuzzy_finder.go"}; !reflect.DeepEqual(got, want) {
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
	if got, want := nonEmptyLines(stdout.String()), []string{"alpha_test.md"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("config output = %v, want %v", got, want)
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"--path", root, "--include", "*.go", "--optional-mode", "boost", "--max-results", "2", "--require", "alpha", "--optional", "test"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run returned %d, want 0; stderr=%q", code, stderr.String())
	}
	if got, want := nonEmptyLines(stdout.String()), []string{"alpha_test.go", "alpha.go"}; !reflect.DeepEqual(got, want) {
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
	if got, want := nonEmptyLines(stdout.String()), []string{"docs/guide.txt:2:find this needle"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("content output = %v, want %v", got, want)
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
	if got, want := nonEmptyLines(stdout.String()), []string{"alpha_test.go", "alpha.go"}; !reflect.DeepEqual(got, want) {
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
	if got, want := nonEmptyLines(stdout.String()), []string{"alpha_test.go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("any-mode output = %v, want %v", got, want)
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"--path", root, "-r", "alpha", "-o", "test", "-o", "doc", "--optional-mode", "all"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run returned %d, want 0; stderr=%q", code, stderr.String())
	}
	if got := nonEmptyLines(stdout.String()); len(got) != 0 {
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
	if got, want := nonEmptyLines(stdout.String()), []string{"docs/guide.txt:1:needle here"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("scoped content output = %v, want %v", got, want)
	}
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
