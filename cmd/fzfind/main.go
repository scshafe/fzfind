package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"fzfind/internal/content"
	"fzfind/internal/match"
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
	showVersion := flags.Bool("version", false, "print version and exit")
	includeHidden := flags.Bool("hidden", false, "include hidden files and directories")
	contentMode := flags.Bool("content", false, "search file contents instead of file names")
	flags.BoolVar(contentMode, "c", false, "search file contents instead of file names")
	var includes stringList
	var excludes stringList
	flags.Var(&includes, "include", "include glob; may be repeated or comma-separated")
	flags.Var(&excludes, "exclude", "exclude glob; may be repeated or comma-separated")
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

	if flags.NArg() != 1 {
		fmt.Fprintln(stderr, "fzfind: expected exactly one query")
		flags.Usage()
		return 2
	}

	files, err := walk.Files(walk.Options{
		Root:          *root,
		Includes:      includes,
		Excludes:      excludes,
		IncludeHidden: *includeHidden,
	})
	if err != nil {
		fmt.Fprintf(stderr, "fzfind: %v\n", err)
		return 1
	}

	if *contentMode {
		result, err := content.Search(content.Options{
			Query: flags.Arg(0),
			Files: files,
		})
		if err != nil {
			fmt.Fprintf(stderr, "fzfind: %v\n", err)
			return 1
		}
		for _, hit := range result.Matches {
			fmt.Fprintf(stdout, "%s:%d:%s\n", hit.Path, hit.LineNumber, hit.Line)
		}
		return 0
	}

	paths := make([]string, 0, len(files))
	for _, file := range files {
		paths = append(paths, file.Path)
	}
	for _, result := range match.Rank(flags.Arg(0), paths) {
		fmt.Fprintln(stdout, result.Path)
	}
	return 0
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
