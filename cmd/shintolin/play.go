// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"html"
	"io"
	"log/slog"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/playbymail/shintolin/internal/cerrs"
	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/game"
	"github.com/playbymail/shintolin/internal/store"
	"github.com/playbymail/shintolin/internal/web"
)

const (
	// ErrPlayFailed is returned by play when a command of the script
	// failed. The result of that command says why.
	ErrPlayFailed = cerrs.Error("play: a command failed")
	// errPlay marks a command that is itself wrong: a field missing, or
	// a name nothing has.
	errPlay = cerrs.Error("bad command")
	// errExpect marks a command that ran and did not end as the script
	// said it would.
	errExpect = cerrs.Error("not as expected")
	// errStuck marks a command made of several actions that could not
	// go on.
	errStuck = cerrs.Error("stuck")
)

const (
	// defaultTimes is the most times an act with "until" tries when it
	// is not told, defaultForage the most actions of a forage or a hunt,
	// and maxTimes the most that any command may ask for.
	defaultTimes  = 100
	defaultForage = 500
	maxTimes      = 2000
)

// maxPaint is the most tiles one paint command may set.
const maxPaint = 100 * 100

// playResult is what play prints for one command, as one line of JSON.
type playResult struct {
	// Line is the line of the script the command was on, counted across
	// every file read.
	Line int    `json:"line"`
	Do   string `json:"do,omitempty"`
	// OK is false when the command could not be run; Error says why, and
	// nothing the command did is kept. A command the game refuses ("You
	// cannot build here.") is OK: the refusal is its outcome.
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
	// Outcome is what the game told the player, as text; HTML is the
	// same as the game made it. An action with no outcome did nothing:
	// the player could not act.
	Outcome string `json:"outcome,omitempty"`
	HTML    string `json:"html,omitempty"`
	// Redirect is the page an action sends the browser to, if any.
	Redirect string `json:"redirect,omitempty"`
	// Now is the time on the script's clock when the command ran.
	Now    time.Time   `json:"now,omitzero"`
	Player *playPlayer `json:"player,omitempty"`
	Scene  *playScene  `json:"scene,omitempty"`
	// Changed lists what an admin command did, a line for each player.
	Changed []string `json:"changed,omitempty"`
	// Tiles is how many tiles a paint command went over.
	Tiles int `json:"tiles,omitzero"`
	// Times is how many actions a command took, when it may take more
	// than one: an act with "times" or "until", a walk, a forage, a hunt.
	Times int `json:"times,omitzero"`
}

// playPlayer is the state of a player after a command.
type playPlayer struct {
	ID        int            `json:"id"`
	Name      string         `json:"name"`
	X         int            `json:"x"`
	Y         int            `json:"y"`
	Z         int            `json:"z"`
	HP        int            `json:"hp"`
	MaxHP     int            `json:"max_hp"`
	AP        float64        `json:"ap"`
	Hunger    int            `json:"hunger"`
	XP        map[string]int `json:"xp"`
	Weight    int            `json:"weight"`
	Inventory map[string]int `json:"inventory"`
	Skills    []string       `json:"skills"`
}

// playScene is what a player can see where they stand.
type playScene struct {
	Season      string `json:"season"`
	Region      string `json:"region"`
	Terrain     string `json:"terrain,omitempty"`
	TileHP      int    `json:"tile_hp"`
	Building    string `json:"building,omitempty"`
	BuildingHP  int    `json:"building_hp,omitzero"`
	Description string `json:"description"`
	// Actions are the actions the game screen would offer.
	Actions []string     `json:"actions"`
	Players []string     `json:"players"`
	Animals []playAnimal `json:"animals"`
	// Messages are what the player has seen and heard since they last
	// acted.
	Messages []string `json:"messages"`
}

// playAnimal is an animal on the player's tile.
type playAnimal struct {
	ID   int    `json:"id"`
	Kind string `json:"kind"`
	HP   int    `json:"hp"`
}

// playTarget names what an action is aimed at: one of a player by name, an
// animal by id, or the building on the tile at x, y.
type playTarget struct {
	User     string  `json:"user,omitempty"`
	Animal   int     `json:"animal,omitzero"`
	Building *[2]int `json:"building,omitempty"`
}

// The commands of a script. Each is one JSON object on a line of its own,
// and a member that its command does not have is an error.
type (
	playSignup struct {
		Do   string `json:"do"`
		Name string `json:"name"`
		// Password lets the player log in through the web as well.
		Password   string `json:"password,omitempty"`
		Settlement string `json:"settlement,omitempty"`
	}
	playAct struct {
		Do       string      `json:"do"`
		As       string      `json:"as"`
		Action   string      `json:"action"`
		Item     string      `json:"item,omitempty"`     // an item's key
		Building string      `json:"building,omitempty"` // a building's key
		Number   int         `json:"number,omitzero"`
		X        int         `json:"x,omitzero"`
		Y        int         `json:"y,omitzero"`
		Z        int         `json:"z,omitzero"`
		Text     string      `json:"text,omitempty"`
		Option   string      `json:"option,omitempty"`
		Target   *playTarget `json:"target,omitempty"`
		// Times repeats the action; 1 if left out. With Until it is
		// the most times to try, and the action stops as soon as its
		// outcome has the text of Until in it.
		Times int    `json:"times,omitzero"`
		Until string `json:"until,omitempty"`
		// Expect is text the last outcome must have in it, or the
		// command fails.
		Expect string `json:"expect,omitempty"`
	}
	playLook struct {
		Do string `json:"do"`
		As string `json:"as"`
		// Expect is text that the description or one of the messages
		// must have in it, or the command fails.
		Expect string `json:"expect,omitempty"`
	}
	// playWalk walks a player to a tile, a step at a time, by the way
	// that costs the least AP.
	playWalk struct {
		Do string `json:"do"`
		As string `json:"as"`
		X  int    `json:"x"`
		Y  int    `json:"y"`
	}
	// playForage searches until the player carries what is asked for,
	// going on to the nearest tile of the terrain it began on whenever
	// the one underfoot is searched out. It drops what it finds of an item
	// beyond the amount asked for, so that the player can still move.
	playForage struct {
		Do       string         `json:"do"`
		As       string         `json:"as"`
		UntilHas map[string]int `json:"until_has"` // item keys
		// Drop names the items to drop as soon as they are found, so
		// that what is not wanted does not weigh the player down.
		Drop  []string `json:"drop,omitempty"` // item keys
		Times int      `json:"times,omitzero"`
	}
	// playHunt walks to the nearest animal of a kind and attacks it
	// until it is dead, following it when it flees.
	playHunt struct {
		Do     string `json:"do"`
		As     string `json:"as"`
		Animal string `json:"animal"`         // an animal's key
		Item   string `json:"item,omitempty"` // the weapon's key; fists if left out
		Times  int    `json:"times,omitzero"`
	}
	playSkill struct {
		Do   string `json:"do"`
		As   string `json:"as"`
		Buy  string `json:"buy,omitempty"`  // a skill's key
		Sell string `json:"sell,omitempty"` // a skill's key
		// Expect is as for an act.
		Expect string `json:"expect,omitempty"`
	}
	playVote struct {
		Do        string `json:"do"`
		As        string `json:"as"`
		Candidate string `json:"candidate"`
		Expect    string `json:"expect,omitempty"`
	}
	// playSettlement changes one thing about a settlement, as its leader
	// does on the settlement page.
	playSettlement struct {
		Do   string `json:"do"`
		As   string `json:"as"`
		Name string `json:"name"` // the settlement's
		// Set is what to change: allow_new_users (to "1" or "0"),
		// description, image, motto, name, title or website.
		Set   string `json:"set"`
		Value string `json:"value"`
	}
	playTick struct {
		Do    string `json:"do"`
		Group string `json:"group"`
	}
	playAdmin struct {
		Do      string   `json:"do"`
		Task    string   `json:"task"`
		Players []string `json:"players"`
	}
	playPaint struct {
		Do      string `json:"do"`
		Terrain string `json:"terrain"` // a terrain's key
		Region  string `json:"region"`  // a region's key
		X       int    `json:"x"`
		Y       int    `json:"y"`
		W       int    `json:"w,omitzero"` // 1 if left out
		H       int    `json:"h,omitzero"` // 1 if left out
	}
	playWait struct {
		Do string `json:"do"`
		// For is how far to move the clock on, as time.ParseDuration
		// reads it: "1h", "36h", "90m".
		For string `json:"for,omitempty"`
		// Until is a season to move the clock on to the start of:
		// Spring, Summer, Autumn or Winter. In that season already,
		// the clock stays.
		Until string `json:"until,omitempty"`
	}
)

// player runs the commands of a script against one database.
type player struct {
	st   *store.Store
	data *data.Data
	rand *game.Rand
	// start is where the clock began, or zero for the real time; ahead
	// is how far wait commands have moved it on.
	start time.Time
	ahead time.Duration
}

// now is the time on the script's clock.
func (p *player) now() time.Time {
	start := p.start
	if start.IsZero() {
		start = time.Now()
	}
	return start.Add(p.ahead).UTC().Truncate(time.Second)
}

// playCommands maps the "do" of a command to the method that runs it.
var playCommands = map[string]func(p *player, ctx context.Context, raw []byte, res *playResult) error{
	"signup":     (*player).signup,
	"act":        (*player).act,
	"look":       (*player).look,
	"walk":       (*player).walk,
	"forage":     (*player).forage,
	"hunt":       (*player).hunt,
	"skill":      (*player).skill,
	"vote":       (*player).vote,
	"settlement": (*player).settlement,
	"tick":       (*player).tick,
	"admin":      (*player).admin,
	"paint":      (*player).paint,
	"wait":       (*player).wait,
}

// play runs a script of commands against the game, with no web server: it
// calls the same game.Turn the pages call, and prints one line of JSON for
// each command. It stops at the first command that fails.
//
// Ruby: none. The original could be driven only through its pages.
func play(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) (err error) {
	var (
		db        string
		seed      uint64
		start     string
		keepGoing bool
	)
	fs := flag.NewFlagSet("shintolin play", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: shintolin -env <environment> play [flags] [script ...]")
		fmt.Fprintln(stderr, "\nReads commands, one JSON object to a line, from the scripts or from the")
		fmt.Fprintln(stderr, "standard input, and prints one JSON object for each. A blank line and a line")
		fmt.Fprintln(stderr, "that starts with # are skipped.")
		fmt.Fprintln(stderr, "\ncommands:")
		fmt.Fprintln(stderr, `  {"do":"signup","name":"Ug"}                            also password, settlement`)
		fmt.Fprintln(stderr, `  {"do":"act","as":"Ug","action":"move","x":1}           also item, building, number, y, z, text, option, target`)
		fmt.Fprintln(stderr, `  {"do":"act","as":"Ug","action":"search","times":40,"until":"you find"}`)
		fmt.Fprintln(stderr, `  {"do":"look","as":"Ug"}`)
		fmt.Fprintln(stderr, `  {"do":"walk","as":"Ug","x":8,"y":14}`)
		fmt.Fprintln(stderr, `  {"do":"forage","as":"Ug","until_has":{"stick":20,"staff":5}}`)
		fmt.Fprintln(stderr, `  {"do":"hunt","as":"Ug","animal":"deer","item":"staff"}`)
		fmt.Fprintln(stderr, `  {"do":"skill","as":"Ug","buy":"construction"}          or sell`)
		fmt.Fprintln(stderr, `  {"do":"vote","as":"Og","candidate":"Ug"}`)
		fmt.Fprintln(stderr, `  {"do":"settlement","as":"Ug","name":"Dunmoor","set":"motto","value":"Onward"}`)
		fmt.Fprintln(stderr, `  {"do":"tick","group":"ap"}                             or hunger, day`)
		fmt.Fprintln(stderr, `  {"do":"admin","task":"grant-ap","players":["Ug"]}`)
		fmt.Fprintln(stderr, `  {"do":"paint","terrain":"forest","region":"Midlands","x":0,"y":0,"w":9,"h":9}`)
		fmt.Fprintln(stderr, `  {"do":"wait","for":"1h"}                               or "until":"Spring"`)
		fmt.Fprintln(stderr, `
act, look, skill and vote take "expect": text the outcome must have in it.`)
		fmt.Fprintln(stderr, "\nactions: "+strings.Join(game.Actions(), ", "))
		fmt.Fprintln(stderr, `targets: {"user":"Og"}, {"animal":12}, {"building":[9,13]}`)
		fmt.Fprintln(stderr, "\nflags:")
		fs.PrintDefaults()
	}
	dbFlag(fs, &db)
	fs.Uint64Var(&seed, "seed", 0, "seed of the random source; 0 for one that cannot be predicted")
	fs.StringVar(&start, "now", "", "time the script's clock starts at, such as 2026-06-01T12:00:00Z (default the real time)")
	fs.BoolVar(&keepGoing, "keep-going", false, "run the rest of the script after a command fails")
	if err := fs.Parse(args); err != nil {
		return err
	}

	p := &player{rand: game.NewRandomRand()}
	if seed != 0 {
		p.rand = game.NewRand(seed, seed)
	}
	if start != "" {
		if p.start, err = time.Parse(time.RFC3339, start); err != nil {
			return fmt.Errorf("play: -now: %w", err)
		}
	}
	if p.data, err = data.Load(); err != nil {
		return err
	}
	if p.st, err = store.Open(db); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, p.st.Close()) }()
	if err := p.st.InitSchema(ctx); err != nil {
		return err
	}

	inputs := []io.Reader{stdin}
	if fs.NArg() > 0 {
		inputs = nil
		for _, name := range fs.Args() {
			f, err := os.Open(name)
			if err != nil {
				return fmt.Errorf("play: %w", err)
			}
			defer f.Close()
			inputs = append(inputs, f)
		}
	}

	failed, line := false, 0
	for _, in := range inputs {
		lines := bufio.NewScanner(in)
		lines.Buffer(nil, 1<<20)
		for lines.Scan() {
			line++
			raw := strings.TrimSpace(lines.Text())
			if raw == "" || strings.HasPrefix(raw, "#") {
				continue
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			res := p.run(ctx, line, []byte(raw))
			out, err := json.Marshal(res, json.Deterministic(true))
			if err != nil {
				return err
			}
			if _, err := stdout.Write(append(out, '\n')); err != nil {
				return err
			}
			if !res.OK {
				failed = true
				if !keepGoing {
					return ErrPlayFailed
				}
			}
		}
		if err := lines.Err(); err != nil {
			return fmt.Errorf("play: %w", err)
		}
	}
	if failed {
		return ErrPlayFailed
	}
	return nil
}

// run runs one command and returns its result.
func (p *player) run(ctx context.Context, line int, raw []byte) *playResult {
	res := &playResult{Line: line, Now: p.now()}
	var head struct {
		Do string `json:"do"`
	}
	err := json.Unmarshal(raw, &head)
	if err == nil {
		res.Do = head.Do
		do, ok := playCommands[head.Do]
		if !ok {
			err = fmt.Errorf("%w: do %q: want one of %s", errPlay, head.Do,
				strings.Join(slices.Sorted(maps.Keys(playCommands)), ", "))
		} else {
			err = do(p, ctx, raw, res)
		}
	}
	if err != nil {
		// Nothing of a failed command is reported but the failure.
		return &playResult{Line: line, Do: res.Do, Now: res.Now, Error: err.Error()}
	}
	res.OK = true
	return res
}

// decode reads a command, refusing a member the command does not have.
func decode[T any](raw []byte) (*T, error) {
	cmd := new(T)
	if err := json.Unmarshal(raw, cmd, json.RejectUnknownMembers(true)); err != nil {
		return nil, fmt.Errorf("%w: %w", errPlay, err)
	}
	return cmd, nil
}

// asPlayer runs fn in one transaction as the named player, as a page does
// for a request, and reports the player's state afterwards.
func (p *player) asPlayer(ctx context.Context, name string, res *playResult, fn func(t *game.Turn, u *store.User) error) error {
	if name == "" {
		return fmt.Errorf(`%w: "as" names no player`, errPlay)
	}
	return p.st.Update(ctx, func(tx *store.Tx) error {
		u, err := tx.UserByName(name)
		if err != nil {
			return fmt.Errorf("player %q: %w", name, err)
		}
		t := &game.Turn{Tx: tx, Data: p.data, Now: res.Now, Rand: p.rand, Viewer: u}
		if err := fn(t, u); err != nil {
			return err
		}
		res.Redirect = t.Redirect
		res.Player, err = playerState(t, u.ID)
		return err
	})
}

// outcome records what the game told the player.
func (res *playResult) outcome(htm string, err error) error {
	res.HTML, res.Outcome = htm, plainText(htm)
	return err
}

func (p *player) signup(ctx context.Context, raw []byte, res *playResult) error {
	cmd, err := decode[playSignup](raw)
	if err != nil {
		return err
	}
	if !web.NameOK(cmd.Name) {
		return fmt.Errorf("%w: name %q: the game does not allow it", errPlay, cmd.Name)
	}
	// With no password the player cannot log in through the web: no
	// password has this for its hash.
	hash := "!"
	if cmd.Password != "" {
		if hash, err = web.HashPassword(cmd.Password); err != nil {
			return fmt.Errorf("%w: password: %w", errPlay, err)
		}
	}
	return p.st.Update(ctx, func(tx *store.Tx) error {
		if _, err := tx.UserByName(cmd.Name); err == nil {
			return fmt.Errorf("name %q: %w", cmd.Name, store.ErrNameTaken)
		} else if !errors.Is(err, store.ErrNotFound) {
			return err
		}
		n := game.NewPlayer{Name: cmd.Name, PasswordHash: hash}
		if cmd.Settlement != "" {
			s, err := tx.SettlementByName(cmd.Settlement)
			if err != nil {
				return fmt.Errorf("settlement %q: %w", cmd.Settlement, err)
			}
			// The game starts such a player in the wilds, without a
			// word; a script that asks for it has made a mistake.
			if !s.AllowNewUsers {
				return fmt.Errorf("%w: settlement %q is not open to new players", errStuck, s.Name)
			}
			n.SettlementID = s.ID
		}
		id, err := game.Signup(tx, p.data, p.rand, res.Now, n)
		if err != nil {
			return err
		}
		t := &game.Turn{Tx: tx, Data: p.data, Now: res.Now, Rand: p.rand}
		res.Player, err = playerState(t, id)
		return err
	})
}

func (p *player) act(ctx context.Context, raw []byte, res *playResult) error {
	cmd, err := decode[playAct](raw)
	if err != nil {
		return err
	}
	if err := checkTimes(cmd.Times); err != nil {
		return err
	}
	if !slices.Contains(game.Actions(), cmd.Action) {
		return fmt.Errorf("%w: action %q: want one of %s", errPlay, cmd.Action, strings.Join(game.Actions(), ", "))
	}
	in := game.Input{Number: cmd.Number, X: cmd.X, Y: cmd.Y, Z: cmd.Z, Text: cmd.Text, Option: cmd.Option}
	if cmd.Item != "" {
		item := p.data.Items.Key(cmd.Item)
		if item == nil {
			return fmt.Errorf("%w: item %q: no such key", errPlay, cmd.Item)
		}
		in.Item = item.ID
	}
	if cmd.Building != "" {
		b := p.data.Buildings.Key(cmd.Building)
		if b == nil {
			return fmt.Errorf("%w: building %q: no such key", errPlay, cmd.Building)
		}
		in.Building = b.ID
	}
	return p.asPlayer(ctx, cmd.As, res, func(t *game.Turn, u *store.User) error {
		if cmd.Target != nil {
			if in.Target, err = cmd.Target.resolve(t.Tx); err != nil {
				return err
			}
		}
		times := 1
		if cmd.Times != 0 || cmd.Until != "" {
			times = cmp.Or(cmd.Times, defaultTimes)
		}
		met := cmd.Until == ""
		for range times {
			if err := res.outcome(t.Act(u, cmd.Action, in)); err != nil {
				return err
			}
			res.Times++
			if cmd.Until != "" && strings.Contains(res.Outcome, cmd.Until) {
				met = true
				break
			}
			if res.Outcome == "" && cmd.Until != "" {
				break // the player can do no more
			}
			if u, err = t.Tx.UserByID(u.ID); err != nil {
				return err
			}
		}
		if !met {
			return fmt.Errorf("%w: after %d times the outcome is %q, without %q", errExpect, res.Times, res.Outcome, cmd.Until)
		}
		if cmd.Times == 0 && cmd.Until == "" {
			res.Times = 0 // one action, as asked: nothing to count
		}
		return res.expect(cmd.Expect)
	})
}

// expect fails a command whose outcome does not have the text in it.
func (res *playResult) expect(want string) error {
	if !strings.Contains(res.Outcome, want) {
		return fmt.Errorf("%w: the outcome is %q, without %q", errExpect, res.Outcome, want)
	}
	return nil
}

// checkTimes reads the "times" of a command.
func checkTimes(times int) error {
	if times < 0 || times > maxTimes {
		return fmt.Errorf("%w: times %d: want 1 to %d", errPlay, times, maxTimes)
	}
	return nil
}

// step moves a player one tile and returns them as they are then. A step
// that leaves them where they were is an error.
func step(t *game.Turn, u *store.User, dx, dy int) (*store.User, error) {
	outcome, err := t.Act(u, "move", game.Input{X: dx, Y: dy})
	if err != nil {
		return nil, err
	}
	moved, err := t.Tx.UserByID(u.ID)
	if err != nil {
		return nil, err
	}
	if moved.X == u.X && moved.Y == u.Y {
		return nil, fmt.Errorf("%w: %s cannot move from %d,%d: %q", errStuck, u.Name, u.X, u.Y, plainText(outcome))
	}
	return moved, nil
}

// sign is -1, 0 or 1 as n is negative, zero or positive.
func sign(n int) int { return cmp.Compare(n, 0) }

func (p *player) walk(ctx context.Context, raw []byte, res *playResult) error {
	cmd, err := decode[playWalk](raw)
	if err != nil {
		return err
	}
	return p.asPlayer(ctx, cmd.As, res, func(t *game.Turn, u *store.User) error {
		if u.Z != 0 {
			return fmt.Errorf("%w: %s is inside a building", errStuck, u.Name)
		}
		path, err := route(t, u, cmd.X, cmd.Y)
		if err != nil {
			return err
		}
		for _, d := range path {
			if u, err = step(t, u, d[0], d[1]); err != nil {
				return err
			}
			res.Times++
		}
		return nil
	})
}

// routeMargin is how far outside the rectangle between a player and where
// they are going a route may stray, to get round what is in the way.
const routeMargin = 15

// route finds the steps of the walk that costs a player the least AP, by
// the game's own prices: it goes round a cliff the player cannot climb and
// water they cannot swim.
func route(t *game.Turn, u *store.User, toX, toY int) ([][2]int, error) {
	type point struct{ x, y int }
	from, to := point{u.X, u.Y}, point{toX, toY}
	lo := point{min(from.x, to.x) - routeMargin, min(from.y, to.y) - routeMargin}
	hi := point{max(from.x, to.x) + routeMargin, max(from.y, to.y) + routeMargin}

	terrains := map[point]*data.Terrain{}
	terrain := func(p point) (*data.Terrain, error) {
		if tr, ok := terrains[p]; ok {
			return tr, nil
		}
		tile, err := t.Tx.Tile(p.x, p.y)
		if err != nil {
			return nil, err
		}
		terrains[p] = t.Terrain(tile)
		return terrains[p], nil
	}

	// Dijkstra's algorithm, with the nearest unsettled point found by
	// looking at them all: the maps are small.
	cost := map[point]float64{from: 0}
	came := map[point]point{}
	done := map[point]bool{}
	for {
		at, found := point{}, false
		for p, c := range cost {
			if !done[p] && (!found || c < cost[at] || (c == cost[at] && (p.x < at.x || (p.x == at.x && p.y < at.y)))) {
				at, found = p, true
			}
		}
		if !found {
			return nil, fmt.Errorf("%w: %s has no way from %d,%d to %d,%d", errStuck, u.Name, from.x, from.y, to.x, to.y)
		}
		if at == to {
			break
		}
		done[at] = true
		here, err := terrain(at)
		if err != nil {
			return nil, err
		}
		for _, d := range compass {
			next := point{at.x + d[0], at.y + d[1]}
			if done[next] || next.x < lo.x || next.x > hi.x || next.y < lo.y || next.y > hi.y {
				continue
			}
			there, err := terrain(next)
			if err != nil {
				return nil, err
			}
			ap, ok, err := t.APCost(there, here, u.ID)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
			if c, seen := cost[next]; !seen || cost[at]+ap < c {
				cost[next], came[next] = cost[at]+ap, at
			}
		}
	}
	var steps [][2]int
	for p := to; p != from; p = came[p] {
		steps = append(steps, [2]int{p.x - came[p].x, p.y - came[p].y})
	}
	slices.Reverse(steps)
	return steps, nil
}

func (p *player) forage(ctx context.Context, raw []byte, res *playResult) error {
	cmd, err := decode[playForage](raw)
	if err != nil {
		return err
	}
	if err := checkTimes(cmd.Times); err != nil {
		return err
	}
	want := map[int]int{}
	for key, n := range cmd.UntilHas {
		item := p.data.Items.Key(key)
		if item == nil {
			return fmt.Errorf("%w: item %q: no such key", errPlay, key)
		}
		want[item.ID] = n
	}
	if len(want) == 0 {
		return fmt.Errorf(`%w: forage: "until_has" names no item`, errPlay)
	}
	var unwanted []*data.Item
	for _, key := range cmd.Drop {
		item := p.data.Items.Key(key)
		if item == nil {
			return fmt.Errorf("%w: item %q: no such key", errPlay, key)
		}
		unwanted = append(unwanted, item)
	}
	return p.asPlayer(ctx, cmd.As, res, func(t *game.Turn, u *store.User) error {
		ground := 0 // the terrain it began on, and keeps to
		for range cmp.Or(cmd.Times, defaultForage) {
			short := false
			for id, n := range want {
				have, err := t.Tx.InventoryAmount(u.ID, id)
				if err != nil {
					return err
				}
				short = short || have < n
			}
			if !short {
				return nil
			}
			tile, err := t.Tx.Tile(u.X, u.Y)
			if err != nil {
				return err
			}
			if ground == 0 {
				ground = tile.Terrain
			}
			if tile.HP > 0 && tile.Terrain == ground {
				if err := res.outcome(t.Act(u, "search", game.Input{})); err != nil {
					return err
				}
				if res.Outcome == "" {
					return fmt.Errorf("%w: %s cannot search: %.1f AP, %d hp", errStuck, u.Name, float64(u.APTenths)/10, u.HP)
				}
				// Drop what is not wanted, and what is more than
				// was asked for.
				spare := maps.Clone(want)
				for _, item := range unwanted {
					spare[item.ID] = 0
				}
				for _, id := range slices.Sorted(maps.Keys(spare)) {
					if have, err := t.Tx.InventoryAmount(u.ID, id); err != nil {
						return err
					} else if have > spare[id] {
						if _, err := t.Act(u, "drop", game.Input{Item: id, Number: have - spare[id]}); err != nil {
							return err
						}
					}
				}
			} else {
				// Searched out: on to the next tile of this terrain.
				tile.Terrain = ground
				dx, dy, err := freshNeighbour(t, tile)
				if err != nil {
					return err
				}
				if u, err = step(t, u, dx, dy); err != nil {
					return err
				}
			}
			res.Times++
			if u, err = t.Tx.UserByID(u.ID); err != nil {
				return err
			}
		}
		return fmt.Errorf("%w: after %d actions %s does not carry it all", errExpect, res.Times, u.Name)
	})
}

// compass is the order in which neighbouring tiles are tried.
var compass = [...][2]int{{0, -1}, {1, -1}, {1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}}

// forageReach is how far a forage looks for a tile with something left.
const forageReach = 12

// freshNeighbour finds the nearest tile that has the terrain of the given
// one and something left to find, and returns the step towards it.
func freshNeighbour(t *game.Turn, tile store.Tile) (dx, dy int, err error) {
	for r := 1; r <= forageReach; r++ {
		for y := tile.Y - r; y <= tile.Y+r; y++ {
			for x := tile.X - r; x <= tile.X+r; x++ {
				if max(abs(x-tile.X), abs(y-tile.Y)) != r {
					continue // inside the ring: looked at already
				}
				next, err := t.Tx.Tile(x, y)
				if err != nil {
					return 0, 0, err
				}
				if next.Exists && next.Terrain == tile.Terrain && next.HP > 0 {
					return sign(x - tile.X), sign(y - tile.Y), nil
				}
			}
		}
	}
	return 0, 0, fmt.Errorf("%w: nothing left to search within %d tiles of %d,%d", errStuck, forageReach, tile.X, tile.Y)
}

func (p *player) hunt(ctx context.Context, raw []byte, res *playResult) error {
	cmd, err := decode[playHunt](raw)
	if err != nil {
		return err
	}
	if err := checkTimes(cmd.Times); err != nil {
		return err
	}
	kind := p.data.Animals.Key(cmd.Animal)
	if kind == nil {
		return fmt.Errorf("%w: animal %q: no such key", errPlay, cmd.Animal)
	}
	weapon := p.data.Items.Key(cmp.Or(cmd.Item, "fist"))
	if weapon == nil {
		return fmt.Errorf("%w: item %q: no such key", errPlay, cmd.Item)
	}
	in := game.Input{Item: weapon.ID}
	return p.asPlayer(ctx, cmd.As, res, func(t *game.Turn, u *store.User) error {
		// The nearest of the kind; among equals, the first made.
		all, err := t.Tx.AllAnimals()
		if err != nil {
			return err
		}
		away := func(a store.Animal) int { return max(abs(a.X-u.X), abs(a.Y-u.Y)) }
		prey, found := store.Animal{}, false
		for _, a := range all {
			if a.TypeID == kind.ID && (!found || away(a) < away(prey) || (away(a) == away(prey) && a.ID < prey.ID)) {
				prey, found = a, true
			}
		}
		if !found {
			return fmt.Errorf("%w: there is no %s to hunt", errStuck, kind.Key)
		}
		in.Target = game.Target{Kind: game.TargetAnimal, ID: prey.ID}
		for range cmp.Or(cmd.Times, defaultForage) {
			if prey, err = t.Tx.AnimalByID(prey.ID); err != nil {
				return fmt.Errorf("the %s: %w", kind.Key, err)
			}
			if prey.X != u.X || prey.Y != u.Y {
				// By the way a walk would take: round the hill or the
				// lake that lies between. The animal stays where it is
				// until it is hit.
				path, err := route(t, u, prey.X, prey.Y)
				if err != nil {
					return err
				}
				for _, d := range path {
					if u, err = step(t, u, d[0], d[1]); err != nil {
						return err
					}
					res.Times++
				}
				continue
			}
			if err := res.outcome(t.Act(u, "attack", in)); err != nil {
				return err
			}
			res.Times++
			switch {
			case res.Outcome == "":
				return fmt.Errorf("%w: %s cannot attack: %.1f AP, %d hp", errStuck, u.Name, float64(u.APTenths)/10, u.HP)
			case strings.Contains(res.Outcome, "killing it"):
				return nil
			case strings.HasPrefix(res.Outcome, "You don't have"):
				// The last of the weapons broke.
				return fmt.Errorf("%w: %s", errStuck, res.Outcome)
			}
			if u, err = t.Tx.UserByID(u.ID); err != nil {
				return err
			}
		}
		return fmt.Errorf("%w: after %d actions the %s lives", errExpect, res.Times, kind.Key)
	})
}

// abs is the size of n.
func abs(n int) int { return max(n, -n) }

// resolve turns the target of a command into the game's.
func (pt *playTarget) resolve(tx *store.Tx) (game.Target, error) {
	set := 0
	for _, is := range []bool{pt.User != "", pt.Animal != 0, pt.Building != nil} {
		if is {
			set++
		}
	}
	switch {
	case set != 1:
		return game.Target{}, fmt.Errorf("%w: target: want one of user, animal and building", errPlay)
	case pt.User != "":
		u, err := tx.UserByName(pt.User)
		if err != nil {
			return game.Target{}, fmt.Errorf("target %q: %w", pt.User, err)
		}
		return game.Target{Kind: game.TargetUser, ID: u.ID}, nil
	case pt.Animal != 0:
		return game.Target{Kind: game.TargetAnimal, ID: pt.Animal}, nil
	default:
		return game.Target{Kind: game.TargetBuilding, X: pt.Building[0], Y: pt.Building[1]}, nil
	}
}

func (p *player) look(ctx context.Context, raw []byte, res *playResult) error {
	cmd, err := decode[playLook](raw)
	if err != nil {
		return err
	}
	if cmd.As == "" {
		return fmt.Errorf(`%w: "as" names no player`, errPlay)
	}
	return p.st.View(ctx, func(tx *store.Tx) error {
		u, err := tx.UserByName(cmd.As)
		if err != nil {
			return fmt.Errorf("player %q: %w", cmd.As, err)
		}
		t := &game.Turn{Tx: tx, Data: p.data, Now: res.Now, Rand: p.rand, Viewer: u}
		if res.Player, err = playerState(t, u.ID); err != nil {
			return err
		}
		if res.Scene, err = sceneState(t, u); err != nil {
			return err
		}
		seen := append([]string{res.Scene.Description}, res.Scene.Messages...)
		if !slices.ContainsFunc(seen, func(s string) bool { return strings.Contains(s, cmd.Expect) }) {
			return fmt.Errorf("%w: nothing %s sees has %q in it: %q", errExpect, u.Name, cmd.Expect, seen)
		}
		return nil
	})
}

func (p *player) skill(ctx context.Context, raw []byte, res *playResult) error {
	cmd, err := decode[playSkill](raw)
	if err != nil {
		return err
	}
	if (cmd.Buy == "") == (cmd.Sell == "") {
		return fmt.Errorf("%w: skill: want one of buy and sell", errPlay)
	}
	skill := p.data.Skills.Key(cmd.Buy + cmd.Sell)
	if skill == nil {
		return fmt.Errorf("%w: skill %q: no such key", errPlay, cmd.Buy+cmd.Sell)
	}
	return p.asPlayer(ctx, cmd.As, res, func(t *game.Turn, u *store.User) error {
		if cmd.Buy != "" {
			err = res.outcome(t.BuySkill(u.ID, skill))
		} else {
			err = res.outcome(t.SellSkill(u.ID, skill))
		}
		if err != nil {
			return err
		}
		return res.expect(cmd.Expect)
	})
}

func (p *player) vote(ctx context.Context, raw []byte, res *playResult) error {
	cmd, err := decode[playVote](raw)
	if err != nil {
		return err
	}
	return p.asPlayer(ctx, cmd.As, res, func(t *game.Turn, u *store.User) error {
		candidate, err := t.Tx.UserByName(cmd.Candidate)
		if err != nil {
			return fmt.Errorf("candidate %q: %w", cmd.Candidate, err)
		}
		if err := res.outcome(t.Vote(u, candidate.ID)); err != nil {
			return err
		}
		return res.expect(cmd.Expect)
	})
}

// settlementEdits are the things a leader may change.
var settlementEdits = []string{
	game.EditAllowNewUsers, game.EditDescription, game.EditImage, game.EditMotto,
	game.EditName, game.EditTitle, game.EditWebsite,
}

func (p *player) settlement(ctx context.Context, raw []byte, res *playResult) error {
	cmd, err := decode[playSettlement](raw)
	if err != nil {
		return err
	}
	if !slices.Contains(settlementEdits, cmd.Set) {
		return fmt.Errorf("%w: set %q: want one of %s", errPlay, cmd.Set, strings.Join(settlementEdits, ", "))
	}
	return p.asPlayer(ctx, cmd.As, res, func(t *game.Turn, u *store.User) error {
		s, err := t.Tx.SettlementByName(cmd.Name)
		if err != nil {
			return fmt.Errorf("settlement %q: %w", cmd.Name, err)
		}
		// The game does nothing, and says nothing, for anyone else.
		if s.LeaderID != u.ID {
			return fmt.Errorf("%w: %s is not the leader of %s", errStuck, u.Name, s.Name)
		}
		return res.outcome(t.EditSettlement(u, s, cmd.Set, cmd.Value))
	})
}

func (p *player) tick(ctx context.Context, raw []byte, res *playResult) error {
	cmd, err := decode[playTick](raw)
	if err != nil {
		return err
	}
	group := game.TickGroup(cmd.Group)
	if !slices.Contains(game.TickGroups, group) {
		return fmt.Errorf("%w: tick %q: %w", errPlay, cmd.Group, game.ErrUnknownTickGroup)
	}
	sched := &game.Scheduler{
		Store: p.st, Data: p.data, Rand: p.rand,
		Now:    func() time.Time { return res.Now },
		Logger: slog.New(slog.DiscardHandler),
	}
	return sched.RunGroup(ctx, group)
}

func (p *player) admin(ctx context.Context, raw []byte, res *playResult) error {
	cmd, err := decode[playAdmin](raw)
	if err != nil {
		return err
	}
	task := adminTasks[cmd.Task]
	switch {
	case task == nil:
		return fmt.Errorf("%w: admin %q: %w", errPlay, cmd.Task, ErrUnknownAdminTask)
	case len(cmd.Players) == 0:
		return fmt.Errorf("%w: admin %s: %w", errPlay, cmd.Task, ErrNoPlayers)
	}
	return p.st.Update(ctx, func(tx *store.Tx) error {
		for _, name := range cmd.Players {
			u, err := tx.UserByName(name)
			if err != nil {
				return fmt.Errorf("player %q: %w", name, err)
			}
			did, err := task(tx, u)
			if err != nil {
				return err
			}
			res.Changed = append(res.Changed, u.Name+" "+did)
		}
		return nil
	})
}

func (p *player) paint(ctx context.Context, raw []byte, res *playResult) error {
	cmd, err := decode[playPaint](raw)
	if err != nil {
		return err
	}
	terrain, region := p.data.Terrains.Key(cmd.Terrain), p.data.Regions.Key(cmd.Region)
	w, h := max(cmd.W, 1), max(cmd.H, 1)
	switch {
	case terrain == nil:
		return fmt.Errorf("%w: terrain %q: no such key", errPlay, cmd.Terrain)
	case region == nil:
		return fmt.Errorf("%w: region %q: no such key", errPlay, cmd.Region)
	case cmd.W < 0 || cmd.H < 0 || w > maxPaint || h > maxPaint || w*h > maxPaint:
		return fmt.Errorf("%w: paint: %d by %d tiles: want 1 to %d tiles", errPlay, cmd.W, cmd.H, maxPaint)
	}
	return p.st.Update(ctx, func(tx *store.Tx) error {
		t := &game.Turn{Tx: tx, Data: p.data, Now: res.Now, Rand: p.rand}
		for y := cmd.Y; y < cmd.Y+h; y++ {
			for x := cmd.X; x < cmd.X+w; x++ {
				if err := t.EditTile(x, y, terrain.ID, region.ID); err != nil {
					return err
				}
			}
		}
		res.Tiles = w * h
		return nil
	})
}

func (p *player) wait(_ context.Context, raw []byte, res *playResult) error {
	cmd, err := decode[playWait](raw)
	if err != nil {
		return err
	}
	switch {
	case (cmd.For == "") == (cmd.Until == ""):
		return fmt.Errorf("%w: wait: want one of for and until", errPlay)
	case cmd.Until != "":
		if !slices.Contains(data.Seasons[:], data.Season(cmd.Until)) {
			return fmt.Errorf("%w: wait until %q: want a season: %v", errPlay, cmd.Until, data.Seasons)
		}
		// A season starts on a multiple of its length since the epoch.
		for now := p.now(); game.Season(now) != data.Season(cmd.Until); now = p.now() {
			p.ahead += game.SeasonLength - time.Duration(now.Unix())*time.Second%game.SeasonLength
		}
	default:
		d, err := time.ParseDuration(cmd.For)
		if err != nil || d < 0 {
			return fmt.Errorf(`%w: wait for %q: want a duration such as "1h"`, errPlay, cmd.For)
		}
		p.ahead += d
	}
	res.Now = p.now()
	return nil
}

// playerState reads the state of a player.
func playerState(t *game.Turn, id int) (*playPlayer, error) {
	u, err := t.Tx.UserByID(id)
	if err != nil {
		return nil, err
	}
	ps := &playPlayer{
		ID: u.ID, Name: u.Name, X: u.X, Y: u.Y, Z: u.Z,
		HP: u.HP, MaxHP: u.MaxHP, AP: float64(u.APTenths) / 10, Hunger: u.Hunger,
		XP:        map[string]int{"craft": u.CraftXP, "warrior": u.WarriorXP, "herbal": u.HerbalXP, "wander": u.WanderXP},
		Inventory: map[string]int{},
		Skills:    []string{},
	}
	if ps.Weight, err = t.Weight(u.ID); err != nil {
		return nil, err
	}
	inv, err := t.Tx.Inventory(u.ID)
	if err != nil {
		return nil, err
	}
	for _, held := range inv {
		if item := t.Data.Items.ID(held.ItemID); item != nil && held.Amount != 0 {
			ps.Inventory[item.Key] = held.Amount
		}
	}
	skills, err := t.Tx.SkillIDs(u.ID)
	if err != nil {
		return nil, err
	}
	for _, id := range skills {
		if skill := t.Data.Skills.ID(id); skill != nil {
			ps.Skills = append(ps.Skills, skill.Key)
		}
	}
	slices.Sort(ps.Skills)
	return ps, nil
}

// sceneState reads what a player can see where they stand.
func sceneState(t *game.Turn, u *store.User) (*playScene, error) {
	tile, err := t.Tx.Tile(u.X, u.Y)
	if err != nil {
		return nil, err
	}
	sc := &playScene{
		Season: string(t.Season()), Region: t.RegionName(tile), TileHP: tile.HP,
		Actions: t.UserActions(u, tile),
		Players: []string{}, Animals: []playAnimal{}, Messages: []string{},
	}
	if sc.Actions == nil {
		sc.Actions = []string{}
	}
	if terrain := t.Terrain(tile); terrain != nil {
		sc.Terrain = terrain.Key
	}
	if b := t.Building(tile); b != nil {
		sc.Building, sc.BuildingHP = b.Key, tile.BuildingHP
	}
	desc, err := t.DescribeLocation(u)
	if err != nil {
		return nil, err
	}
	sc.Description = plainText(desc)

	others, err := t.Tx.UsersAt(u.X, u.Y, u.Z)
	if err != nil {
		return nil, err
	}
	for _, other := range others {
		if other.ID != u.ID {
			sc.Players = append(sc.Players, other.Name)
		}
	}
	// Animals are seen only from outside, as in DescribeLocation.
	if u.Z == 0 {
		animals, err := t.Tx.AnimalsAt(u.X, u.Y)
		if err != nil {
			return nil, err
		}
		for _, a := range animals {
			kind := ""
			if row := t.Data.Animals.ID(a.TypeID); row != nil {
				kind = row.Key
			}
			sc.Animals = append(sc.Animals, playAnimal{ID: a.ID, Kind: kind, HP: a.HP})
		}
	}
	msgs, err := t.Tx.MessagesFor(u.X, u.Y, u.Z, u.ID, u.LastAction)
	if err != nil {
		return nil, err
	}
	for _, m := range msgs {
		desc, err := t.DescribeMessage(m)
		if err != nil {
			return nil, err
		}
		if desc != "" {
			sc.Messages = append(sc.Messages, plainText(desc))
		}
	}
	return sc, nil
}

var (
	// htmlBreak matches the tags that part one piece of text from the
	// next; htmlTag matches every tag.
	htmlBreak = regexp.MustCompile(`(?i)</?(br|p|div|li|ul|ol|tr|td|th|table|h[1-6]|hr)\b[^>]*>`)
	htmlTag   = regexp.MustCompile(`<[^>]*>`)
	spaces    = regexp.MustCompile(`\s+`)
)

// plainText returns HTML the game made as text: no tags, the entities
// read, and each run of space made one.
func plainText(htm string) string {
	text := htmlTag.ReplaceAllString(htmlBreak.ReplaceAllString(htm, " "), "")
	text = html.UnescapeString(text)
	return strings.TrimSpace(spaces.ReplaceAllString(text, " "))
}
