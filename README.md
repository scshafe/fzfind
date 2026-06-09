# fzfind

fzfind is a Go CLI and thin HTTP server for fuzzy file-name search, in-document search, flexible regex query composition, scriptable JSON output, and remote search over SSH or HTTP. It is intentionally non-GUI: `--json` is the stable contract a future GUI or separate system can wrap.

## Build

```sh
make build
```

The binary is written to `bin/fzfind`.

Useful release checks:

```sh
make test
make lint
```

`make test` and `make lint` set `GOTMPDIR` to the repo-local `.gotmp` directory so Go commands work in restricted sandboxes.

## Usage

Show CLI help:

```sh
./bin/fzfind --help
```

### Filename Fuzzy Find

Search ranked file names under this repo:

```sh
./bin/fzfind --path . --include '*.go' cnfg
```

Bare filename queries use subsequence fuzzy matching, so `cnfg` matches `config.go` even though it is not a regex match. Use `-r`/`--require` when you want explicit regex matching.

Example output:

```text
score=  103.00  kind=filename  path=internal/config/config.go
score=   98.00  kind=filename  path=internal/config/config_test.go
```

### Content Search

Search inside files with `--content`:

```sh
./bin/fzfind --path . --content --include '*.go' --scope content 'type Runner interface'
```

Content hits include `line=<line>:<context>`:

```text
score=  814.00  kind=content   path=internal/remote/remote.go  line=16:type Runner interface {
```

### Flexible Regex Query Engine

Use required regex clauses with `-r` and optional weighted clauses with `-o`. Optional clauses default to score boosts; `--optional-mode any` requires at least one optional match and `--optional-mode all` requires every optional match.

```sh
./bin/fzfind --path . --include '*.go' \
  -r '.*\.go$' \
  -o 'test:5' \
  --optional-mode any \
  --scope name \
  --max-results 5
```

Scopes can be `name`, `content`, or `both`. You can also prefix individual clauses with `name:` or `content:`:

```sh
./bin/fzfind --path . --content --include '*.go' \
  --scope content \
  -r 'type Runner interface'
```

### Config

fzfind discovers `$HOME/.fzfind.json` and then `<path>/.fzfind.json`, with project config overriding user defaults. Use `--config <file>` to load one explicit config file instead.

Runnable config example:

```sh
tmpcfg=$(mktemp)
printf '%s\n' '{"include":["*.go"],"ranking":{"max_results":2},"search":{"scope":"name"}}' > "$tmpcfg"
./bin/fzfind --path . --config "$tmpcfg" main
rm "$tmpcfg"
```

Config shape:

```json
{
  "include": ["*.go", "*.md"],
  "exclude": ["vendor/**"],
  "search": {
    "path": ".",
    "hidden": false,
    "content": false,
    "scope": "both",
    "optional_mode": "boost",
    "optional_weight": 1
  },
  "ranking": {
    "max_results": 20
  },
  "server": {
    "addr": "127.0.0.1:17893",
    "url": "http://127.0.0.1:17893",
    "auth_token": "optional-shared-token"
  },
  "remote_targets": [
    {
      "name": "devbox",
      "host": "devbox.tailnet-name.ts.net",
      "user": "cole",
      "identity_file": "/home/cole/.ssh/fzfind",
      "path": "/srv/project",
      "enabled": true
    }
  ]
}
```

### JSON Output

`--json` emits the stable machine-readable contract intended for GUI and scripting consumers:

```sh
./bin/fzfind --path . --content --include '*.go' --scope content --json 'type Runner interface'
```

Top-level fields:

- `matches`: ranked results with `path`, `score`, `kind` (`filename` or `content`), `line`, `matched_text`, and optional `source` for remote hits.
- `skips`: skipped content files with `path`, `reason` (`binary` or `large`), and optional `source`.
- `errors`: non-fatal or fatal search errors with `message` and optional `source`.

### HTTP Server And Client Mode

Start a local HTTP server on loopback:

```sh
./bin/fzfind serve --addr 127.0.0.1:17893
```

Endpoints:

- `GET /healthz`: returns `{"ok":true}` without authentication.
- `POST /search`: accepts the same search parameters as the CLI and returns the existing `output.Document` JSON contract.

Protect `/search` with an optional bearer token:

```sh
./bin/fzfind serve --addr 127.0.0.1:17893 --auth-token "$FZFIND_TOKEN"
```

Use another machine or process as an HTTP client by setting `--server`. The CLI posts the query to `/search`, then renders the returned document as JSON or human output according to the local `--json` flag:

```sh
./bin/fzfind --server http://host:17893 --auth-token "$FZFIND_TOKEN" --json \
  --path /srv/project --include '*.go' --content 'Runner interface'
```

Config can also provide `server.url`, `server.addr`, and `server.auth_token`; CLI flags override config values.

### Remote Targets

Remote search uses SSH to operator-provisioned Tailscale hosts. fzfind does not manage Tailscale, SSH keys, agents, `known_hosts`, credentials, or remote installation. It assumes `fzfind` is already installed on the remote host and available on `PATH`.

Use `--dry-run` to inspect the exact SSH command without connecting:

```sh
tmpcfg=$(mktemp)
printf '%s\n' '{"remote_targets":[{"name":"devbox","host":"devbox.tailnet-name.ts.net","user":"cole","identity_file":"/home/cole/.ssh/fzfind","path":"/srv/project","enabled":true}]}' > "$tmpcfg"
./bin/fzfind --config "$tmpcfg" --remote devbox --dry-run main
./bin/fzfind --config "$tmpcfg" --all-remotes --dry-run --content 'Runner interface'
rm "$tmpcfg"
```

Dry-run output is the SSH argv rendered for review, for example:

```text
ssh -i /home/cole/.ssh/fzfind cole@devbox.tailnet-name.ts.net fzfind --path /srv/project --json main
```

Live remote runs merge local and remote results. Remote matches, skips, and errors include `source` with the remote target name.

## Exit Codes

- `0`: success, help, or version.
- `1`: runtime search or remote execution failure.
- `2`: CLI usage, config, or query validation error.
