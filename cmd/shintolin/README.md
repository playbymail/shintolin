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
| `SHINTOLIN_DATABASE`    | `-db`          | `shintolin.db` | `serve`, `initdb`, `tick`, `admin` |
| `SHINTOLIN_HOST`        | `-addr`        | `localhost`    | `serve` |
| `SHINTOLIN_PORT`        | `-addr`        | `8080`         | `serve` |
| `SHINTOLIN_TRUST_PROXY` | `-trust-proxy` | off            | `serve` |

A file never overrides a variable that is already set in the process environment.

`-db :memory:` keeps the database in memory: a new, empty world that is gone when the command ends.
It is for trying things out and for tests. `serve` runs on it like any other database, one request at a time.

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
