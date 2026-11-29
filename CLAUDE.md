# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Read these first

- @WORKFLOW.md — binding rules for agents: priorities, the `agent` environment, checks, versioning, git workflow.
  Follow it exactly.
- @TOOLING.md — when to build a tool instead of running shell commands, and how a tool should behave.
- `PORTING.md` — the plan the Ruby-to-Go port followed: package layout, page and function mapping, design decisions, phases, and the list of known quirks of the original with what became of each.
  Read the relevant section before changing a rule.

## What this repository is

Shintolin is a 2010 browser-based Stone Age multiplayer game, written as Ruby 1.8 CGI scripts over MySQL.
It has been ported to a single Go binary (`github.com/playbymail/shintolin`).
The Ruby was removed at cutover; the tag `ruby-original` is the last commit that has it (`git show ruby-original:functions.rb`).

Every phase of `PORTING.md` is done; phase 5 (the actions) was done in batches 1 (`move`, `search`, `drop`, `take`, `give`), 2 (`say`, `chat`, `write`, the chat page), 3 (`attack`, `use`, frags), 4 (`craft`, `build`, `repair`, `chop tree`, `quarry`, `add fuel`), 5 (`dig`, `sow`, `water`, `harvest`, `fill`), 6 (`settle`, `join settlement`, `leave settlement`, `vote`), and 7 (the skills page, in `internal/game/skills.go` and `internal/web/skills.go`).
`cmd/shintolin` has the `serve` (the default), `initdb`, `tick`, `admin`, `backup`, `play` and `version` subcommands.
The game is deployed to `https://shintolin.pbbgaming.com` with `deploy/deploy.sh`; `DEPLOY.md` describes the server.
`play` (`cmd/shintolin/play.go`) runs a script of JSON commands straight against `game.Turn`, with no web server, and prints a JSON result for each; `cmd/shintolin/README.md` documents the commands.
Use it, not a server and `curl`, to try a rule out or to play through a change.
`scripts/dev-map.jsonl` is the map for development and testing, which `tools/mapimport` writes from the map of another port and from `tools/mapimport/additions.tsv`, the tiles of our own (do not edit the script by hand), and `scripts/playthrough.jsonl` the play-through of `PLAYTHROUGH.md`; `TestPlaythrough` in `cmd/shintolin/play_test.go` runs both, so a change to a rule that breaks the play-through fails `go test ./...`.
`serve` also runs the ticks: `game.Scheduler` (`internal/game/scheduler.go`) wakes on the hour and runs each group that is due, recording it in the `ticks` table.
The ticks themselves are the `Tick*` methods on `game.Turn` in `internal/game/ticks.go`, in three groups: `ap` (hourly), `hunger` (eight-hourly) and `day`.
`internal/web` serves `/healthz`, the embedded static files, the home page (`/`, `/index.cgi`), `POST /signup.cgi`, `/chat.cgi` (the chat page), `/skills.cgi` (buying and selling skills), and `/game.cgi`, which handles login and logout, shows the game screen, and performs the actions.
It also serves the pages of phase 7: `/profile.cgi` and `/settlement.cgi` (`profile.go`, `settlement.go`), `/rankings.cgi` (`rankings.go`), and `/map.cgi`, `/settle.cgi`, `/world.cgi`, `/edit-map.cgi`, `/terrain.cgi` and `/markov.cgi` (all in `maps.go`); any `*.php` path redirects to `/`.
Those handlers run inside `asVisitor`, `asPlayer` or `asAdmin` (`internal/web/pages.go`), which open the transaction, check the session, and build the `game.Turn`.
`internal/game` has signup, the random source, the IP limit, the clock (`clock.go`), the read-only rules (`rules.go`) the text and links (`describe.go`), and the actions (`actions*.go`): `Turn.Act` looks the posted action up in the `actions` map, and an action that is not there yet does nothing.
The rules are methods on `game.Turn`, which carries the transaction, the data, the clock, the random source and the viewer for one request.
`internal/web/views.go` builds the view structs that `templates/game.html` lays out.
The stylesheet, `faq.html` and the images have moved from the repository root to `internal/web/static/`; they are still served at their old URLs.
`internal/data` loads and validates the static data from the embedded `data.json`, the source of truth for it (it was converted from `data.rb`).
`internal/store` owns the SQLite database: `schema.sql`, the `View` and `Update` transactions, and the query methods on `*store.Tx`.
Accounts are made through the signup form; the `invite` subcommand described in `WORKFLOW.md` does not exist.
An administrator, who may use the map editor and the terrain list, is a player marked with `admin set-admin <player name>`.
Check what is actually there before relying on those commands.

## Commands

```sh
go vet ./...
go test ./...
go test ./internal/dotenv -run TestName      # a single test
go run ./cmd/shintolin -env agent            # serve; always -env agent
go run ./cmd/shintolin -env agent initdb     # create the tables; safe to repeat
go run ./cmd/shintolin -env agent tick day   # run a group of ticks now: ap, hunger or day
go run ./cmd/shintolin -env agent admin set-admin Ug   # also grant-ap, set-donor, unset-donor, unset-admin, donors, admins
go run ./cmd/shintolin -env agent play -db :memory: tmp/script.jsonl   # drive the game from a script; -h lists the commands
go run ./cmd/shintolin -env agent play scripts/dev-map.jsonl          # paint the development map into the agent database
go run ./cmd/shintolin -env agent play -db :memory: scripts/dev-map.jsonl scripts/playthrough.jsonl   # the play-through
go run ./tools/mapimport -o scripts/dev-map.jsonl   # write the development map again from tools/mapimport/shintolin.tsv
go run ./tools/mapimage                      # draw the development map to tmp/dev-map.png; any paint script may be named
```

Both checks must pass before committing any change to Go code, `go.mod` or `go.sum`, and such a commit must also bump `version.go`.
Build outputs and scratch files go under `tmp/` (create it with `mkdir -p tmp`), never the repository root.

## The Ruby original

The Ruby was the specification of the port, which was a read-and-translate; it is kept at the tag `ruby-original`.
To see what the original did, read it there: `git show ruby-original:functions.rb` holds nearly all of the game logic, `data.rb` the static data, `game.cgi` and `game_display.rb` the game screen, and the other `*.cgi` files one page each.
It cannot be run: it needs Ruby 1.8 and the old `mysql` gem.
Behaviour of the original that looked wrong is in `PORTING.md` section 7, each with the decision taken.

## The Go port

Layout (`PORTING.md` section 2): `cmd/shintolin`, then `internal/data` (typed static data), `internal/store` (all SQL), `internal/game` (rules; no HTTP, no SQL strings), `internal/web` (handlers, templates, static files).
`game` depends on `data` and `store`; `web` depends on `game`.

Conventions to keep:

- A Go function ported from the Ruby names the function it came from in a `Ruby:` line of its doc comment, a method as `Class#name`.
  Keep those lines; they say where to look at the tag `ruby-original`.
- Surprising Ruby behaviour is recorded in `PORTING.md` section 7 with a decision.
  Fix crashes and security holes; preserve anything that affects game balance.
- The clock and the random source are injected, so tests run with a fixed time and seed.
- URLs keep their `.cgi` names so existing links and forms work unchanged.
- Sentinel errors are untyped constants of type `cerrs.Error` (see `internal/dotenv` for the pattern).
- Refer to static data by key (`d.Items.Key("log")`), never by a literal id.
  If the Ruby used a literal id, add the pair to `pinned` in `internal/data/validate.go`.
- Functions in `internal/game` that return HTML say so in their doc comments and escape player-supplied text; the body of a stored message is HTML already, so an action must escape player text before storing it (`PORTING.md` section 5.4).
- Tick tests move the turn's clock (`w.Now`, `w.season`) and scheduler tests use `newSchedWorld` in `internal/game/scheduler_test.go`; neither sleeps.
- Game tests that need a database use `inWorld` in `internal/game/describe_test.go`; game screen tests use `newScene` in `internal/web/game_test.go`, and the tests of the other pages add `fetch`, `send` and `found` to it in `internal/web/pages_test.go`.
- Handler tests build a site with `newSite` in `internal/web/accounts_test.go`: a temporary database, a clock the test moves, and a seeded random source.
- `http.CrossOriginProtection` wraps the mux and is the guard against cross-site request forgery; forms carry no token.
  It guards only POSTs, so nothing a player does may happen on a GET: give every new handler that changes state a `POST` pattern (`PORTING.md` section 5.5).
- Pages are `html/template` files under `internal/web/templates/`, with the Ruby markup kept so `shintolin.css` applies unchanged.
- Store tests use a database file under `t.TempDir()`; `store.Open(store.Memory)` (`-db :memory:` on the command line) is a database in memory, with one connection, for tests and scripts that need no file; AP is in tenths (`ap_tenths`), and times are Unix seconds in UTC passed in from Go.
- Go files start with the copyright and `SPDX-License-Identifier: AGPL-3.0-or-later` header used in `version.go`.

Environment files are loaded by `internal/dotenv`, highest precedence first: `.env.{env}.local`, `.env.local`, `.env.{env}`, `.env`.
The real process environment always wins, and a variable that is already set is never overwritten.
Settings use the `SHINTOLIN_` prefix.
