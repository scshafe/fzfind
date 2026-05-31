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
	code := run([]string{"--path", root, "ff"}, &stdout, &stderr)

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
	code := run([]string{"--path", root, "--hidden", "--include", "*.go", "--exclude", "*_test.go", "ff"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("run returned %d, want 0; stderr=%q", code, stderr.String())
	}
	if got, want := nonEmptyLines(stdout.String()), []string{"cmd/fuzzy_finder.go", ".fuzzy_finder.go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("search output = %v, want %v", got, want)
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
