# shintolin

The one binary of the game: the web server, the ticks, and the maintenance commands.

```sh
shintolin -env <environment> [command] [flags]
```

| Command   | What it does |
|-----------|--------------|
| `serve`   | Runs the web server and the ticks. The default when no command is given. |
| `initdb`  | Creates the database tables. Safe to repeat. |
| `tick`    | Runs one group of ticks now: `ap`, `hunger` or `day`. |
| `admin`   | Grants AP, and marks players as donors or administrators. |
| `backup`  | Copies the database to a new file, safely while the server runs: `backup <file>`. |
| `play`    | Runs a script of game commands with no web server, and prints JSON. See below. |
| `version` | Prints the version. |

`shintolin -h` lists the commands, and `shintolin -env <environment> <command> -h` lists a command's flags.

## Settings

`-env` is one of `development`, `test`, `production` or `agent`, and defaults to `$PBEM_ENV`.
Every command but `version` needs it.

A setting is taken from the first of these that has it:

1. a flag on the command line;
2. the process environment;
3. the environment files in the **working directory**, highest precedence first:
   `.env.{env}.local`, `.env.local`, `.env.{env}`, `.env`;
4. the built-in default.

| Setting                 | Flag           | Default        | Used by |
|-------------------------|----------------|----------------|---------|
| `SHINTOLIN_DATABASE`    | `-db`          | `shintolin.db` | `serve`, `initdb`, `tick`, `admin`, `backup`, `play` |
| `SHINTOLIN_HOST`        | `-addr`        | `localhost`    | `serve` |
| `SHINTOLIN_PORT`        | `-addr`        | `8080`         | `serve` |
| `SHINTOLIN_TRUST_PROXY` | `-trust-proxy` | off            | `serve` |
| `SHINTOLIN_MAX_ONLINE`  | `-max-online`  | 0, no limit    | `serve` |

A file never overrides a variable that is already set in the process environment.

`SHINTOLIN_MAX_ONLINE` is how many players may be online at once: logged in, with a session that has not gone 30 minutes unused.
A login past it is refused with a message on the home page, which also shows the count.
Administrators and donors are always let in (and counted), and so is a player who is online already in another browser.

`-db :memory:` keeps the database in memory: a new, empty world that is gone when the command ends.
It is for trying things out and for tests. `serve` runs on it like any other database, one request at a time.

## Playing from the command line

`play` drives the game without the web server.
It calls the same rules the pages call, so a script does what a browser would, minus the session and the IP limit.

```sh
shintolin -env agent play -db :memory: -seed 7 -now 2026-06-01T12:00:00Z script.jsonl
```

A script is one JSON object to a line.
Blank lines and lines that start with `#` are skipped.
With no script named, the commands are read from the standard input.

```json
{"do":"paint","terrain":"forest","region":"Midlands","x":-20,"y":-20,"w":41,"h":41}
{"do":"signup","name":"Ug"}
{"do":"act","as":"Ug","action":"search"}
{"do":"act","as":"Ug","action":"move","x":1}
{"do":"look","as":"Ug"}
```

| `do`     | Members | What it does |
|----------|---------|--------------|
| `signup` | `name`; optional `password`, `settlement` (its name) | Makes a player. Without a password the player cannot log in through the web. |
| `act`    | `as`, `action`; optional `item` and `building` (keys from `data.json`), `number`, `x`, `y`, `z`, `text`, `option`, `target` | Performs an action of the game screen. `action` is the button's label in lower case; `play -h` lists them. |
| `look`   | `as` | Reports the player and what they can see. Changes nothing. |
| `walk`   | `as`, `x`, `y` | Walks to a tile a step at a time, by the way that costs the least AP: round a cliff, through a ford. |
| `forage` | `as`, `until_has` (item keys and amounts); optional `drop` (item keys), `times` | Searches until the player carries what is asked for, going on to the nearest tile of the same terrain when one is searched out. Drops anything in `drop`, and any more of an item than was asked for. |
| `hunt`   | `as`, `animal` (its key); optional `item` (the weapon; fists if left out), `times` | Walks to the nearest animal of the kind, by the way `walk` would take, and attacks it until it is dead, following it when it flees. |
| `skill`  | `as`, and `buy` or `sell` (a skill's key) | The skills page. |
| `vote`   | `as`, `candidate` (a player's name) | Supports a resident for leader. |
| `settlement` | `as`, `name`, `set`, `value` | Changes one thing about a settlement, as its leader: `allow_new_users` (`"1"` or `"0"`), `description`, `image`, `motto`, `name`, `title` or `website`. |
| `tick`   | `group`: `ap`, `hunger` or `day` | Runs a group of ticks. |
| `admin`  | `task`, `players` | A task of the `admin` command that takes players, such as `grant-ap`. |
| `paint`  | `terrain`, `region` (keys), `x`, `y`; optional `w`, `h` | Sets the terrain of a rectangle of tiles, as the map editor does. At most 10000 tiles. |
| `wait`   | `for`: a duration such as `"1h"`, or `until`: a season | Moves the script's clock on, by the duration or to the start of the season. It runs no ticks. |

An `act` may be repeated: `"times":6` does it six times, and `"until":"you find"` does it until the outcome has that text in it, at most `times` times (100 if left out).
`act`, `look`, `skill` and `vote` take `"expect"`: text the outcome must have in it, or for `look` the description or a message.
A command that does not end as expected fails, which is how a script checks itself.

`walk`, `forage` and `hunt` are made of the game's own actions, each paid for in AP; they fail, and are undone, when the player can go no further.

A target is one of `{"user":"Og"}`, `{"animal":12}` and `{"building":[9,13]}`; `look` gives the ids of the animals on the tile.
A move takes offsets: `"z":1` goes into a building and `"z":-1` comes out.

Each command prints one JSON object on a line:

```json
{"line":4,"do":"act","ok":true,"outcome":"You head East.","html":"You head East.","now":"2026-06-01T12:00:00Z","player":{"id":1,"name":"Ug","x":19,"y":-20,"z":0,"hp":50,"max_hp":50,"ap":97,"hunger":9,"xp":{"craft":0,"herbal":0,"wander":0,"warrior":0},"weight":9,"inventory":{"noobcake":9},"skills":[]}}
```

- `outcome` is what the game told the player, as text, and `html` is the same as the game made it.
  When the game refuses something ("You cannot build here."), that is the outcome, and `ok` is true.
  An action with no outcome did nothing, as when the player has no AP left.
- `ok` is false when the command itself is wrong: a member it does not have, a player or a key that does not exist.
  `error` says why, and nothing the command did is kept.
  The script stops there and `play` exits with status 1; `-keep-going` runs the rest first.
- `player` follows every command made as a player. `look` adds `scene`: the terrain, the building, the description, the actions offered, the other players, the animals and the messages.

Each command is one transaction, as each request is.
`-seed` fixes the random source and `-now` the clock, so the same script on a new database gives the same output; without them both are the real thing.
`play` may be run against the database of a server that is running, as `admin` and `tick` may.

## The scripts

`scripts/` holds two scripts for `play`.

- `dev-map.jsonl` paints the map for development and testing: 4528 tiles in six regions, from -35 to 49 east and -76 to 30 south.
  It covers the square new players start in, all but two tiles.
  Run it once on a new database; running it again puts back any tile whose terrain has changed.

  Do not edit it: `tools/mapimport` writes it from the map of another port of the game (see Sources in the `README.md` at the root), and then adds the tiles of `tools/mapimport/additions.tsv`, which are our own.
  `go run ./tools/mapimport -o scripts/dev-map.jsonl` writes it again, and a test fails when the two disagree.
  `go run ./tools/mapimage` draws it, or any script of paint commands, to `tmp/dev-map.png`.

  ```sh
  shintolin -env agent play scripts/dev-map.jsonl
  ```

- `playthrough.jsonl` is the play-through of the port: two players go from signing up to a settlement with a leader.
  It needs the map, and a database with no players, so run it in memory:

  ```sh
  shintolin -env agent play -db :memory: scripts/dev-map.jsonl scripts/playthrough.jsonl
  ```

  It passes when the command exits with status 0. `PLAYTHROUGH.md` lists what it covers.

## Running from a directory the user cannot enter

The environment files are looked for in the working directory, and nowhere else.
If the user the command runs as may not search that directory, the files are skipped without a word, exactly as if they were not there.
The command then runs on the process environment, its flags and the built-in defaults.

This is what happens when root runs a maintenance command as the server's unprivileged user without leaving `/root`:

```sh
# in /root, as root
sudo -u shintolin shintolin -env production admin donors
```

No environment file is read here, so `SHINTOLIN_DATABASE` is not set, and the command looks for `shintolin.db` in `/root`, which it cannot open.
`sudo` also clears most of root's environment, so exporting the variable first does not help.

Name the database on the command line, with an absolute path:

```sh
sudo -u shintolin shintolin -env production admin -db /var/lib/shintolin/shintolin.db donors
```

Or run from the directory that holds the environment files:

```sh
sudo -u shintolin sh -c 'cd /var/lib/shintolin && shintolin -env production admin donors'
```

The paths above are examples; use the ones of the installation.

Two things are still errors, because they are mistakes and not a matter of where the command was run:

- an environment file that is there and cannot be read;
- an environment file that does not parse.

The maintenance commands need only the database, so `-db` is all they lose by skipping the files.
If a command ever needs more from the files than one flag can replace, the answer is to change where the settings come from, not to add to this section.
