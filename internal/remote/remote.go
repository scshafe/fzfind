package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"fzfind/internal/config"
	"fzfind/internal/output"
)

// Runner executes a search against one remote target.
type Runner interface {
	Search(ctx context.Context, target config.RemoteTarget, args []string) (output.Document, error)
}

// SSHRunner shells out to the system ssh binary. It does not manage keys,
// credentials, Tailscale state, host provisioning, or remote fzfind installs.
type SSHRunner struct{}

func (SSHRunner) Search(ctx context.Context, target config.RemoteTarget, args []string) (output.Document, error) {
	cmdArgs, err := BuildSSHCommand(target, args)
	if err != nil {
		return output.Document{}, err
	}
	cmd := exec.CommandContext(ctx, cmdArgs[0], cmdArgs[1:]...)
	data, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && len(exitErr.Stderr) > 0 {
			return output.Document{}, fmt.Errorf("ssh failed: %s", strings.TrimSpace(string(exitErr.Stderr)))
		}
		return output.Document{}, fmt.Errorf("ssh failed: %w", err)
	}
	return ParseJSON(data)
}

// BuildSSHCommand returns argv for: ssh [-i key] [user@]host fzfind <args> --json.
func BuildSSHCommand(target config.RemoteTarget, args []string) ([]string, error) {
	host := strings.TrimSpace(target.Host)
	if host == "" {
		return nil, errors.New("remote host must not be empty")
	}
	argv := []string{"ssh"}
	if identityFile := strings.TrimSpace(target.IdentityFile); identityFile != "" {
		argv = append(argv, "-i", identityFile)
	}
	destination := host
	if user := strings.TrimSpace(target.User); user != "" {
		destination = user + "@" + host
	}
	argv = append(argv, destination, "fzfind")
	argv = append(argv, args...)
	if !hasJSONArg(args) {
		argv = append(argv, "--json")
	}
	return argv, nil
}

func hasJSONArg(args []string) bool {
	for _, arg := range args {
		if arg == "--json" {
			return true
		}
	}
	return false
}

func ParseJSON(data []byte) (output.Document, error) {
	var doc output.Document
	if err := json.Unmarshal(data, &doc); err != nil {
		return output.Document{}, fmt.Errorf("remote fzfind returned invalid JSON: %w", err)
	}
	if doc.Matches == nil {
		doc.Matches = []output.Match{}
	}
	if doc.Skips == nil {
		doc.Skips = []output.Skip{}
	}
	if doc.Errors == nil {
		doc.Errors = []output.Error{}
	}
	return doc, nil
}

func CommandString(argv []string) string {
	parts := make([]string, 0, len(argv))
	for _, arg := range argv {
		parts = append(parts, shellQuote(arg))
	}
	return strings.Join(parts, " ")
}

func shellQuote(arg string) string {
	if arg == "" {
		return "''"
	}
	for _, r := range arg {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || strings.ContainsRune("_@%+=:,./-", r) {
			continue
		}
		return "'" + strings.ReplaceAll(arg, "'", "'\\''") + "'"
	}
	return arg
}
