# Project Workflow

Guidance for agents when working in this repository.

## Priorities

Fix bugs before adding features.
When proposing what to work on next, first check for open bugs (`gh issue list --label bug --state open`).
If any are open, propose working on them instead of new features or documentation.
An explicit request from the user takes precedence; do the requested work.

## Build and test

Prefer `go run` to `go build`:

```sh
go run ./cmd/shintolin -env agent      # run using the agent's environment
```

Put any binary you do build, and every other scratch artifact, under `tmp/`.
Never write build artifacts or output files to the repository root.
`tmp/` is git-ignored, and `go.mod` has an `ignore` directive that keeps `./...` out of it.
Git does not track `tmp/`, so create it (`mkdir -p tmp`) before the first run in a fresh clone.

The checks, from the repository root:

```sh
go vet ./...
go test ./...
```

Before committing, both must pass if the commit changes Go code, `go.mod`, or `go.sum`.
Documentation-only changes need no checks.

## The agent environment

Commands select their settings with `-env` (or `PBEM_ENV`): `development`, `test`, `production`, or `agent`.
The `agent` environment is reserved for agents.
Always pass `-env agent`; never run as `development` or `production`.

- Shared settings are in `.env.agent`, which is committed and holds no secrets.
- Local settings and secrets are in `.env.agent.local`, which Git ignores.
  Agents may read and edit it.
- Do not read `.env.development.local`, `.env.production.local`, or `.env.local` without asking.
  They hold the user's own secrets.

The agent environment listens on `localhost:18443` and keeps its database at `tmp/shintolin-agent.db`.
Caddy proxies `https://htmx-app.localhost:8443` to that port, so a running agent server is reachable at its public URL.
The user tests on a different port.
Stop any server you start, so the port is free for the next run.

The agent database is disposable.
Delete it to start from an empty schema.
A new database has no accounts.
Make an administrator by signing up through the home page (or with `play`'s `signup` command) and then marking the player:

```sh
go run ./cmd/shintolin -env agent admin set-admin <player name>
```

Use `example.com` addresses for accounts you create.
The game sends no email.
If it ever does, email in the agent environment must go to a Mailgun sandbox, which delivers only to the address in `SHINTOLIN_MAILGUN_SANDBOX_TO_ADDR`.
Never send to any other address.

## Production

The game runs at `https://shintolin.pbbgaming.com`, on a DigitalOcean droplet reached with `ssh shintolin.pbbgaming.com` (as root).
`DEPLOY.md` says how it is laid out and how to deploy; `deploy/deploy.sh` does the deploying.
Agents are authorized to deploy with it, and to use `ssh` and `scp` on that host.
Deploy only committed work whose checks pass; the script refuses a dirty tree and runs the checks itself.

## Verification

Tests are the first line: every change to Go code comes with tests, and `go test ./...` passes.

Use `/usr/bin/curl`, not Homebrew's; only the system one trusts Caddy's local certificate authority.
If the public URL does not answer but `http://localhost:18443/healthz` does, Caddy is not running.
Ask the user to start it; never start it yourself.

Report what you ran and what you saw.
If a check was skipped or failed, say so.

## Versioning

- Semantic versioning.
  The current version lives in `version.go` as a `semver.Version` literal (`Major`, `Minor`, `Patch`, `PreRelease`), from `github.com/maloquacious/semver`.
- **Every commit that changes Go code (including `go.mod` and `go.sum`) must bump the version in `version.go`.**
  Documentation-only commits are encouraged to bump it but are not required to.
- Choose the bump by the change: patch for fixes, minor for new features, major for any breaking change.
- The project has left alpha: versions carry no pre-release label.
  Do not add one unless the user asks.

### Tags

- Don't tag commits.

## Git workflow

- Commit directly to `main`.
  No feature branches or pull requests; this is a standing decision, not an alpha-only rule, and Git history is the recovery mechanism.
- Agents are authorized to commit and push each task to `origin` as it is completed, provided all checks pass and Go code changes include a version bump.
- Never commit a `.local` environment file, a database, or anything under `tmp/`.
- Agents are authorized to create GitHub labels as needed.

## CI

Do not create GitHub Actions workflows or other GitHub CI actions.
Run the checks above locally instead.
