package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"fzfind/internal/config"
	"fzfind/internal/output"
	"fzfind/internal/remote"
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
	for _, want := range []string{"Search flags:", "Query flags:", "Output/config flags:", "Remote flags:", "--json", "--server", "serve", "--dry-run"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("help output missing %q: %q", want, stdout.String())
		}
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunUsageErrorsAreConsistent(t *testing.T) {
	root := t.TempDir()
	var stdout, stderr bytes.Buffer

	code := run([]string{"--path", root, "--definitely-unknown"}, &stdout, &stderr)

	if code != 2 {
		t.Fatalf("run returned %d, want 2", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if got := stderr.String(); !strings.Contains(got, "fzfind: flag provided but not defined") || !strings.Contains(got, "Try 'fzfind --help' for usage.") {
		t.Fatalf("stderr = %q, want consistent usage error and help hint", got)
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"--path", root}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("run returned %d, want 2", code)
	}
	if got := stderr.String(); !strings.Contains(got, "fzfind: expected one query or at least one --require") || !strings.Contains(got, "Try 'fzfind --help' for usage.") {
		t.Fatalf("stderr = %q, want consistent missing-query error and help hint", got)
	}
}

func TestRunUsageErrorsCanRenderJSON(t *testing.T) {
	root := t.TempDir()
	var stdout, stderr bytes.Buffer

	code := run([]string{"--path", root, "--json"}, &stdout, &stderr)

	if code != 2 {
		t.Fatalf("run returned %d, want 2", code)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty for JSON errors", stderr.String())
	}
	var doc jsonDocument
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("json error output is invalid: %v\n%s", err, stdout.String())
	}
	if len(doc.Errors) != 1 || !strings.Contains(doc.Errors[0].Message, "expected one query") {
		t.Fatalf("errors = %+v, want missing-query JSON error", doc.Errors)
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
	writeSearchFile(t, root, "config.go")
	writeSearchFile(t, root, "command.go")
	writeSearchFile(t, root, "vendor/config.go")
	writeSearchFile(t, root, ".config.go")

	var stdout, stderr bytes.Buffer
	code := run([]string{"--path", root, "cnfg"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("run returned %d, want 0; stderr=%q", code, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	if got, want := humanPaths(stdout.String()), []string{"config.go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("search output = %v, want %v", got, want)
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"--path", root, "-r", "cnfg"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("regex run returned %d, want 0; stderr=%q", code, stderr.String())
	}
	if got := humanPaths(stdout.String()); len(got) != 0 {
		t.Fatalf("regex output = %v, want no cnfg regex match", got)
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
	if got, want := humanPaths(stdout.String()), []string{"cmd/fuzzy_finder.go", ".fuzzy_finder.go"}; !reflect.DeepEqual(got, want) {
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

func TestServeHandlerSearchesAndAuthenticates(t *testing.T) {
	root := t.TempDir()
	writeSearchFile(t, root, "alpha.go")
	writeSearchFile(t, root, "alpha.md")

	handler := newSearchHTTPHandler("secret")

	health := httptest.NewRecorder()
	handler.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if health.Code != http.StatusOK || strings.TrimSpace(health.Body.String()) != `{"ok":true}` {
		t.Fatalf("health response = %d %q, want ok JSON", health.Code, health.Body.String())
	}

	unauthorized := httptest.NewRecorder()
	handler.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodPost, "/search", strings.NewReader(`{}`)))
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d, want 401", unauthorized.Code)
	}

	body, err := json.Marshal(searchRequest{Path: root, Include: []string{"*.go"}, Query: "alpha", MaxResults: 1})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/search", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer secret")
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("search status = %d, body=%s", res.Code, res.Body.String())
	}
	var doc output.Document
	if err := json.Unmarshal(res.Body.Bytes(), &doc); err != nil {
		t.Fatalf("search response is invalid JSON: %v\n%s", err, res.Body.String())
	}
	if len(doc.Matches) != 1 || doc.Matches[0].Path != "alpha.go" || doc.Matches[0].Kind != output.KindFilename {
		t.Fatalf("matches = %+v, want alpha.go filename match", doc.Matches)
	}
}

func TestRunServerClientModePostsQueryAndPrintsDocument(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var got searchRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/search" {
			t.Fatalf("request = %s %s, want POST /search", r.Method, r.URL.Path)
		}
		if auth := r.Header.Get("Authorization"); auth != "Bearer secret" {
			t.Fatalf("Authorization = %q, want bearer token", auth)
		}
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&got); err != nil {
			t.Fatalf("request body invalid: %v", err)
		}
		_ = output.RenderJSON(w, output.Document{Matches: []output.Match{{Path: "remote.go", Score: 42, Kind: output.KindContent, MatchedText: "needle"}}})
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	code := run([]string{
		"--server", server.URL,
		"--auth-token", "secret",
		"--json",
		"--path", "/ignored/project",
		"--include", "*.go",
		"--exclude", "vendor/**",
		"--hidden",
		"--content",
		"--scope", "content",
		"--optional-mode", "any",
		"--optional-weight", "2",
		"--max-results", "7",
		"--require", "needle",
		"--optional", "bonus:3",
	}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("run returned %d, want 0; stderr=%q stdout=%q", code, stderr.String(), stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	if got.Path != "/ignored/project" || !got.Hidden || !got.Content || got.Scope != "content" || got.OptionalMode != "any" || got.MaxResults != 7 {
		t.Fatalf("request settings = %+v, want CLI values", got)
	}
	if got.OptionalWeight == nil || *got.OptionalWeight != 2 {
		t.Fatalf("optional weight = %v, want 2", got.OptionalWeight)
	}
	if !reflect.DeepEqual(got.Include, []string{"*.go"}) || !reflect.DeepEqual(got.Exclude, []string{"vendor/**"}) || !reflect.DeepEqual(got.Required, []string{"needle"}) || !reflect.DeepEqual(got.Optional, []string{"bonus:3"}) {
		t.Fatalf("request lists = %+v, want encoded CLI lists", got)
	}
	var doc jsonDocument
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("json output is invalid: %v\n%s", err, stdout.String())
	}
	if len(doc.Matches) != 1 || doc.Matches[0].Path != "remote.go" || doc.Matches[0].Kind != output.KindContent {
		t.Fatalf("server output = %+v, want returned document", doc.Matches)
	}
}

func TestRunRemoteDryRunPrintsSSHCommandWithoutExecuting(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	configPath := filepath.Join(root, "fzfind.json")
	if err := os.WriteFile(configPath, []byte(`{
		"include": ["*.go"],
		"search": {"content": true},
		"remote_targets": [{
			"name": "dev",
			"host": "dev.tailnet.ts.net",
			"user": "cole",
			"identity_file": "/home/cole/.ssh/fzfind",
			"path": "/srv/code",
			"enabled": true
		}]
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRemoteRunner{}
	restore := useRemoteRunner(runner)
	defer restore()

	var stdout, stderr bytes.Buffer
	code := run([]string{"--config", configPath, "--remote", "dev", "--dry-run", "--require", "alpha", "--optional", "beta:2"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("run returned %d, want 0; stderr=%q", code, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	if len(runner.calls) != 0 {
		t.Fatalf("runner calls = %d, want none for dry-run", len(runner.calls))
	}
	const want = "ssh -i /home/cole/.ssh/fzfind cole@dev.tailnet.ts.net fzfind --path /srv/code --include '*.go' --content --require alpha --optional beta:2 --json\n"
	if got := stdout.String(); got != want {
		t.Fatalf("dry-run command = %q, want %q", got, want)
	}
}

func TestRunRemoteAggregatesAndTagsJSONResults(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	writeSearchFile(t, root, "alpha_local.go")
	writeSearchConfig(t, root, `{
		"remote_targets": [{"name": "dev", "host": "dev.tailnet.ts.net", "path": "/srv/code", "enabled": true}]
	}`)
	runner := &fakeRemoteRunner{documents: []output.Document{{Matches: []output.Match{{Path: "remote_alpha.go", Score: 999, Kind: output.KindFilename, MatchedText: "remote_alpha.go"}}}}}
	restore := useRemoteRunner(runner)
	defer restore()

	var stdout, stderr bytes.Buffer
	code := run([]string{"--path", root, "--remote", "dev", "--json", "alpha"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("run returned %d, want 0; stderr=%q stdout=%q", code, stderr.String(), stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	if len(runner.calls) != 1 {
		t.Fatalf("runner calls = %d, want 1", len(runner.calls))
	}
	if got, want := runner.calls[0].args, []string{"--path", "/srv/code", "--json", "alpha"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("remote args = %#v, want %#v", got, want)
	}
	var doc jsonDocument
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("json output is invalid: %v\n%s", err, stdout.String())
	}
	if len(doc.Matches) != 2 {
		t.Fatalf("matches = %+v, want local plus remote", doc.Matches)
	}
	if doc.Matches[0].Path != "remote_alpha.go" || doc.Matches[0].Source != "dev" {
		t.Fatalf("top match = %+v, want tagged remote result", doc.Matches[0])
	}
	if doc.Matches[1].Path != "alpha_local.go" || doc.Matches[1].Source != "" {
		t.Fatalf("local match = %+v, want untagged local result", doc.Matches[1])
	}
}

func TestRunRemoteFailureReturnsJSONError(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	writeSearchFile(t, root, "alpha.go")
	writeSearchConfig(t, root, `{
		"remote_targets": [{"name": "dev", "host": "dev.tailnet.ts.net", "enabled": true}]
	}`)
	runner := &fakeRemoteRunner{err: errors.New("host unreachable")}
	restore := useRemoteRunner(runner)
	defer restore()

	var stdout, stderr bytes.Buffer
	code := run([]string{"--path", root, "--remote", "dev", "--json", "alpha"}, &stdout, &stderr)

	if code != 1 {
		t.Fatalf("run returned %d, want 1", code)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty for JSON errors", stderr.String())
	}
	var doc jsonDocument
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("json output is invalid: %v\n%s", err, stdout.String())
	}
	if len(doc.Errors) != 1 || doc.Errors[0].Source != "dev" || !strings.Contains(doc.Errors[0].Message, "host unreachable") {
		t.Fatalf("errors = %+v, want tagged remote failure", doc.Errors)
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
	Source      string  `json:"source"`
}

type jsonSkip struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
	Source string `json:"source"`
}

type jsonError struct {
	Message string `json:"message"`
	Source  string `json:"source"`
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

type fakeRemoteRunner struct {
	documents []output.Document
	err       error
	calls     []fakeRemoteCall
}

type fakeRemoteCall struct {
	target config.RemoteTarget
	args   []string
}

func (r *fakeRemoteRunner) Search(_ context.Context, target config.RemoteTarget, args []string) (output.Document, error) {
	r.calls = append(r.calls, fakeRemoteCall{target: target, args: append([]string(nil), args...)})
	if r.err != nil {
		return output.Document{}, r.err
	}
	if len(r.documents) == 0 {
		return output.Document{}, nil
	}
	doc := r.documents[0]
	r.documents = r.documents[1:]
	return doc, nil
}

func useRemoteRunner(runner *fakeRemoteRunner) func() {
	previous := newRemoteRunner
	newRemoteRunner = func() remote.Runner { return runner }
	return func() { newRemoteRunner = previous }
}
