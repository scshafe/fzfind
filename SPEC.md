# fzfind — Advanced Fuzzy Finder (build spec)

`fzfind` is a Go CLI that combines fuzzy-find over **file names** and fuzzy-find **inside documents**, with flexible regex composition, configurable include/exclude scoping, a `--json` machine mode, and (later, operator-gated) remote search over Tailscale.

Project root is `/workspace` (host `~/.mission-control/projects/fuzzy-finder-trial`). Go module + binary name: **`fzfind`**. The sandbox image already has `go` (1.23.4) and `rg` (ripgrep) — do NOT install them. Keep `GOCACHE`/`GOMODCACHE` under your writable `$HOME` if you set them.

## Core requirements
- **Filename fuzzy-find**: walk the tree, fuzzy-score file names, ranked results.
- **In-document content find**: search inside files (shell out to `rg` or a Go engine — your call, record it), with the same include/exclude scoping.
- **Flexible regex query engine** (the "advanced" core): combine a REQUIRED pattern with one or more OPTIONAL patterns, composed via AND / OR / weighted scoring. This is the central design decision — if the exact semantics are ambiguous, ask a clarification rather than guess.
- **Config**: include/exclude lists + search defaults from a config file (TOML/YAML/JSON — your call) with CLI flag overrides.
- **Output**: ranked human-readable AND a `--json` machine mode (a GUI will wrap the CLI later, so keep the core scriptable).
- **Remote targets over Tailscale** (LAST phase, OPERATOR-GATED): search a remote host/container on the tailnet. Code-only when you reach it; the operator provisions tailnet/SSH access and runs the cross-tailnet exercise. Never try to join the tailnet or hold SSH creds from inside the sandbox.

## Plan (implementation plan `fzfind-build-plan`, 8 phases)
1. Scaffold Go CLI — `go mod init fzfind`, `cmd/fzfind/`, `internal/{walk,match,content,query,config,output}/`, `--help`/`--version`, baseline tests.
2. Filename fuzzy find.
3. Content fuzzy find.
4. Flexible regex query engine.
5. Configuration system.
6. Human + JSON output.
7. Remote over Tailscale (operator-gated).
8. Polish, docs, release readiness.

## Sandbox build notes (important)
- The sandbox `/tmp` is mounted **noexec**, so `go test` (which compiles a test binary to `$TMPDIR` and runs it) fails with a permission/exec denial. Export **`GOTMPDIR=/workspace/.gotmp`** (already gitignored) before `go test`/`go run`. Keep `GOCACHE=/workspace/.go-cache` and `GOMODCACHE=/workspace/.gomodcache` under the writable workspace too. These dirs are gitignored — don't commit them.

## Working agreement
- One shippable phase per turn; mark the phase `in_progress` when you start and `complete` when done (`mission-control plan`/phase CLI).
- Commit incrementally; `go test ./...` should pass at each phase boundary.
- Record non-obvious design decisions as project thoughts.
- An architecture sketch exists: diagram slug `fzfind-core-architecture-v1` (nodes: cli, config, walk, match, content, query, output, remote) — consult/cite it by slug/nodeKey where useful.
