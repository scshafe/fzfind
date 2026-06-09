package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"fzfind/internal/query"
)

const fileName = ".fzfind.json"

// Options controls config discovery and explicit config loading.
type Options struct {
	Root string
	Path string
}

// Effective is the fully merged configuration used by the CLI.
type Effective struct {
	Root                  string
	Includes              []string
	Excludes              []string
	IncludeHidden         bool
	Content               bool
	DefaultScope          query.Scope
	OptionalMode          query.OptionalMode
	DefaultOptionalWeight float64
	Ranking               Ranking
	Server                Server
	RemoteTargets         []RemoteTarget
	LoadedFiles           []string
}

type Ranking struct {
	MaxResults int
}

type Server struct {
	Addr      string
	URL       string
	AuthToken string
}

type RemoteTarget struct {
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	Host         string `json:"host"`
	User         string `json:"user,omitempty"`
	IdentityFile string `json:"identity_file,omitempty"`
	Container    string `json:"container,omitempty"`
	Path         string `json:"path,omitempty"`
	Enabled      bool   `json:"enabled"`
}

type fileConfig struct {
	Includes      []string             `json:"include"`
	Excludes      []string             `json:"exclude"`
	Search        searchConfig         `json:"search"`
	Ranking       rankingConfig        `json:"ranking"`
	Server        serverConfig         `json:"server"`
	RemoteTargets []remoteTargetConfig `json:"remote_targets"`
}

type serverConfig struct {
	Addr      *string `json:"addr"`
	URL       *string `json:"url"`
	AuthToken *string `json:"auth_token"`
}

type remoteTargetConfig struct {
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	Host         string `json:"host"`
	User         string `json:"user"`
	IdentityFile string `json:"identity_file"`
	Container    string `json:"container,omitempty"`
	Path         string `json:"path,omitempty"`
	Enabled      *bool  `json:"enabled"`
}

type searchConfig struct {
	Root                  *string  `json:"path"`
	IncludeHidden         *bool    `json:"hidden"`
	Content               *bool    `json:"content"`
	DefaultScope          *string  `json:"scope"`
	OptionalMode          *string  `json:"optional_mode"`
	DefaultOptionalWeight *float64 `json:"optional_weight"`
}

type rankingConfig struct {
	MaxResults *int `json:"max_results"`
}

// Defaults returns the built-in behavior used when no config file is present.
func Defaults() Effective {
	return Effective{
		Root:                  ".",
		DefaultScope:          query.ScopeBoth,
		OptionalMode:          query.ModeBoost,
		DefaultOptionalWeight: 1,
		Server:                Server{Addr: "127.0.0.1:17893"},
	}
}

// Load returns defaults merged with discovered config files or an explicit path.
// Discovery loads $HOME/.fzfind.json first, then <root>/.fzfind.json so project
// config can override user defaults. An explicit path replaces discovery.
func Load(opts Options) (Effective, error) {
	effective := Defaults()
	paths, err := configPaths(opts)
	if err != nil {
		return Effective{}, err
	}
	for _, path := range paths {
		cfg, err := readFile(path)
		if err != nil {
			return Effective{}, err
		}
		if err := apply(&effective, cfg); err != nil {
			return Effective{}, fmt.Errorf("config %s: %w", path, err)
		}
		effective.LoadedFiles = append(effective.LoadedFiles, path)
	}
	return effective, nil
}

func configPaths(opts Options) ([]string, error) {
	if strings.TrimSpace(opts.Path) != "" {
		path := filepath.Clean(opts.Path)
		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("config %s: %w", path, err)
		}
		if info.IsDir() {
			return nil, fmt.Errorf("config %s: is a directory", path)
		}
		return []string{path}, nil
	}

	var paths []string
	seen := map[string]struct{}{}
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		addExisting(&paths, seen, filepath.Join(home, fileName))
	}
	root := opts.Root
	if strings.TrimSpace(root) == "" {
		root = "."
	}
	if absRoot, err := filepath.Abs(root); err == nil {
		addExisting(&paths, seen, filepath.Join(absRoot, fileName))
	}
	return paths, nil
}

func addExisting(paths *[]string, seen map[string]struct{}, path string) {
	path = filepath.Clean(path)
	if _, ok := seen[path]; ok {
		return
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return
	}
	seen[path] = struct{}{}
	*paths = append(*paths, path)
}

func readFile(path string) (fileConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return fileConfig{}, fmt.Errorf("config %s: %w", path, err)
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	var cfg fileConfig
	if err := decoder.Decode(&cfg); err != nil {
		return fileConfig{}, fmt.Errorf("config %s: malformed JSON: %w", path, err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return fileConfig{}, fmt.Errorf("config %s: malformed JSON: multiple documents", path)
	}
	return cfg, nil
}

func apply(effective *Effective, cfg fileConfig) error {
	if cfg.Includes != nil {
		if err := validatePatterns("include", cfg.Includes); err != nil {
			return err
		}
		effective.Includes = slices.Clone(cfg.Includes)
	}
	if cfg.Excludes != nil {
		if err := validatePatterns("exclude", cfg.Excludes); err != nil {
			return err
		}
		effective.Excludes = slices.Clone(cfg.Excludes)
	}
	if cfg.Search.Root != nil {
		root := strings.TrimSpace(*cfg.Search.Root)
		if root == "" {
			return errors.New("search.path must not be empty")
		}
		effective.Root = root
	}
	if cfg.Search.IncludeHidden != nil {
		effective.IncludeHidden = *cfg.Search.IncludeHidden
	}
	if cfg.Search.Content != nil {
		effective.Content = *cfg.Search.Content
	}
	if cfg.Search.DefaultScope != nil {
		scope := query.Scope(strings.TrimSpace(*cfg.Search.DefaultScope))
		if err := validateScope(scope); err != nil {
			return err
		}
		effective.DefaultScope = scope
	}
	if cfg.Search.OptionalMode != nil {
		mode := query.OptionalMode(strings.TrimSpace(*cfg.Search.OptionalMode))
		if err := validateOptionalMode(mode); err != nil {
			return err
		}
		effective.OptionalMode = mode
	}
	if cfg.Search.DefaultOptionalWeight != nil {
		weight := *cfg.Search.DefaultOptionalWeight
		if math.IsNaN(weight) || math.IsInf(weight, 0) || weight < 0 {
			return errors.New("search.optional_weight must be a non-negative finite number")
		}
		effective.DefaultOptionalWeight = weight
	}
	if cfg.Ranking.MaxResults != nil {
		if *cfg.Ranking.MaxResults < 0 {
			return errors.New("ranking.max_results must be non-negative")
		}
		effective.Ranking.MaxResults = *cfg.Ranking.MaxResults
	}
	if cfg.Server.Addr != nil {
		addr := strings.TrimSpace(*cfg.Server.Addr)
		if addr == "" {
			return errors.New("server.addr must not be empty")
		}
		effective.Server.Addr = addr
	}
	if cfg.Server.URL != nil {
		url := strings.TrimSpace(*cfg.Server.URL)
		if url == "" {
			return errors.New("server.url must not be empty")
		}
		effective.Server.URL = url
	}
	if cfg.Server.AuthToken != nil {
		effective.Server.AuthToken = strings.TrimSpace(*cfg.Server.AuthToken)
	}
	if cfg.RemoteTargets != nil {
		targets := remoteTargets(cfg.RemoteTargets)
		if err := validateRemoteTargets(targets); err != nil {
			return err
		}
		effective.RemoteTargets = targets
	}
	return nil
}

func remoteTargets(cfg []remoteTargetConfig) []RemoteTarget {
	targets := make([]RemoteTarget, 0, len(cfg))
	for _, target := range cfg {
		enabled := true
		if target.Enabled != nil {
			enabled = *target.Enabled
		}
		kind := strings.TrimSpace(target.Kind)
		if kind == "" {
			kind = "host"
		}
		targets = append(targets, RemoteTarget{
			Name:         strings.TrimSpace(target.Name),
			Kind:         kind,
			Host:         strings.TrimSpace(target.Host),
			User:         strings.TrimSpace(target.User),
			IdentityFile: strings.TrimSpace(target.IdentityFile),
			Container:    strings.TrimSpace(target.Container),
			Path:         strings.TrimSpace(target.Path),
			Enabled:      enabled,
		})
	}
	return targets
}

func validatePatterns(name string, patterns []string) error {
	for _, pattern := range patterns {
		pattern = strings.TrimSpace(pattern)
		if pattern == "" {
			return fmt.Errorf("%s patterns must not be empty", name)
		}
		if _, err := filepath.Match(filepath.ToSlash(filepath.Clean(pattern)), "x"); err != nil {
			return fmt.Errorf("%s pattern %q is invalid: %w", name, pattern, err)
		}
	}
	return nil
}

func validateScope(scope query.Scope) error {
	switch scope {
	case query.ScopeName, query.ScopeContent, query.ScopeBoth:
		return nil
	default:
		return fmt.Errorf("search.scope must be one of name, content, or both, got %q", scope)
	}
}

func validateOptionalMode(mode query.OptionalMode) error {
	switch mode {
	case query.ModeBoost, query.ModeAny, query.ModeAll:
		return nil
	default:
		return fmt.Errorf("search.optional_mode must be one of boost, any, or all, got %q", mode)
	}
}

func validateRemoteTargets(targets []RemoteTarget) error {
	seen := map[string]struct{}{}
	for _, target := range targets {
		name := strings.TrimSpace(target.Name)
		if name == "" {
			return errors.New("remote_targets.name must not be empty")
		}
		if _, ok := seen[name]; ok {
			return fmt.Errorf("remote target %q is duplicated", name)
		}
		seen[name] = struct{}{}
		if strings.TrimSpace(target.Host) == "" {
			return fmt.Errorf("remote target %q host must not be empty", name)
		}
		switch strings.TrimSpace(target.Kind) {
		case "host":
			if strings.TrimSpace(target.Container) != "" {
				return fmt.Errorf("remote target %q container is only valid for kind container", name)
			}
		case "container":
			if strings.TrimSpace(target.Container) == "" {
				return fmt.Errorf("remote target %q container must not be empty", name)
			}
		default:
			return fmt.Errorf("remote target %q kind must be host or container", name)
		}
	}
	return nil
}
