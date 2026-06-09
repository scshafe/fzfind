package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"fzfind/internal/config"
	"fzfind/internal/output"
	"fzfind/internal/query"
)

type searchRequest struct {
	Path           string   `json:"path,omitempty"`
	Include        []string `json:"include,omitempty"`
	Exclude        []string `json:"exclude,omitempty"`
	Hidden         bool     `json:"hidden,omitempty"`
	Content        bool     `json:"content,omitempty"`
	Scope          string   `json:"scope,omitempty"`
	Query          string   `json:"query,omitempty"`
	Required       []string `json:"require,omitempty"`
	Optional       []string `json:"optional,omitempty"`
	OptionalMode   string   `json:"optional_mode,omitempty"`
	OptionalWeight *float64 `json:"optional_weight,omitempty"`
	MaxResults     int      `json:"max_results,omitempty"`
}

func runServe(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("fzfind serve", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	addr := flags.String("addr", config.Defaults().Server.Addr, "HTTP listen address")
	configPath := flags.String("config", "", "path to JSON config file")
	authToken := flags.String("auth-token", "", "optional bearer token required for /search")
	flags.Usage = func() { printServeUsage(flags.Output()) }
	if wantsHelp(args) {
		flags.SetOutput(stdout)
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return writeRunError(stdout, stderr, wantsJSON(args), 2, err.Error())
	}
	if flags.NArg() != 0 {
		return writeRunError(stdout, stderr, false, 2, "serve does not accept positional arguments")
	}
	flagSet := visitedFlags(flags)
	if flagSet["config"] && strings.TrimSpace(*configPath) == "" {
		return writeRunError(stdout, stderr, false, 2, "--config requires a path")
	}
	settings, err := config.Load(config.Options{Root: ".", Path: *configPath})
	if err != nil {
		return writeRunError(stdout, stderr, false, 2, err.Error())
	}
	if flagSet["addr"] {
		settings.Server.Addr = strings.TrimSpace(*addr)
	}
	if settings.Server.Addr == "" {
		return writeRunError(stdout, stderr, false, 2, "--addr requires an address")
	}
	if flagSet["auth-token"] {
		settings.Server.AuthToken = strings.TrimSpace(*authToken)
	}

	if err := http.ListenAndServe(settings.Server.Addr, newSearchHTTPHandler(settings.Server.AuthToken)); err != nil {
		return writeRunError(stdout, stderr, false, 1, err.Error())
	}
	return 0
}

func printServeUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: fzfind serve [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Start a thin HTTP server that returns the existing output.Document JSON contract.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	fmt.Fprintln(w, "  --addr <host:port>        Listen address (default 127.0.0.1:17893)")
	fmt.Fprintln(w, "  --auth-token <token>      Require bearer token auth for /search")
	fmt.Fprintln(w, "  --config <file>           Load JSON config instead of discovery")
	fmt.Fprintln(w, "  --help                    Show this help")
}

func newSearchHTTPHandler(authToken string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true}`+"\n")
	})
	mux.HandleFunc("/search", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if !authorized(r, authToken) {
			w.Header().Set("WWW-Authenticate", `Bearer`)
			writeJSONDocument(w, http.StatusUnauthorized, output.Document{Errors: []output.Error{{Message: "unauthorized"}}})
			return
		}
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		var spec searchRequest
		if err := decoder.Decode(&spec); err != nil {
			writeJSONDocument(w, http.StatusBadRequest, output.Document{Errors: []output.Error{{Message: fmt.Sprintf("invalid search request: %v", err)}}})
			return
		}
		if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
			writeJSONDocument(w, http.StatusBadRequest, output.Document{Errors: []output.Error{{Message: "invalid search request: multiple JSON documents"}}})
			return
		}
		doc, err := executeSearchRequest(spec)
		if err != nil {
			writeJSONDocument(w, http.StatusBadRequest, output.Document{Errors: []output.Error{{Message: err.Error()}}})
			return
		}
		writeJSONDocument(w, http.StatusOK, doc)
	})
	return mux
}

func authorized(r *http.Request, token string) bool {
	token = strings.TrimSpace(token)
	if token == "" {
		return true
	}
	prefix := "Bearer "
	got := r.Header.Get("Authorization")
	if !strings.HasPrefix(got, prefix) {
		return false
	}
	wantHash := sha256.Sum256([]byte(token))
	gotHash := sha256.Sum256([]byte(got[len(prefix):]))
	return subtle.ConstantTimeCompare(wantHash[:], gotHash[:]) == 1
}

func writeJSONDocument(w http.ResponseWriter, status int, doc output.Document) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = output.RenderJSON(w, doc)
}

func buildSearchRequest(settings config.Effective, bareFilenameQuery string, required, optional []string) searchRequest {
	spec := searchRequest{
		Path:           settings.Root,
		Include:        append([]string(nil), settings.Includes...),
		Exclude:        append([]string(nil), settings.Excludes...),
		Hidden:         settings.IncludeHidden,
		Content:        settings.Content,
		Scope:          string(settings.DefaultScope),
		Required:       append([]string(nil), required...),
		Optional:       append([]string(nil), optional...),
		OptionalMode:   string(settings.OptionalMode),
		OptionalWeight: floatPtr(settings.DefaultOptionalWeight),
		MaxResults:     settings.Ranking.MaxResults,
	}
	if bareFilenameQuery != "" {
		spec.Query = bareFilenameQuery
	}
	return spec
}

func compileSearchRequest(spec searchRequest) (config.Effective, *query.Query, string, error) {
	settings := config.Defaults()
	if strings.TrimSpace(spec.Path) != "" {
		settings.Root = strings.TrimSpace(spec.Path)
	}
	settings.Includes = append([]string(nil), spec.Include...)
	settings.Excludes = append([]string(nil), spec.Exclude...)
	settings.IncludeHidden = spec.Hidden
	settings.Content = spec.Content
	if strings.TrimSpace(spec.Scope) != "" {
		settings.DefaultScope = query.Scope(strings.TrimSpace(spec.Scope))
	}
	if strings.TrimSpace(spec.OptionalMode) != "" {
		settings.OptionalMode = query.OptionalMode(strings.TrimSpace(spec.OptionalMode))
	}
	if spec.OptionalWeight != nil {
		settings.DefaultOptionalWeight = *spec.OptionalWeight
	}
	settings.Ranking.MaxResults = spec.MaxResults
	if settings.Ranking.MaxResults < 0 {
		return config.Effective{}, nil, "", errors.New("max_results must be non-negative")
	}

	bareFilenameQuery := ""
	required := append([]string(nil), spec.Required...)
	queryText := strings.TrimSpace(spec.Query)
	if len(required) == 0 {
		if queryText == "" {
			return config.Effective{}, nil, "", errors.New("expected query or at least one required pattern")
		}
		if settings.Content {
			required = append(required, queryText)
		} else {
			bareFilenameQuery = queryText
		}
	} else if queryText != "" {
		return config.Effective{}, nil, "", errors.New("query cannot be combined with required patterns")
	}

	compileRequired := required
	if bareFilenameQuery != "" {
		compileRequired = []string{"name:.*"}
	}
	querySpec, err := query.CompileWithOptions(compileRequired, spec.Optional, settings.DefaultScope, settings.OptionalMode, query.CompileOptions{
		DefaultOptionalWeight: settings.DefaultOptionalWeight,
	})
	if err != nil {
		return config.Effective{}, nil, "", err
	}
	return settings, querySpec, bareFilenameQuery, nil
}

func executeSearchRequest(spec searchRequest) (output.Document, error) {
	settings, querySpec, bareFilenameQuery, err := compileSearchRequest(spec)
	if err != nil {
		return output.Document{}, err
	}
	doc, err := searchLocal(settings, querySpec, bareFilenameQuery)
	if err != nil {
		return output.Document{}, err
	}
	trimMatches(&doc, settings.Ranking.MaxResults)
	return doc, nil
}

func searchServer(ctx context.Context, rawURL, authToken string, spec searchRequest) (output.Document, error) {
	endpoint, err := searchEndpoint(rawURL)
	if err != nil {
		return output.Document{}, err
	}
	body := bytes.Buffer{}
	if err := json.NewEncoder(&body).Encode(spec); err != nil {
		return output.Document{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &body)
	if err != nil {
		return output.Document{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if strings.TrimSpace(authToken) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(authToken))
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return output.Document{}, err
	}
	defer resp.Body.Close()
	var doc output.Document
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return output.Document{}, fmt.Errorf("server returned invalid JSON: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if len(doc.Errors) > 0 && doc.Errors[0].Message != "" {
			return doc, fmt.Errorf("server search failed: %s", doc.Errors[0].Message)
		}
		return doc, fmt.Errorf("server search failed: HTTP %d", resp.StatusCode)
	}
	return doc, nil
}

func searchEndpoint(rawURL string) (string, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "", errors.New("--server requires a URL")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid server URL: %w", err)
	}
	if u.Scheme == "" || u.Host == "" {
		return "", errors.New("server URL must include scheme and host")
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/search"
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

func floatPtr(v float64) *float64 { return &v }
