# Remote Search Over Tailscale

fzfind can run the same search on named remote targets by shelling out to the system `ssh` client. The intended transport is SSH to hosts that are reachable by their Tailscale tailnet names.

## Assumptions

- The operator provisions Tailscale and SSH access outside fzfind.
- The local machine can resolve and reach the configured tailnet host names.
- `fzfind` is installed on each remote host and available on the remote user's `PATH`.
- fzfind does not manage SSH keys, agents, known hosts, Tailscale auth, or credentials.
- Remote execution runs `ssh [-i identity_file] [user@]host fzfind <forwarded args> --json` and parses the remote JSON output.

## Config

Remote targets live in `.fzfind.json` under `remote_targets`:

```json
{
  "remote_targets": [
    {
      "name": "devbox",
      "host": "devbox.tailnet-name.ts.net",
      "user": "cole",
      "identity_file": "/Users/cole/.ssh/devbox_fzfind",
      "path": "/srv/project",
      "enabled": true
    }
  ]
}
```

Fields:

- `name`: CLI target name used with `--remote`.
- `host`: Tailscale DNS name or tailnet-reachable host name.
- `user`: optional SSH user. If omitted, SSH uses its normal default user/config.
- `identity_file`: optional SSH identity file passed as `ssh -i`.
- `path`: optional remote search root passed to remote fzfind as `--path`.
- `enabled`: optional; defaults to `true`. Disabled targets are skipped by `--all-remotes` and rejected by `--remote <name>`.

## Dry Run

Verify the exact command before any live remote execution:

```sh
fzfind --config .fzfind.json --remote devbox --dry-run --content needle
```

Example output:

```sh
ssh -i /Users/cole/.ssh/devbox_fzfind cole@devbox.tailnet-name.ts.net fzfind --path /srv/project --content --require needle --json
```

`--print-remote-cmd` is an alias for `--dry-run`.

## Running Searches

Search one target and merge remote hits with local hits:

```sh
fzfind --remote devbox needle
```

Search every enabled target:

```sh
fzfind --all-remotes --json needle
```

Remote matches, skips, and errors include a `source` field naming the remote target. Local results omit `source`.

## Security Notes

- Review `--dry-run` output before the first live run.
- Use SSH config, agents, `known_hosts`, and key permissions according to local policy.
- fzfind forwards search arguments and expects JSON on stdout from remote fzfind.
- A remote failure is reported as an error for that source; other local or remote results are still rendered.
