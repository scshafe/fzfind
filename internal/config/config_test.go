package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"fzfind/internal/query"
)

func TestLoadDefaultsWithoutConfig(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)

	got, err := Load(Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}

	if got.Root != "." || got.IncludeHidden || got.Content || got.DefaultScope != query.ScopeBoth || got.OptionalMode != query.ModeBoost || got.DefaultOptionalWeight != 1 {
		t.Fatalf("defaults = %+v, want config-free built-ins", got)
	}
	if len(got.Includes) != 0 || len(got.Excludes) != 0 || len(got.LoadedFiles) != 0 || got.Ranking.MaxResults != 0 {
		t.Fatalf("defaults = %+v, want empty lists, no loaded files, unlimited results", got)
	}
}

func TestLoadMergesHomeThenRootConfig(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeConfig(t, home, `{
		"include": ["*.md"],
		"search": {"optional_mode": "any", "optional_weight": 3},
		"remote_targets": [{"name": "home", "host": "home.ts.net"}]
	}`)
	writeConfig(t, root, `{
		"include": ["*.go"],
		"exclude": ["*_test.go"],
		"search": {"scope": "name", "hidden": true},
		"ranking": {"max_results": 5},
		"server": {"addr": "127.0.0.1:19000", "url": "http://127.0.0.1:19000", "auth_token": "secret"},
		"remote_targets": [{"name": "app", "kind": "container", "host": "dev.ts.net", "user": "cole", "identity_file": "/keys/app", "container": "api", "enabled": false}]
	}`)

	got, err := Load(Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(got.Includes, []string{"*.go"}) || !reflect.DeepEqual(got.Excludes, []string{"*_test.go"}) {
		t.Fatalf("patterns = include %v exclude %v", got.Includes, got.Excludes)
	}
	if !got.IncludeHidden || got.DefaultScope != query.ScopeName || got.OptionalMode != query.ModeAny || got.DefaultOptionalWeight != 3 || got.Ranking.MaxResults != 5 {
		t.Fatalf("merged settings = %+v", got)
	}
	if got.RemoteTargets[0].Name != "app" || got.RemoteTargets[0].Kind != "container" || got.RemoteTargets[0].User != "cole" || got.RemoteTargets[0].IdentityFile != "/keys/app" || got.RemoteTargets[0].Enabled {
		t.Fatalf("remote targets = %+v, want root override", got.RemoteTargets)
	}
	if got.Server.Addr != "127.0.0.1:19000" || got.Server.URL != "http://127.0.0.1:19000" || got.Server.AuthToken != "secret" {
		t.Fatalf("server config = %+v, want root server settings", got.Server)
	}
}

func TestLoadExplicitConfigAndValidationFailures(t *testing.T) {
	root := t.TempDir()
	badJSON := filepath.Join(root, "bad.json")
	if err := os.WriteFile(badJSON, []byte(`{"include": [`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(Options{Root: root, Path: badJSON}); err == nil || !strings.Contains(err.Error(), "malformed JSON") {
		t.Fatalf("Load() malformed JSON error = %v, want clear malformed JSON", err)
	}

	badValue := filepath.Join(root, "bad-value.json")
	if err := os.WriteFile(badValue, []byte(`{
		"search": {"optional_mode": "sometimes", "optional_weight": -1},
		"remote_targets": [{"name": "dev", "kind": "container", "host": "dev.ts.net"}]
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(Options{Root: root, Path: badValue}); err == nil || !strings.Contains(err.Error(), "optional_mode") {
		t.Fatalf("Load() bad value error = %v, want optional_mode validation", err)
	}

	badRemote := filepath.Join(root, "bad-remote.json")
	if err := os.WriteFile(badRemote, []byte(`{
		"remote_targets": [{"name": "dev", "kind": "container", "host": "dev.ts.net"}]
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(Options{Root: root, Path: badRemote}); err == nil || !strings.Contains(err.Error(), "container must not be empty") {
		t.Fatalf("Load() bad remote error = %v, want remote target validation", err)
	}
}

func writeConfig(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, fileName), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
