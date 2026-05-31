package remote

import (
	"reflect"
	"strings"
	"testing"

	"fzfind/internal/config"
)

func TestBuildSSHCommandUsesUserIdentityArgsAndJSON(t *testing.T) {
	target := config.RemoteTarget{Host: "dev.tailnet.ts.net", User: "cole", IdentityFile: "/home/cole/.ssh/fzfind"}

	got, err := BuildSSHCommand(target, []string{"--path", "/srv/app", "--require", "alpha beta"})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"ssh", "-i", "/home/cole/.ssh/fzfind", "cole@dev.tailnet.ts.net", "fzfind", "--path", "/srv/app", "--require", "alpha beta", "--json"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("BuildSSHCommand() = %#v, want %#v", got, want)
	}
}

func TestBuildSSHCommandDoesNotDuplicateJSON(t *testing.T) {
	got, err := BuildSSHCommand(config.RemoteTarget{Host: "dev.tailnet.ts.net"}, []string{"--json", "--require", "alpha"})
	if err != nil {
		t.Fatal(err)
	}

	jsonCount := 0
	for _, arg := range got {
		if arg == "--json" {
			jsonCount++
		}
	}
	if jsonCount != 1 {
		t.Fatalf("--json count = %d, want 1 in %#v", jsonCount, got)
	}
}

func TestParseJSONParsesRemoteOutput(t *testing.T) {
	doc, err := ParseJSON([]byte(`{
		"matches": [{"path":"cmd/app.go","score":12,"kind":"filename","line":null,"matched_text":"app.go"}],
		"skips": [{"path":"image.bin","reason":"binary"}],
		"errors": []
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Matches) != 1 || doc.Matches[0].Path != "cmd/app.go" || doc.Matches[0].Score != 12 {
		t.Fatalf("doc = %+v, want parsed match", doc)
	}
	if len(doc.Skips) != 1 || doc.Skips[0].Reason != "binary" {
		t.Fatalf("skips = %+v, want parsed skip", doc.Skips)
	}
}

func TestParseJSONRejectsInvalidRemoteOutput(t *testing.T) {
	_, err := ParseJSON([]byte(`not json`))
	if err == nil || !strings.Contains(err.Error(), "invalid JSON") {
		t.Fatalf("ParseJSON error = %v, want invalid JSON", err)
	}
}

func TestCommandStringShellQuotesUnsafeArgs(t *testing.T) {
	got := CommandString([]string{"ssh", "dev", "fzfind", "--require", "alpha beta"})
	if got != "ssh dev fzfind --require 'alpha beta'" {
		t.Fatalf("CommandString() = %q", got)
	}
}
