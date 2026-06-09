package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"fzfind/internal/config"
	"fzfind/internal/content"
	"fzfind/internal/match"
	"fzfind/internal/output"
	"fzfind/internal/query"
	"fzfind/internal/remote"
	"fzfind/internal/walk"
)

const version = "0.1.0-dev"

var newRemoteRunner = func() remote.Runner { return remote.SSHRunner{} }

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "serve" {
		return runServe(args[1:], stdout, stderr)
	}

	flags := flag.NewFlagSet("fzfind", flag.ContinueOnError)
	flags.SetOutput(io.Discard)

	root := flags.String("path", ".", "root directory to search")
	configPath := flags.String("config", "", "path to JSON config file")
	showVersion := flags.Bool("version", false, "print version and exit")
	includeHidden := flags.Bool("hidden", false, "include hidden files and directories")
	contentMode := flags.Bool("content", false, "search file contents instead of file names")
	flags.BoolVar(contentMode, "c", false, "search file contents instead of file names")
	jsonOutput := flags.Bool("json", false, "emit stable machine-readable JSON")
	serverURL := flags.String("server", "", "HTTP server URL to query instead of searching locally")
	authToken := flags.String("auth-token", "", "bearer token for HTTP server mode")
	allRemotes := flags.Bool("all-remotes", false, "search all enabled remote targets from config")
	dryRun := flags.Bool("dry-run", false, "print remote SSH command(s) without executing them")
	printRemoteCmd := flags.Bool("print-remote-cmd", false, "print remote SSH command(s) without executing them")
	optionalMode := flags.String("optional-mode", string(query.ModeBoost), "optional pattern mode: boost, any, or all")
	optionalWeight := flags.Float64("optional-weight", 1, "default weight for optional patterns without an explicit weight")
	scope := flags.String("scope", string(query.ScopeBoth), "default pattern scope: name, content, or both")
	maxResults := flags.Int("max-results", 0, "maximum number of ranked results to print; 0 means unlimited")
	var includes stringList
	var excludes stringList
	var required stringList
	var optional stringList
	var remoteNames stringList
	flags.Var(&includes, "include", "include glob; may be repeated or comma-separated")
	flags.Var(&excludes, "exclude", "exclude glob; may be repeated or comma-separated")
	flags.Var(&remoteNames, "remote", "remote target name from config; may be repeated or comma-separated")
	flags.Var(&required, "require", "required regex; may be repeated and is ANDed")
	flags.Var(&required, "r", "required regex; may be repeated and is ANDed")
	flags.Var(&optional, "optional", "optional regex[:weight]; may be repeated")
	flags.Var(&optional, "o", "optional regex[:weight]; may be repeated")
	flags.Usage = func() {
		printUsage(flags.Output())
	}

	if wantsHelp(args) {
		flags.SetOutput(stdout)
	}

	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return writeRunError(stdout, stderr, wantsJSON(args), 2, err.Error())
	}

	if *showVersion {
		fmt.Fprintf(stdout, "fzfind %s\n", version)
		return 0
	}
	flagSet := visitedFlags(flags)
	if flagSet["config"] && strings.TrimSpace(*configPath) == "" {
		return writeRunError(stdout, stderr, *jsonOutput, 2, "--config requires a path")
	}
	settings, err := config.Load(config.Options{Root: *root, Path: *configPath})
	if err != nil {
		return writeRunError(stdout, stderr, *jsonOutput, 2, err.Error())
	}
	if flagSet["path"] {
		settings.Root = *root
	}
	if flagSet["include"] {
		settings.Includes = includes
	}
	if flagSet["exclude"] {
		settings.Excludes = excludes
	}
	if flagSet["hidden"] {
		settings.IncludeHidden = *includeHidden
	}
	if flagSet["content"] || flagSet["c"] {
		settings.Content = *contentMode
	}
	if flagSet["scope"] {
		settings.DefaultScope = query.Scope(*scope)
	}
	if flagSet["optional-mode"] {
		settings.OptionalMode = query.OptionalMode(*optionalMode)
	}
	if flagSet["optional-weight"] {
		settings.DefaultOptionalWeight = *optionalWeight
	}
	if flagSet["max-results"] {
		settings.Ranking.MaxResults = *maxResults
	}
	if flagSet["server"] {
		settings.Server.URL = strings.TrimSpace(*serverURL)
	}
	if flagSet["auth-token"] {
		settings.Server.AuthToken = strings.TrimSpace(*authToken)
	}
	if flagSet["server"] && settings.Server.URL == "" {
		return writeRunError(stdout, stderr, *jsonOutput, 2, "--server requires a URL")
	}
	if settings.Ranking.MaxResults < 0 {
		return writeRunError(stdout, stderr, *jsonOutput, 2, "--max-results must be non-negative")
	}

	bareFilenameQuery := ""
	requiredPatterns := []string(required)
	if len(requiredPatterns) == 0 {
		if flags.NArg() != 1 {
			return writeRunError(stdout, stderr, *jsonOutput, 2, "expected one query or at least one --require")
		}
		if settings.Content {
			requiredPatterns = append(requiredPatterns, flags.Arg(0))
		} else {
			bareFilenameQuery = flags.Arg(0)
		}
	} else if flags.NArg() != 0 {
		return writeRunError(stdout, stderr, *jsonOutput, 2, "positional query cannot be combined with --require")
	}

	searchSpec := buildSearchRequest(settings, bareFilenameQuery, requiredPatterns, optional)
	compiledSettings, querySpec, compiledBareFilenameQuery, err := compileSearchRequest(searchSpec)
	if err != nil {
		return writeRunError(stdout, stderr, *jsonOutput, 2, err.Error())
	}

	selectedRemotes, err := selectRemoteTargets(settings.RemoteTargets, remoteNames, *allRemotes)
	if err != nil {
		return writeRunError(stdout, stderr, *jsonOutput, 2, err.Error())
	}
	if (*dryRun || *printRemoteCmd) && len(selectedRemotes) == 0 {
		return writeRunError(stdout, stderr, *jsonOutput, 2, "--dry-run requires --remote or --all-remotes")
	}
	if strings.TrimSpace(settings.Server.URL) != "" && len(selectedRemotes) > 0 {
		return writeRunError(stdout, stderr, *jsonOutput, 2, "--server cannot be combined with --remote or --all-remotes")
	}
	if *dryRun || *printRemoteCmd {
		for _, target := range selectedRemotes {
			remoteArgs := buildRemoteArgs(settings, target, bareFilenameQuery, requiredPatterns, optional)
			argv, err := remote.BuildSSHCommand(target, remoteArgs)
			if err != nil {
				return writeRunError(stdout, stderr, *jsonOutput, 2, err.Error())
			}
			fmt.Fprintln(stdout, remote.CommandString(argv))
		}
		return 0
	}

	if strings.TrimSpace(settings.Server.URL) != "" {
		doc, err := searchServer(context.Background(), settings.Server.URL, settings.Server.AuthToken, searchSpec)
		if err != nil {
			if *jsonOutput {
				if len(doc.Errors) == 0 {
					doc.Errors = append(doc.Errors, output.Error{Message: err.Error()})
				}
				_ = output.RenderJSON(stdout, doc)
				return 1
			}
			fmt.Fprintf(stderr, "fzfind: %s\n", err.Error())
			return 1
		}
		renderDocument(stdout, stderr, *jsonOutput, doc)
		return 0
	}

	doc, err := searchLocal(compiledSettings, querySpec, compiledBareFilenameQuery)
	if err != nil {
		return writeRunError(stdout, stderr, *jsonOutput, 1, err.Error())
	}
	remoteFailed := false
	if len(selectedRemotes) > 0 {
		runner := newRemoteRunner()
		for _, target := range selectedRemotes {
			remoteArgs := buildRemoteArgs(settings, target, bareFilenameQuery, requiredPatterns, optional)
			remoteDoc, err := runner.Search(context.Background(), target, remoteArgs)
			if err != nil {
				remoteFailed = true
				doc.Errors = append(doc.Errors, output.Error{Message: err.Error(), Source: target.Name})
				continue
			}
			annotateSource(&remoteDoc, target.Name)
			doc = mergeDocuments(doc, remoteDoc)
		}
		sortMatches(doc.Matches)
	}
	trimMatches(&doc, compiledSettings.Ranking.MaxResults)
	renderDocument(stdout, stderr, *jsonOutput, doc)
	if remoteFailed {
		return 1
	}
	return 0
}

func renderDocument(stdout, stderr io.Writer, jsonOutput bool, doc output.Document) {
	if jsonOutput {
		_ = output.RenderJSON(stdout, doc)
		return
	}
	_ = output.RenderHuman(stdout, doc)
	for _, runErr := range doc.Errors {
		if runErr.Source != "" {
			fmt.Fprintf(stderr, "fzfind: remote %s: %s\n", runErr.Source, runErr.Message)
		} else {
			fmt.Fprintf(stderr, "fzfind: %s\n", runErr.Message)
		}
	}
}

func searchLocal(settings config.Effective, querySpec *query.Query, bareFilenameQuery string) (output.Document, error) {
	files, err := walk.Files(walk.Options{
		Root:          settings.Root,
		Includes:      settings.Includes,
		Excludes:      settings.Excludes,
		IncludeHidden: settings.IncludeHidden,
	})
	if err != nil {
		return output.Document{}, err
	}
	if settings.Content {
		result, err := content.Search(content.Options{
			QuerySpec: querySpec,
			Files:     files,
		})
		if err != nil {
			return output.Document{}, err
		}
		doc := output.Document{Skips: make([]output.Skip, 0, len(result.Skipped))}
		for _, skipped := range result.Skipped {
			doc.Skips = append(doc.Skips, output.Skip{Path: skipped.Path, Reason: skipped.Reason})
		}
		for _, hit := range result.Matches {
			line := hit.LineNumber
			doc.Matches = append(doc.Matches, output.Match{Path: hit.Path, Score: hit.Score, Kind: output.KindContent, Line: &line, MatchedText: hit.Line})
		}
		return doc, nil
	}

	paths := make([]string, 0, len(files))
	for _, file := range files {
		paths = append(paths, file.Path)
	}
	doc := output.Document{}
	results := match.RankQuery(querySpec, paths)
	if bareFilenameQuery != "" {
		results = match.RankFuzzyQuery(bareFilenameQuery, querySpec, paths)
	}
	for _, result := range results {
		doc.Matches = append(doc.Matches, output.Match{Path: result.Path, Score: result.Score, Kind: output.KindFilename, MatchedText: result.Name})
	}
	return doc, nil
}

func selectRemoteTargets(targets []config.RemoteTarget, names []string, all bool) ([]config.RemoteTarget, error) {
	if all && len(names) > 0 {
		return nil, fmt.Errorf("--remote cannot be combined with --all-remotes")
	}
	if !all && len(names) == 0 {
		return nil, nil
	}
	byName := map[string]config.RemoteTarget{}
	for _, target := range targets {
		byName[target.Name] = target
	}
	if all {
		selected := []config.RemoteTarget{}
		for _, target := range targets {
			if target.Enabled {
				selected = append(selected, target)
			}
		}
		return selected, nil
	}
	seen := map[string]struct{}{}
	selected := make([]config.RemoteTarget, 0, len(names))
	for _, name := range names {
		target, ok := byName[name]
		if !ok {
			return nil, fmt.Errorf("remote target %q is not defined", name)
		}
		if !target.Enabled {
			return nil, fmt.Errorf("remote target %q is disabled", name)
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		selected = append(selected, target)
	}
	return selected, nil
}

func buildRemoteArgs(settings config.Effective, target config.RemoteTarget, bareFilenameQuery string, required, optional []string) []string {
	args := []string{}
	if strings.TrimSpace(target.Path) != "" {
		args = append(args, "--path", target.Path)
	}
	for _, include := range settings.Includes {
		args = append(args, "--include", include)
	}
	for _, exclude := range settings.Excludes {
		args = append(args, "--exclude", exclude)
	}
	if settings.IncludeHidden {
		args = append(args, "--hidden")
	}
	if settings.Content {
		args = append(args, "--content")
	}
	if settings.DefaultScope != query.ScopeBoth {
		args = append(args, "--scope", string(settings.DefaultScope))
	}
	if settings.OptionalMode != query.ModeBoost {
		args = append(args, "--optional-mode", string(settings.OptionalMode))
	}
	if settings.DefaultOptionalWeight != 1 {
		args = append(args, "--optional-weight", fmt.Sprintf("%g", settings.DefaultOptionalWeight))
	}
	if settings.Ranking.MaxResults > 0 {
		args = append(args, "--max-results", fmt.Sprintf("%d", settings.Ranking.MaxResults))
	}
	for _, pattern := range required {
		args = append(args, "--require", pattern)
	}
	for _, pattern := range optional {
		args = append(args, "--optional", pattern)
	}
	if bareFilenameQuery != "" {
		args = append(args, "--json", bareFilenameQuery)
	}
	return args
}

func annotateSource(doc *output.Document, source string) {
	for i := range doc.Matches {
		doc.Matches[i].Source = source
	}
	for i := range doc.Skips {
		doc.Skips[i].Source = source
	}
	for i := range doc.Errors {
		doc.Errors[i].Source = source
	}
}

func mergeDocuments(a, b output.Document) output.Document {
	a.Matches = append(a.Matches, b.Matches...)
	a.Skips = append(a.Skips, b.Skips...)
	a.Errors = append(a.Errors, b.Errors...)
	return a
}

func sortMatches(matches []output.Match) {
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].Score != matches[j].Score {
			return matches[i].Score > matches[j].Score
		}
		if matches[i].Source != matches[j].Source {
			return matches[i].Source < matches[j].Source
		}
		return matches[i].Path < matches[j].Path
	})
}

func trimMatches(doc *output.Document, maxResults int) {
	if maxResults > 0 && len(doc.Matches) > maxResults {
		doc.Matches = doc.Matches[:maxResults]
	}
}

func writeRunError(stdout, stderr io.Writer, jsonOutput bool, code int, message string) int {
	if jsonOutput {
		_ = output.RenderJSON(stdout, output.Document{Errors: []output.Error{{Message: message}}})
		return code
	}
	fmt.Fprintf(stderr, "fzfind: %v\n", message)
	if code == 2 {
		fmt.Fprintln(stderr, "Try 'fzfind --help' for usage.")
	}
	return code
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: fzfind [flags] <query>")
	fmt.Fprintln(w, "  fzfind [flags] --require <regex> [--optional <regex[:weight]>]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Advanced fuzzy finder for file names, file contents, and remote Tailscale hosts.")
	fmt.Fprintln(w, "Bare filename queries use subsequence fuzzy matching; -r/--require uses regex matching.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Search flags:")
	fmt.Fprintln(w, "  --path <dir>              Root directory to search (default .)")
	fmt.Fprintln(w, "  --include <glob>          Include glob; repeat or comma-separate")
	fmt.Fprintln(w, "  --exclude <glob>          Exclude glob; repeat or comma-separate")
	fmt.Fprintln(w, "  --hidden                  Include hidden files and directories")
	fmt.Fprintln(w, "  --content, -c             Search file contents instead of file names")
	fmt.Fprintln(w, "  --max-results <n>         Maximum ranked results; 0 means unlimited")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Query flags:")
	fmt.Fprintln(w, "  --require, -r <regex>     Required regex; repeat to AND clauses")
	fmt.Fprintln(w, "  --optional, -o <re[:w]>   Optional regex with optional weight")
	fmt.Fprintln(w, "  --optional-mode <mode>    Optional behavior: boost, any, or all (default boost)")
	fmt.Fprintln(w, "  --optional-weight <n>     Default optional weight (default 1)")
	fmt.Fprintln(w, "  --scope <scope>           Default pattern scope: name, content, or both")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Output/config flags:")
	fmt.Fprintln(w, "  --json                    Emit stable machine-readable JSON")
	fmt.Fprintln(w, "  --config <file>           Load JSON config instead of discovery")
	fmt.Fprintln(w, "  --server <url>            Query an HTTP fzfind server instead of local search")
	fmt.Fprintln(w, "  --auth-token <token>      Bearer token for HTTP server mode")
	fmt.Fprintln(w, "  --version                 Print version and exit")
	fmt.Fprintln(w, "  --help                    Show this help")
	fmt.Fprintln(w, "  serve                     Start the HTTP server subcommand")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Remote flags:")
	fmt.Fprintln(w, "  --remote <name>           Search a named remote target from config")
	fmt.Fprintln(w, "  --all-remotes             Search all enabled remote targets")
	fmt.Fprintln(w, "  --dry-run                 Print remote SSH command(s), do not execute")
	fmt.Fprintln(w, "  --print-remote-cmd        Alias for --dry-run")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Examples:")
	fmt.Fprintln(w, "  fzfind main")
	fmt.Fprintln(w, "  fzfind --content --include '*.go' 'Runner interface'")
	fmt.Fprintln(w, "  fzfind -r '.*\\.go$' -o 'test:5' --optional-mode any --scope name")
	fmt.Fprintln(w, "  fzfind --json --content needle")
}

func visitedFlags(flags *flag.FlagSet) map[string]bool {
	visited := map[string]bool{}
	flags.Visit(func(f *flag.Flag) {
		visited[f.Name] = true
	})
	return visited
}

func wantsHelp(args []string) bool {
	for _, arg := range args {
		if arg == "-h" || arg == "--help" {
			return true
		}
	}
	return false
}

func wantsJSON(args []string) bool {
	for _, arg := range args {
		if arg == "--json" {
			return true
		}
	}
	return false
}

type stringList []string

func (l *stringList) String() string {
	return strings.Join(*l, ",")
}

func (l *stringList) Set(value string) error {
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			*l = append(*l, part)
		}
	}
	return nil
}
