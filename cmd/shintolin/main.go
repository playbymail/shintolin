// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

// Command shintolin serves the game.
//
//	shintolin -env <environment> [serve [-addr host:port] [-db path] [-trust-proxy]]
//	shintolin -env <environment> initdb [-db path]
//	shintolin -env <environment> tick [-db path] <ap|hunger|day>
//	shintolin -env <environment> admin [-db path] <task> [player ...]
//	shintolin -env <environment> backup [-db path] <file>
//	shintolin -env <environment> play [-db path] [-seed n] [-now time] [script ...]
//	shintolin version
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/playbymail/shintolin"
	"github.com/playbymail/shintolin/internal/cerrs"
	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/dotenv"
	"github.com/playbymail/shintolin/internal/game"
	"github.com/playbymail/shintolin/internal/store"
	"github.com/playbymail/shintolin/internal/web"
)

const (
	ErrUnknownCommand = cerrs.Error("unknown command")
	// ErrUnknownAdminTask is returned by admin for a task it does not have.
	ErrUnknownAdminTask = cerrs.Error("unknown admin task")
	// ErrNoPlayers is returned by an admin task that was given nobody to
	// act on.
	ErrNoPlayers = cerrs.Error("no players named")
	// ErrNoBackupFile is returned by backup when it is not given exactly
	// one file to write.
	ErrNoBackupFile = cerrs.Error("no backup file named")
)

// stdin is where play reads a script from when it is given no file. A test
// replaces it.
var stdin io.Reader = os.Stdin

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	if errors.Is(err, flag.ErrHelp) {
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "shintolin:", err)
		os.Exit(1)
	}
}

// run parses the global flags and runs one subcommand; with none it serves.
// It returns when the subcommand finishes or ctx is cancelled.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	global := flag.NewFlagSet("shintolin", flag.ContinueOnError)
	global.SetOutput(stderr)
	global.Usage = func() {
		fmt.Fprintln(stderr, "usage: shintolin -env <environment> [command] [flags]")
		fmt.Fprintln(stderr, "\ncommands:")
		fmt.Fprintln(stderr, "  serve      run the web server (the default)")
		fmt.Fprintln(stderr, "  initdb     create the database tables")
		fmt.Fprintln(stderr, "  tick       run one group of ticks now: ap, hunger or day")
		fmt.Fprintln(stderr, "  admin      grant AP, and mark players as donors or administrators")
		fmt.Fprintln(stderr, "  backup     copy the database to a new file, safely while the server runs")
		fmt.Fprintln(stderr, "  play       run a script of game commands, printing JSON")
		fmt.Fprintln(stderr, "  version    print the version")
		fmt.Fprintln(stderr, "\nflags:")
		global.PrintDefaults()
	}
	env := global.String("env", os.Getenv("PBEM_ENV"),
		"environment: development, test, production or agent (default $PBEM_ENV)")
	if err := global.Parse(args); err != nil {
		return err
	}

	command, rest := "serve", global.Args()
	if len(rest) > 0 {
		command, rest = rest[0], rest[1:]
	}

	switch command {
	case "version":
		_, err := fmt.Fprintln(stdout, shintolin.Version().String())
		return err
	case "serve":
		// The environment files supply the defaults for the serve flags,
		// so they are loaded before those flags are defined.
		if err := dotenv.Load(*env); err != nil {
			return fmt.Errorf("-env %q: %w", *env, err)
		}
		return serve(ctx, *env, rest, stderr)
	case "initdb":
		if err := dotenv.Load(*env); err != nil {
			return fmt.Errorf("-env %q: %w", *env, err)
		}
		return initDB(ctx, rest, stdout, stderr)
	case "tick":
		if err := dotenv.Load(*env); err != nil {
			return fmt.Errorf("-env %q: %w", *env, err)
		}
		return tick(ctx, rest, stdout, stderr)
	case "admin":
		if err := dotenv.Load(*env); err != nil {
			return fmt.Errorf("-env %q: %w", *env, err)
		}
		return admin(ctx, rest, stdout, stderr)
	case "backup":
		if err := dotenv.Load(*env); err != nil {
			return fmt.Errorf("-env %q: %w", *env, err)
		}
		return backup(ctx, rest, stdout, stderr)
	case "play":
		if err := dotenv.Load(*env); err != nil {
			return fmt.Errorf("-env %q: %w", *env, err)
		}
		return play(ctx, rest, stdin, stdout, stderr)
	default:
		return fmt.Errorf("%q: %w", command, ErrUnknownCommand)
	}
}

// serveConfig is the result of parsing the serve flags.
type serveConfig struct {
	addr       string
	db         string
	trustProxy bool
	// maxOnline is how many players may be online at once; 0 is no limit.
	maxOnline int
}

// parseServeFlags reads the serve flags, taking each default from the
// SHINTOLIN_ variable of the same meaning.
func parseServeFlags(args []string, stderr io.Writer) (serveConfig, error) {
	var cfg serveConfig

	// A bad SHINTOLIN_TRUST_PROXY must not silently turn the setting off.
	trustProxy := false
	if v, ok := os.LookupEnv("SHINTOLIN_TRUST_PROXY"); ok && v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return cfg, fmt.Errorf("SHINTOLIN_TRUST_PROXY=%q: not a boolean", v)
		}
		trustProxy = b
	}
	maxOnline := 0
	if v, ok := os.LookupEnv("SHINTOLIN_MAX_ONLINE"); ok && v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return cfg, fmt.Errorf("SHINTOLIN_MAX_ONLINE=%q: not a whole number of players", v)
		}
		maxOnline = n
	}

	fs := flag.NewFlagSet("shintolin serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&cfg.addr, "addr",
		net.JoinHostPort(
			cmp.Or(os.Getenv("SHINTOLIN_HOST"), "localhost"),
			cmp.Or(os.Getenv("SHINTOLIN_PORT"), "8080")),
		"listen address (default from $SHINTOLIN_HOST and $SHINTOLIN_PORT)")
	dbFlag(fs, &cfg.db)
	fs.BoolVar(&cfg.trustProxy, "trust-proxy", trustProxy,
		"take the client address from X-Forwarded-For (default from $SHINTOLIN_TRUST_PROXY)")
	fs.IntVar(&cfg.maxOnline, "max-online", maxOnline,
		"players who may be online at once, not counting administrators and donors; 0 is no limit (default from $SHINTOLIN_MAX_ONLINE)")
	if err := fs.Parse(args); err != nil {
		return cfg, err
	}
	if cfg.maxOnline < 0 {
		return cfg, fmt.Errorf("serve: -max-online %d: not a whole number of players", cfg.maxOnline)
	}
	if fs.NArg() > 0 {
		return cfg, fmt.Errorf("serve: unexpected argument %q", fs.Arg(0))
	}
	return cfg, nil
}

// dbFlag defines the -db flag, which serve, initdb, tick and admin share.
func dbFlag(fs *flag.FlagSet, db *string) {
	fs.StringVar(db, "db", cmp.Or(os.Getenv("SHINTOLIN_DATABASE"), "shintolin.db"),
		"database file, or "+store.Memory+" for one that is gone when the command ends (default from $SHINTOLIN_DATABASE)")
}

// initDB creates the database file if it does not exist, and any table or
// index it lacks. It never changes or removes existing rows, so it is safe
// to run against a database that is in use.
func initDB(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	var db string
	fs := flag.NewFlagSet("shintolin initdb", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dbFlag(fs, &db)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("initdb: unexpected argument %q", fs.Arg(0))
	}

	// The tables hold ids of the static data, so refuse to set up a
	// database for a build whose data is broken.
	if _, err := data.Load(); err != nil {
		return err
	}

	st, err := store.Open(db)
	if err != nil {
		return err
	}
	if err := st.InitSchema(ctx); err != nil {
		return errors.Join(err, st.Close())
	}
	if err := st.Close(); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "initialised database %s\n", db)
	return err
}

// tick runs one group of ticks by hand, as the server does when the group
// falls due, and records it as run. A server that is running at the time
// does not then run the group again for the same boundary.
//
// Ruby: running crons-ap.rb, crons-hunger.rb or crons-day.rb.
func tick(ctx context.Context, args []string, stdout, stderr io.Writer) (err error) {
	var db string
	fs := flag.NewFlagSet("shintolin tick", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: shintolin -env <environment> tick [flags] <ap|hunger|day>")
		fs.PrintDefaults()
	}
	dbFlag(fs, &db)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("tick: want one group, ap, hunger or day: %w", game.ErrUnknownTickGroup)
	}
	group := game.TickGroup(fs.Arg(0))
	if !slices.Contains(game.TickGroups, group) {
		return fmt.Errorf("tick %q: %w", fs.Arg(0), game.ErrUnknownTickGroup)
	}

	d, err := data.Load()
	if err != nil {
		return err
	}
	st, err := store.Open(db)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, st.Close()) }()
	if err := st.InitSchema(ctx); err != nil {
		return err
	}
	sched := &game.Scheduler{Store: st, Data: d}
	if err := sched.RunGroup(ctx, group); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "ran the %s ticks in %s\n", group, db)
	return err
}

// grantedAPTenths is the AP that admin grant-ap gives, in tenths.
//
// Ruby: 'ap'=>999 in admin.cgi.
const grantedAPTenths = 9990

// adminTasks are the tasks of the admin subcommand. Each acts on one player
// and returns what to print for them.
var adminTasks = map[string]func(tx *store.Tx, u *store.User) (string, error){
	"grant-ap": func(tx *store.Tx, u *store.User) (string, error) {
		return "has 999 AP", tx.SetAP(u.ID, grantedAPTenths)
	},
	"set-donor": func(tx *store.Tx, u *store.User) (string, error) {
		return "is a donor", tx.SetDonated(u.ID, true)
	},
	"unset-donor": func(tx *store.Tx, u *store.User) (string, error) {
		return "is not a donor", tx.SetDonated(u.ID, false)
	},
	"set-admin": func(tx *store.Tx, u *store.User) (string, error) {
		return "is an administrator", tx.SetAdmin(u.ID, true)
	},
	"unset-admin": func(tx *store.Tx, u *store.User) (string, error) {
		return "is not an administrator", tx.SetAdmin(u.ID, false)
	},
}

// adminLists are the tasks of the admin subcommand that take no players
// and list some.
var adminLists = map[string]func(tx *store.Tx) ([]*store.User, error){
	"donors": (*store.Tx).Donors,
	"admins": (*store.Tx).Admins,
}

// admin does by hand what the game gives no page for: it grants AP, and
// marks players as donors, who are exempt from the IP limit, or as
// administrators, who may use the map editor. Players are named, and one
// name that is not known stops the task with nothing changed.
//
// Ruby: admin.cgi and mondo.cgi, two URLs that anyone could fetch, with
// the ids of the players written into them. admin.cgi gave its players 999
// AP; as there, the next hourly tick takes that down to 100. mondo.cgi made
// its players donors and listed every donor, which is the donors task.
func admin(ctx context.Context, args []string, stdout, stderr io.Writer) (err error) {
	var db string
	fs := flag.NewFlagSet("shintolin admin", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: shintolin -env <environment> admin [flags] <task> [player ...]")
		fmt.Fprintln(stderr, "\ntasks:")
		fmt.Fprintln(stderr, "  grant-ap player ...     give each player 999 AP, until the next hourly tick")
		fmt.Fprintln(stderr, "  set-donor player ...    lift the IP limit for each player")
		fmt.Fprintln(stderr, "  unset-donor player ...  apply the IP limit to each player again")
		fmt.Fprintln(stderr, "  set-admin player ...    let each player use the map editor")
		fmt.Fprintln(stderr, "  unset-admin player ...  stop each player using the map editor")
		fmt.Fprintln(stderr, "  donors                  list the donors")
		fmt.Fprintln(stderr, "  admins                  list the administrators")
		fmt.Fprintln(stderr, "\nflags:")
		fs.PrintDefaults()
	}
	dbFlag(fs, &db)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return fmt.Errorf("admin: want a task: %w", ErrUnknownAdminTask)
	}
	name, players := fs.Arg(0), fs.Args()[1:]
	task, list := adminTasks[name], adminLists[name]
	switch {
	case task == nil && list == nil:
		return fmt.Errorf("admin %q: %w", name, ErrUnknownAdminTask)
	case task != nil && len(players) == 0:
		return fmt.Errorf("admin %s: %w", name, ErrNoPlayers)
	case list != nil && len(players) > 0:
		return fmt.Errorf("admin %s: unexpected argument %q", name, players[0])
	}

	st, err := store.Open(db)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, st.Close()) }()
	if err := st.InitSchema(ctx); err != nil {
		return err
	}

	var lines []string
	err = st.Update(ctx, func(tx *store.Tx) error {
		if list != nil {
			users, err := list(tx)
			for _, u := range users {
				lines = append(lines, u.Name)
			}
			return err
		}
		for _, player := range players {
			u, err := tx.UserByName(player)
			if err != nil {
				return fmt.Errorf("player %q: %w", player, err)
			}
			did, err := task(tx, u)
			if err != nil {
				return err
			}
			lines = append(lines, u.Name+" "+did)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, line := range lines {
		if _, err := fmt.Fprintln(stdout, line); err != nil {
			return err
		}
	}
	return nil
}

// backup writes a consistent copy of the database to a new file. It is safe
// to run while the server is using the database. It refuses a database that
// does not exist, which opening it would otherwise create empty, and a file
// that is already there.
func backup(ctx context.Context, args []string, stdout, stderr io.Writer) (err error) {
	var db string
	fs := flag.NewFlagSet("shintolin backup", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: shintolin -env <environment> backup [flags] <file>")
		fs.PrintDefaults()
	}
	dbFlag(fs, &db)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("backup: want one file to write: %w", ErrNoBackupFile)
	}
	dest := fs.Arg(0)
	if db != store.Memory {
		if _, err := os.Stat(db); err != nil {
			return fmt.Errorf("backup: database: %w", err)
		}
	}
	if _, err := os.Lstat(dest); err == nil {
		return fmt.Errorf("backup %s: %w", dest, os.ErrExist)
	}

	st, err := store.Open(db)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, st.Close()) }()
	if err := st.Backup(ctx, dest); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "backed up %s to %s\n", db, dest)
	return err
}

// serve runs the web server and the ticks until ctx is cancelled, then
// shuts them down.
func serve(ctx context.Context, env string, args []string, stderr io.Writer) (err error) {
	cfg, err := parseServeFlags(args, stderr)
	if err != nil {
		return err
	}

	// A misspelt key in the static data stops the server here, at startup,
	// instead of being ignored until a player trips over it.
	d, err := data.Load()
	if err != nil {
		return err
	}

	// Opening the database applies the schema too, so a new database, or
	// one from an older version that lacks a table, needs no separate step.
	st, err := store.Open(cfg.db)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, st.Close()) }()
	if err := st.InitSchema(ctx); err != nil {
		return err
	}

	rnd := game.NewRandomRand()
	handler, err := web.NewHandler(web.Config{
		Store:      st,
		Data:       d,
		Rand:       rnd,
		TrustProxy: cfg.trustProxy,
		MaxOnline:  cfg.maxOnline,
		Links: web.Links{
			Forum:  os.Getenv("SHINTOLIN_FORUM_URL"),
			Wiki:   os.Getenv("SHINTOLIN_WIKI_URL"),
			Source: os.Getenv("SHINTOLIN_SOURCE_URL"),
			Donate: os.Getenv("SHINTOLIN_DONATE_URL"),
		},
	})
	if err != nil {
		return err
	}

	ln, err := net.Listen("tcp", cfg.addr)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	fmt.Fprintf(stderr, "shintolin %s: env %s, database %s, trust-proxy %t, max-online %d\n",
		shintolin.Version().String(), env, cfg.db, cfg.trustProxy, cfg.maxOnline)
	fmt.Fprintf(stderr, "listening on http://%s\n", ln.Addr())

	// The ticks run beside the server, as cron ran them beside the CGI
	// scripts. They stop with ctx, and the database is not closed until
	// the one in hand has finished.
	tickCtx, stopTicks := context.WithCancel(ctx)
	var ticks sync.WaitGroup
	ticks.Go(func() { (&game.Scheduler{Store: st, Data: d, Rand: rnd}).Run(tickCtx) })
	defer func() {
		stopTicks()
		ticks.Wait()
	}()

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	fmt.Fprintln(stderr, "stopped")
	return nil
}
