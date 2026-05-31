package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"fzfind/internal/config"
	"fzfind/internal/content"
	"fzfind/internal/match"
	"fzfind/internal/output"
	"fzfind/internal/query"
	"fzfind/internal/walk"
)

const version = "0.1.0-dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("fzfind", flag.ContinueOnError)
	flags.SetOutput(stderr)

	root := flags.String("path", ".", "root directory to search")
	configPath := flags.String("config", "", "path to JSON config file")
	showVersion := flags.Bool("version", false, "print version and exit")
	includeHidden := flags.Bool("hidden", false, "include hidden files and directories")
	contentMode := flags.Bool("content", false, "search file contents instead of file names")
	flags.BoolVar(contentMode, "c", false, "search file contents instead of file names")
	jsonOutput := flags.Bool("json", false, "emit stable machine-readable JSON")
	optionalMode := flags.String("optional-mode", string(query.ModeBoost), "optional pattern mode: boost, any, or all")
	optionalWeight := flags.Float64("optional-weight", 1, "default weight for optional patterns without an explicit weight")
	scope := flags.String("scope", string(query.ScopeBoth), "default pattern scope: name, content, or both")
	maxResults := flags.Int("max-results", 0, "maximum number of ranked results to print; 0 means unlimited")
	var includes stringList
	var excludes stringList
	var required stringList
	var optional stringList
	flags.Var(&includes, "include", "include glob; may be repeated or comma-separated")
	flags.Var(&excludes, "exclude", "exclude glob; may be repeated or comma-separated")
	flags.Var(&required, "require", "required regex; may be repeated and is ANDed")
	flags.Var(&required, "r", "required regex; may be repeated and is ANDed")
	flags.Var(&optional, "optional", "optional regex[:weight]; may be repeated")
	flags.Var(&optional, "o", "optional regex[:weight]; may be repeated")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: fzfind [options] [query]")
		fmt.Fprintln(flags.Output())
		fmt.Fprintln(flags.Output(), "Advanced fuzzy finder for file names and file contents.")
		fmt.Fprintln(flags.Output())
		fmt.Fprintln(flags.Output(), "Options:")
		flags.PrintDefaults()
	}

	if wantsHelp(args) {
		flags.SetOutput(stdout)
	}

	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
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
	if settings.Ranking.MaxResults < 0 {
		return writeRunError(stdout, stderr, *jsonOutput, 2, "--max-results must be non-negative")
	}

	if len(required) == 0 {
		if flags.NArg() != 1 {
			if *jsonOutput {
				return writeRunError(stdout, stderr, true, 2, "expected one query or at least one --require")
			}
			fmt.Fprintln(stderr, "fzfind: expected one query or at least one --require")
			flags.Usage()
			return 2
		}
		required = append(required, flags.Arg(0))
	} else if flags.NArg() != 0 {
		if *jsonOutput {
			return writeRunError(stdout, stderr, true, 2, "positional query cannot be combined with --require")
		}
		fmt.Fprintln(stderr, "fzfind: positional query cannot be combined with --require")
		flags.Usage()
		return 2
	}

	querySpec, err := query.CompileWithOptions(required, optional, settings.DefaultScope, settings.OptionalMode, query.CompileOptions{
		DefaultOptionalWeight: settings.DefaultOptionalWeight,
	})
	if err != nil {
		return writeRunError(stdout, stderr, *jsonOutput, 2, err.Error())
	}

	files, err := walk.Files(walk.Options{
		Root:          settings.Root,
		Includes:      settings.Includes,
		Excludes:      settings.Excludes,
		IncludeHidden: settings.IncludeHidden,
	})
	if err != nil {
		return writeRunError(stdout, stderr, *jsonOutput, 1, err.Error())
	}

	if settings.Content {
		result, err := content.Search(content.Options{
			QuerySpec: querySpec,
			Files:     files,
		})
		if err != nil {
			return writeRunError(stdout, stderr, *jsonOutput, 1, err.Error())
		}
		doc := output.Document{Skips: make([]output.Skip, 0, len(result.Skipped))}
		for _, skipped := range result.Skipped {
			doc.Skips = append(doc.Skips, output.Skip{Path: skipped.Path, Reason: skipped.Reason})
		}
		for i, hit := range result.Matches {
			if settings.Ranking.MaxResults > 0 && i >= settings.Ranking.MaxResults {
				break
			}
			line := hit.LineNumber
			doc.Matches = append(doc.Matches, output.Match{Path: hit.Path, Score: hit.Score, Kind: output.KindContent, Line: &line, MatchedText: hit.Line})
		}
		if *jsonOutput {
			_ = output.RenderJSON(stdout, doc)
		} else {
			_ = output.RenderHuman(stdout, doc)
		}
		return 0
	}

	paths := make([]string, 0, len(files))
	for _, file := range files {
		paths = append(paths, file.Path)
	}
	doc := output.Document{}
	for i, result := range match.RankQuery(querySpec, paths) {
		if settings.Ranking.MaxResults > 0 && i >= settings.Ranking.MaxResults {
			break
		}
		doc.Matches = append(doc.Matches, output.Match{Path: result.Path, Score: result.Score, Kind: output.KindFilename, MatchedText: result.Name})
	}
	if *jsonOutput {
		_ = output.RenderJSON(stdout, doc)
	} else {
		_ = output.RenderHuman(stdout, doc)
	}
	return 0
}

func writeRunError(stdout, stderr io.Writer, jsonOutput bool, code int, message string) int {
	if jsonOutput {
		_ = output.RenderJSON(stdout, output.Document{Errors: []output.Error{{Message: message}}})
		return code
	}
	fmt.Fprintf(stderr, "fzfind: %v\n", message)
	return code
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
