# Shintolin

Shintolin is a browser-based multiplayer game set in the Stone Age.
It was written in 2010 as Ruby CGI scripts over MySQL, and is being ported here to a single Go binary over SQLite.

The repository holds both for now: the Ruby original at the root, which is the specification of the port and no longer runs, and the Go port.

- `cmd/shintolin/README.md`: the binary, its commands and its settings.
- `PORTING.md`: the plan of the port and what is left of it.
- `PLAYTHROUGH.md`: the scripted play-through that checks the port end to end.
- `WORKFLOW.md`: how to build, test and commit.
- `README`: the original's own instructions, kept until the Ruby goes.

```sh
go test ./...
go run ./cmd/shintolin -env development initdb
go run ./cmd/shintolin -env development play scripts/dev-map.jsonl
go run ./cmd/shintolin -env development
```

## Sources

What in this repository came from somewhere else.

| What | Where it is | From | Licence |
|------|-------------|------|---------|
| The game: its rules, text, data, stylesheet and tile images | The Ruby files at the root; `internal/data/data.json` and `internal/web/static/`, which were made from them | Shintolin, copyright 2010 Isaac Lewis | AGPL-3.0-or-later |
| The map for development and testing | `tools/mapimport/shintolin.tsv`, and most of `scripts/dev-map.jsonl`, which is made from it | `data/map-backups/shintolin.tsv` of [JohnJuraz/shintolin-1](https://github.com/JohnJuraz/shintolin-1) at commit `de75121`: a fork, by way of `tmpillbox/shintolin`, of [troygoode/shintolin](https://github.com/troygoode/shintolin), a rewrite of the game for Node | AGPL-3.0 |

Notes on the map:

- It is the world of that rewrite, not of the 2010 game, whose map lived in a MySQL database that is not in this repository.
- The file is copied as it was. `tools/mapimport` turns it into the script, and says how in its comments.
- That port renamed the terrains and added some. Each is turned into a terrain this game already has, and none is added: its three heights of cliff face are all the low cliff face here, for one.
  Its tiles of `nothing`, which nobody may enter, are left unpainted.
- 44 is added to every x and -38 to every y, so that the square new players start in is on mapped ground.
- 118 tiles of the script are not from that map. They are in `tools/mapimport/additions.tsv`, and widen the Westwood to the west so that it has the 300 tiles of forest and open ground that its first animal needs.

## Licence

AGPL-3.0-or-later; see `LICENSE`.
