# Porting Shintolin from Ruby + CGI to Go

A plan for replacing the Ruby 1.8 CGI scripts with one Go binary that serves the game, runs the periodic ticks, and owns the database.

The port is done. The Ruby was deleted at cutover (phase 8, version 0.22.1); the files this plan names are at the tag `ruby-original`, and `git show ruby-original:<file>` prints one.

## 1. Where we start

| Piece            | Files                                    | Size                                   | Notes |
|------------------|------------------------------------------|----------------------------------------|-------|
| Game rules       | `functions.rb`                           | 3,021 lines, ~140 functions, 5 classes | Actions, ticks, text description, auth |
| HTML helpers     | `functions-html.rb`                      | 559 lines, 23 functions                | HTML built by string concatenation |
| DB helpers       | `functions-mysql.rb`, `mysql-connect.rb` | 360 lines                              | Hash-to-SQL builder over a global `$mysql` |
| Static game data | `data.rb`                                | 2,111 lines                            | One literal `$Data` hash: 14 animals, 17 buildings, 48 items, 28 regions, 37 skills, 34 terrains, 3 weapon classes |
| Pages            | 15 `*.cgi` + `game_display.rb`           | ~1,500 lines                           | One script per URL |
| Ticks            | `crons-*.rb`, `cronjobs`                 | 3 scripts                              | Hourly, every 8 hours, daily |
| Schema           | `dbtemplate.sql`                         | 11 tables, MyISAM                      | No transactions, no foreign keys |
| Tests            | `test.rb`                                | 242 lines                              | Run against a live database with hard-coded IDs (users 1 and 47, settlement 22) |
| Static           | `shintolin.css`, `images/`, `faq.html`   |                                        | Served as-is |

Not ported: `importdb.rb` (one-off migration from the PHP version), `doc/` (generated RDoc), `index.html` (redirect stub), `.htaccess`, and the notes files `ideas`, `suggestions`, `techtree`, `data_guide` (kept as documentation).

The original cannot easily be run for comparison: it needs Ruby 1.8 (`parsedate`, `Array#nitems`, 1.8 `Array#to_s`) and the old `mysql` gem.
The port is therefore a careful read-and-translate, not a black-box diff.
See section 8 for how correctness is checked.

## 2. Target

- One binary, `shintolin`, standard library `net/http` and `html/template`.
  No web framework.
- Subcommands: `serve`, `initdb`, `tick <ap|hunger|day>`, `admin <...>`.
- Ticks run inside the server on a wall-clock schedule; no system cron.
- Static data, templates, CSS and images embedded with `embed`, so deployment is one file plus one database.
- URLs keep their current names (`/game.cgi`, `/profile.cgi?id=7`, ...) so every link and form in the HTML carries over unchanged.
  Cleaner paths can be added as aliases afterwards.
- Go 1.27 is installed locally; use `http.ServeMux` method-and-path patterns.

### Layout

```
cmd/shintolin/main.go     flags, subcommands
internal/data/            typed static data, embedded data.json, validation
internal/store/           SQL: one file per table, all queries parameterised
internal/game/            rules: actions, ticks, descriptions (no HTTP, no SQL strings)
internal/web/             handlers, sessions, templates, static files
internal/web/templates/   *.html
internal/web/static/      shintolin.css, images/, faq.html
```

`game` depends on `data` and `store`; `web` depends on `game`.
Nothing in `game` imports `net/http`, which is what makes the rules testable.

## 3. Decisions to confirm

Each has a recommended default; the plan below assumes the defaults.

1. **Database: SQLite (recommended) or MySQL.**
   *Taken in phase 2: SQLite, through `zombiezen.com/go/sqlite`.*
   SQLite via the pure-Go `modernc.org/sqlite` and `ZombieZen` combo keeps the "one binary" goal and removes the setup the README complains about.
   Staying on MySQL (`github.com/go-sql-driver/mysql`) is right only if there is a live MySQL database that must stay in place.
   The store layer hides the choice either way, and no SQL time functions are used (see 5.3), so switching later is cheap.
2. **Existing player data.**
   *Phase 2 built no import tool: there is no dump to import. Still open if one turns up.*
   `.gitignore` excludes `*sql`, so the repository holds only the empty template.
   If a real dump exists, add a one-time `shintolin import-mysql` step to phase 2; otherwise start from an empty world and a map built with the editor.
3. **Existing passwords.**
   *Taken in phase 3 as recommended, so an import needs no password step.*
   Stored as unsalted MD5.
   Recommended: bcrypt using MinCost for new passwords, and rehash an MD5 account on its next successful login.
   Only relevant if decision 2 imports users.
4. **Quirks: preserve or fix.**
   Section 7 lists behaviour that looks accidental.
   Default: fix crashes and security holes, preserve anything that affects game balance and record it.
5. **Outbound links.**
   *Taken in phase 3: `SHINTOLIN_FORUM_URL`, `SHINTOLIN_WIKI_URL`, `SHINTOLIN_SOURCE_URL` and `SHINTOLIN_DONATE_URL`, all empty by default.*
   *The PayPal form was the original author's own button, so the donate link is a plain link; the "Creator" link went to a page that is not in the repository and is dropped.*
   The donate button, forum and wiki links in the templates point at 2010-era services.
   Default: keep the markup, move the URLs into config, drop any that are empty.

## 4. Mapping

### 4.1 Pages

| Old                            | Handler                                       | Auth                                   | Notes |
|--------------------------------|-----------------------------------------------|----------------------------------------|-------|
| `index.cgi`                    | `GET /`, `GET /index.cgi`                     | none                                   | Counts, login and signup forms, `msg` banner |
| `signup.cgi`                   | `POST /signup.cgi`                            | none                                   | Validation, starting position, 9 noobcakes |
| `game.cgi` + `game_display.rb` | `GET/POST /game.cgi`                          | player                                 | Login target, action dispatcher, main view |
| `chat.cgi`                     | `GET/POST /chat.cgi`                          | player                                 | Last 100 chat messages |
| `skills.cgi`                   | `GET/POST /skills.cgi`                        | player                                 | Buy and sell skills |
| `map.cgi`                      | `GET /map.cgi`                                | player                                 | 9x9 map; occupants need `tracking` |
| `settle.cgi`                   | `GET /settle.cgi`                             | player                                 | Form posts to `game.cgi` |
| `profile.cgi`                  | `GET/POST /profile.cgi`                       | view: none; edit: owner                | |
| `settlement.cgi`               | `GET/POST /settlement.cgi`                    | view: none; edit: leader; vote: member | |
| `rankings.cgi`                 | `GET /rankings.cgi`                           | none                                   | `metric` chosen from a fixed list |
| `world.cgi`                    | `GET /world.cgi`                              | none                                   | 11x11 overview, 10-tile blocks |
| `edit-map.cgi`                 | `GET/POST /edit-map.cgi`                      | **admin**                              | Currently open to anyone |
| `terrain.cgi`                  | `GET /terrain.cgi`                            | **admin**                              | Terrain id listing for the editor |
| `markov.cgi`                   | `GET /markov.cgi`                             | player                                 | Toy; ported, chat messages only |
| `admin.cgi`, `mondo.cgi`       | `shintolin admin grant-ap`, `admin set-donor` | CLI                                    | Were open URLs with hard-coded IDs; players are named on the command line |
| `*.php` rewrite                | redirect to `/`                               |                                        | From `.htaccess` |

`game.cgi` dispatches on the `action` form value, which is the lower-cased button label (`add fuel`, `chop tree`, `join settlement`, ...).
Keep those 25 strings as the keys of a `map[string]actionFunc`.
Targets arrive as `<id>:animal`, `<id>:user`, or `<x>,<y>:building`; parse them into a small `Target` interface implemented by `*User`, `*Animal`, `*Building`.

### 4.2 Code

| Ruby | Go |
|---|---|
| `$Data`, `db_table`, `db_row`, `db_field`, `all_where`, `row_where`, `id_to_key`                                                                                                                                                                                                    | `data` package: typed structs, lookup by key and by id |
| `User`, `Animal`, `Building`, `Tile`, `Settlement` (lazy, self-loading)                                                                                                                                                                                                             | Plain structs loaded by `store`; reloaded explicitly after writes |
| `mysql_row/select/insert/update/delete/where`                                                                                                                                                                                                                                       | Named `store` methods (`UserByID`, `TilesInRect`, ...); no generic builder |
| `mysql_bounded_update`, `mysql_change_ap/inv/stat/stockpile`, `mysql_give_xp`                                                                                                                                                                                                       | `store` methods doing the clamp in one SQL statement inside the request transaction |
| `mysql_get_messages`, `mysql_put_message`                                                                                                                                                                                                                                           | `store/messages.go` |
| Actions: `attack`, `build`, `craft`, `search`, `move`, `say`, `give`, `take`, `drop`, `use`, `heal`, `revive`, `feed`, `sow`, `water`, `harvest`, `dig`, `fill`, `quarry`, `chop_tree`, `add_fuel`, `repair`, `settle`, `join`, `leave`, `write`, `vote`, `buy_skill`, `sell_skill` | `game/actions_*.go`, one function each, returning the outcome message |
| Predicates and costs: `can_*?`, `ap_cost`, `ap_recovery`, `altitude_mod`, `item_stat`, `item_building_bonus`, `weight`, `skill_cost`, `has_skill?`, `same_location?`, `valid_location?`                                                                                             | `game/rules.go` |
| `tick_*` (12)                                                                                                                                                                                                                                                                       | `game/ticks.go` |
| `describe_*`, `insert_names`, `you_or_him`, `a_an`, `is_are`, `describe_number`, `offset_to_dir`, `dir_to_offset`, `upcase_first`                                                                                                                                                   | `game/describe.go` |
| `season`, `month`, `minutes_to_hour`, `Time#ago`, `Float#to_t`                                                                                                                                                                                                                      | `game/clock.go`, driven by an injected clock |
| `rand`, `random_select`, `rand_to_i`, `Math.binomial`, `random_dir`                                                                                                                                                                                                                 | `game/random.go`, driven by an injected `*rand.Rand` |
| `get_validated_id`, `validate_user`, `encrypt`, `logout`, `ip_hit`                                                                                                                                                                                                                  | `web/auth.go`, `web/ratelimit.go` |
| `html_*` (23)                                                                                                                                                                                                                                                                       | Templates plus view-model builders in `web/views.go` |

## 5. Design notes

### 5.1 Static data

`data.rb` is a pure literal and loads in the system Ruby 2.6, so convert it
mechanically rather than retyping 2,100 lines:

```sh
ruby internal/data/convert.rb > internal/data/data.json
```

That has been done.
`data.json` is the source of truth and `data.rb` is retired; edit the JSON, do not regenerate it.
`convert.rb` was kept until cutover as the record of how the JSON was derived, and its header lists every rewrite it made; it is at the tag `ruby-original`.
Decode into typed structs with unknown fields disallowed, so a misspelt key fails at startup instead of being silently ignored.

Fields that hold more than one shape need small custom types:

| Field                                               | Shapes                                                                                                         | Go type |
|-----------------------------------------------------|----------------------------------------------------------------------------------------------------------------|---------|
| item `accuracy`, `effect`; terrain `ap`             | number, or `{skill: number, default: number}`                                                                  | `BySkill` |
| terrain `image`                                     | string, or `{season: string, default: string}`                                                                 | `BySeason[string]` |
| terrain `transition_odds`                           | integer, or `{season: int, default: int}`                                                                      | `BySeason[int]` |
| item `Autumn`, `Winter`; terrain `Spring`..`Winter` | per-season keys on the row                                                                                     | fold into a `map[Season]T` |
| skill `prereq`                                      | `nil` or key                                                                                                   | `string`, empty for none |
| terrain `search`                                    | key is an item, or a literal message to show instead of a find (used by `wilderness` and `sand_beach`)         | list of `{item, message, odds}` entries |
| item `use`                                          | a kind (`weapon`, `food`, `heal`, `revive`), or a literal message shown on use (`bark`, `raw_meat`, `ocarina`) | separate `use` and `use_msg` fields |

JSON turns Ruby symbols and strings into the same thing, so the two rows above cannot be told apart after a plain dump.
The conversion script splits them while it still has the Ruby types.
Keys ending in `?` (`build_small?`) lose the `?` in the JSON.
A terrain's fallback description (`:description`) stays a field of its own, next to the folded `descriptions`.

At startup, validate every cross-reference: materials, tools, loot, search items, prerequisites, habitats, transitions, region animals, craft buildings.
Build both key and numeric-id indexes, since the database stores ids and the data refers to keys.
`internal/data/validate.go` does this, and also checks the enumerated values (item uses, XP kinds, actions, sizes) and the ids that the Ruby hard-codes (`pinned`).
When a later phase ports a rule that reads a literal id, use the key and add the pair to `pinned`.

Treat the loaded data as read-only.
`item_stat` currently calls `delete_if` on a hash inside `$Data`, which is harmless when every request is a fresh process and would corrupt weapon stats permanently in a long-lived server.
Copy before filtering.

### 5.2 Requests, globals and concurrency

The CGI model gave each request a private process and a fresh view of the database.
The code leans on that through globals (`$user`, `$target`, `$params`, `$ip_hits`, `$cookie`, `$header`) and read-then-write updates with no transactions.

- Replace the globals with a per-request context value passed down explicitly: the viewer, the clock, the random source, and the open transaction.
  `html_userlink` and `Settlement#link` read `$user` to pick the `ally`/`neutral` CSS class, so the viewer has to reach the view builders.
- Run each state-changing request and each tick inside one transaction, and serialise them with a single game-wide mutex.
  The game is turn-paced and low traffic; one writer at a time reproduces the old semantics without auditing 140 functions for races.
  Read-only pages do not take the lock.
- Objects cached their row on first use, and pages work around that by re-creating them (`$user = User.new(UserID)` after the action).
  In Go, load explicitly, and reload after an action before rendering.
- As built in phase 4: the context value is `game.Turn` (the transaction, the data, the clock, the random source, the viewer and the viewer's IP hits), and the rules are methods on it.
  A `Turn` caches no rows, so what it reports is true after a write in the same transaction.
- Ruby patches `NilClass` so `nil.exists?`, `nil.name`, `nil.each` and `nil.include?` all work.
  Every such call site needs a real nil check in Go; `say` with no target and `user.settlement` for the homeless are the common ones.

### 5.3 Database

- Translate `dbtemplate.sql` to `schema.sql`, embedded and applied by `initdb`.
  Done: `internal/store/schema.sql`, whose header lists every difference from the template.
  `sessions` arrived with phase 3 and `ticks` with phase 6; `users.is_admin` arrived with phase 7: `InitSchema` adds it to a database made before then (`addedColumns` in `internal/store/store.go`).
- All access is inside `Store.View` (a read snapshot) or `Store.Update` (one writer at a time), which is the game-wide mutex of 5.2.
  Query methods hang off the `*store.Tx` those pass in.
  Add what the code already assumes: primary keys on `grid (x, y)`, `inventories (user_id, item_id)`, `stockpiles (x, y, item_id)`; a unique index on `users.name`; `ips.ip` wide enough for IPv6 (currently 14 characters).
  The README says 12 tables; the template has 11.
- Columns come back from the old driver as strings and the code compares them as strings (`tile['terrain'] == "8"`, `building_id != "0"`).
  Scan into typed fields and compare numbers.
- Pass times in from Go as UTC instead of using `NOW()`, `UTC_DATE()` and `INTERVAL`.
  That makes the SQL portable and lets tests control time.
  `Time#ago` subtracts an hour to correct for the old host's timezone; drop that once everything is UTC.
- `users.ap` is `float(4,1)` and `say` costs 0.2 AP.
  Store AP as integer tenths, or as a real rounded to one decimal on write.
  Done as integer tenths: the column is `users.ap_tenths`, and `ChangeAP` takes tenths.
- MySQL silently clamped out-of-range values in unsigned columns.
  Do the clamping explicitly in the store methods.
- `messages` is never pruned.
  Add a daily delete of non-chat messages older than a few days as a new, optional tick.
  Phase 6 ported the ticks of the original and did not add this one.

### 5.4 HTML

- Convert each page's heredoc into a template with a shared layout.
  The markup stays the same so `shintolin.css` works untouched.
- Port `html_forms`, `html_map`/`html_tile`, `html_inventory` and `html_skills_list` as builders that return view structs, with the markup in templates.
  `html_tile` runs two or three queries per tile; port it as written first, then replace it with one bounding-box query per table for the 9x9, 19x19 and world maps.
- Escaping is the main trap.
  Nothing is escaped today, and game messages are stored as HTML (`<b>3 hp</b>`, `<i>"..."</i>`) with `$ACTOR`/`$TARGET` placeholders expanded at display time.
  Rule: escape player-supplied text where it enters (say, chat, write, descriptions, mottos, settlement and user names), treat game-generated message bodies as trusted `template.HTML`, and let `html/template` escape everything else.
  Profile and settlement image URLs must be restricted to `http`/`https`.
- `insert_breaks` stores `<br>` in descriptions.
  Store the raw text and convert newlines at render time; convert old rows during import.

As built in phase 4:

- The game package writes the HTML that the Ruby wrote in `functions.rb`: descriptions, messages, and the links to players and settlements (`html_userlink`, `Settlement#link`), because `insert_names` and `describe_occupants` need them.
  Those functions return strings, say in their doc comments that the strings are HTML, and escape what players supplied.
  `internal/web/views.go` marks them `template.HTML`; everything else on the page is escaped by `html/template`.
- Names, descriptions, mottos and writing are stored as typed and escaped when shown.
- The body of a row in `messages` is the one exception: it is stored as HTML and shown as it is.
  **An action that stores a message must escape any player text it puts in the body** (`say`, `chat`, `/me`).
- The form builders return view structs (`actionForm`, `selectBox`, `mapTile`), and `game.html` holds the markup.
  The map still reads each tile, its animals and its occupants one tile at a time, as `html_tile` did; the bounding-box queries are still to do.
- The item and the target a player chose stay selected on the page that answers the request, as `$params` and `$target` did.
- The Map and Rankings buttons link to `map.cgi` and `rankings.cgi`, served since phase 7.

As built in phase 7:

- The map table is one template, `map` in `templates/map.html`, shared by the game screen (5 tiles across), the map page (9) and the map editor.
  The map page and the editor read their tiles through `screen.mapTiles` and `TilesInRect`.
- A description is stored as it was typed and escaped when shown: `game.DescriptionHTML` escapes it and turns its line ends into `<br>`.
  The Ruby stored the HTML it was given.
  The edit box holds what is stored, which for a new player or settlement is nothing, where the Ruby put its stand-in text in the box.
- The address of a picture or a website is stored as typed and checked when shown: `game.ExternalURL` passes `http` and `https` addresses, puts `http://` before one with no scheme as `http()` did, and refuses the rest.
  A refused or missing picture is the stand-in (`cave_art.jpg`, `p_huts.jpg`); a refused website is not shown.
- A profile or a settlement that does not exist answers 404 with the Ruby's words, `No user found!` and `No settlement found!`.
- A POST to `profile.cgi` or `settlement.cgi` answers with the page, as the Ruby did, and not with a redirect.

### 5.5 Sessions and limits

- Today the cookie holds the user id and the MD5 of the password, and `validate_user` accepts either the password or its hash, so a leaked hash is a working credential.
  Replace with a random session token stored server-side in a `sessions` table, in an `HttpOnly`, `SameSite=Lax` cookie.
- Login stays a POST of `username` and `password` to `/game.cgi`.
  Logout deletes the session (the current `logout` only redirects).
- Mutating requests must be POST with a per-session CSRF token in the forms.
  Built so, and the token removed again at cutover (0.23.0): `http.CrossOriginProtection`, below, does the same job.
  `html_action_form` already generates POST forms, so this is one hidden field in one template.
  The move buttons and the profile/settlement edit forms need checking.
- `ip_hit` allows 330 game requests per IP per day, reset by the daily tick, with donors exempt.
  Keep it.
  Behind a reverse proxy the address must come from `X-Forwarded-For`; make that an explicit `-trust-proxy` flag, off by default.
- Admin pages need an `is_admin` column on `users`, set through the CLI.
  Done in phase 7: `shintolin admin set-admin <player>`.
  `asAdmin` in `internal/web/pages.go` answers 403 to a player who is not one, and sends a browser with no session to the login page.
- The pages of phase 7 use three wrappers in `internal/web/pages.go`: `asVisitor` (anyone may read; a POST needs a session), `asPlayer` and `asAdmin`.
  Reading a page does not move `lastaction`; only `game.cgi` does.
- Since 0.15.0 the whole mux is wrapped in `http.CrossOriginProtection` (`NewHandler` in `internal/web/web.go`).
  It answers 403 to a POST whose `Sec-Fetch-Site` header is not `same-origin` or `none`, or, without that header, whose `Origin` does not match `Host`.
  A request with neither header is let through, since no browser of the last several years sends one; GET, HEAD and OPTIONS always are.
  The per-session token was checked as well until 0.23.0, when it was removed: the hidden fields, the check in `authenticate`, and the `csrf` column of `sessions`, which `InitSchema` drops from an older database.
  No GET changes anything a player did: a GET of `game.cgi` counts an IP hit, marks the player active and extends the session, as every view of it did in the original.

As built in phase 3:

- The cookie is still named `shintolin`. It holds a random token and has no expiry of its own; the `sessions` row holds the SHA-256 of the token and the expiry (and held the CSRF value until 0.23.0).
  A session lasts 30 minutes from its last use, the lifetime the Ruby gave its login cookie.
- The cookie is marked `Secure` when the request came over HTTPS, which behind a proxy means `-trust-proxy` and `X-Forwarded-Proto: https`.
- A successful login redirects to `GET /game.cgi`, so a reload does not post the password again.
- `serve` applies the schema when it opens the database, so `initdb` is needed only to prepare a database without serving.
- With `-trust-proxy` the client address is the last entry of `X-Forwarded-For`, the one the proxy itself added.

### 5.6 Ticks

| Schedule (UTC)      | Functions |
|---------------------|---|
| Hourly, on the hour | `restore_ap`, `campfires`, `move_animals` |
| 00:00, 08:00, 16:00 | `hunger` |
| 00:00               | `change_leader`, `grow_fields`, `inactive`, `restore_search`, `restore_ip`, `spawn_animals`, `terrain_transitions`, `rot_food`, `damage_buildings` |

A goroutine sleeps until the next boundary, takes the game mutex, and runs the group in the order above in one transaction.
Record each group's last run in a `ticks` table so a restart neither repeats a tick nor silently skips one; on startup, run at most one missed occurrence per group.
`shintolin tick <group>` runs one by hand.
`minutes_to_hour`, shown to the player, assumes the hourly tick fires exactly on the hour.

Several ticks select a whole table and issue one statement per row (`restore_search`, `terrain_transitions`, `rot_food`, `move_animals`).
Inside a single transaction that is fast enough; do not restructure them until they are ported and tested.

As built in phase 6:

- The ticks are methods on `game.Turn` in `internal/game/ticks.go` (`TickRestoreAP`, `TickHunger`, ...), and `Turn.Tick` runs one group (`game.TickAP`, `TickHunger`, `TickDay`) in the order above.
  There are thirteen of them, not twelve: the table above lists them all.
- `game.Scheduler` (`internal/game/scheduler.go`) is the goroutine. `serve` starts it and waits for it before closing the database.
  It wakes every hour, since every boundary falls on the hour, and runs each group that is due in a transaction of its own, so a group that fails rolls back alone, is logged, and is tried again at the next hour.
- The `ticks` table has one row per group: the boundary it last ran for.
  A group is due when the latest boundary is later than that. However long the server was down, a group runs once when it comes back.
- A database with no row for a group is taken to be up to date: the present boundary is recorded and nothing runs.
  So a new world does not start with a day's storms and a hunger tick.
- A tick that runs late runs with the time it actually is: the season, the 24 hours of `tick_hunger` and the five days of `tick_inactive` are all counted from then.
- `shintolin tick <ap|hunger|day>` runs a group at once, due or not, and records it as the run for the latest boundary, so a server that is running does not make that boundary up again.
- The ticks print nothing; the Ruby `puts` lines were for cron's mail. The scheduler logs each group it runs.
- Whole tables are read in a fixed order (tiles by `y` then `x`, the rest by id) so a seed gives the same world.

## 6. Phases

Each phase ends with something that runs.

1. **Skeleton.**
   `go.mod`, `serve` subcommand, static files, `faq.html`, config flags (`-addr`, `-db`, `-trust-proxy`).
   *Done when:* the CSS and images load from the Go server.
2. **Data and schema.** *(Done.)*
   Generate `data.json`, typed loader with validation, `schema.sql`, `initdb`, store methods with tests.
   Import tool if decision 2 calls for it.
   *Done when:* data validation passes and store tests pass against a temporary database.
   The store has the primitives of `functions-mysql.rb` and the basic reads and writes of each table.
   Later phases add the queries they need as they port the code that makes them.
3. **Accounts.** *(Done.)*
   Index page, signup, login, sessions, logout, rate limit.
   *Done when:* a new player can sign up, log in and log out.
   `game.cgi` shows a placeholder page with the player's name, the IP warning and the Log out button; phase 4 replaces it.
4. **Read-only game view.** *(Done.)*
   `game.cgi` rendering with the `refresh` action only: location, map, inventory, player stats, messages, action forms; plus `describe.go` and `clock.go`.
   *Done when:* a player sees the full game screen for their tile.
   `game.cgi` does no action but log out; any other shows the screen as `refresh` does, and phase 5 adds the dispatcher where the handler says so.
5. **Actions.** *(Done.)*
   In dependency order, with tests for each batch:

   1. `move`, `search`, `drop`, `take`, `give` *(done)*
   2. `say`, `chat`, `write`, and the chat page *(done)*
   3. `attack` (user, animal, building), `use` (heal, revive, feed), frags *(done)*
   4. `craft`, `build`, `repair`, `chop tree`, `quarry`, `add fuel` *(done)*
   5. `dig`, `sow`, `water`, `harvest`, `fill` *(done)*
   6. `settle`, `join settlement`, `leave settlement`, `vote` *(done)*
   7. skills page: buy and sell *(done)*

   *Done when:* every key in the action map has a handler and a test.
   The action map is `actions` in `internal/game/actions.go`; `Turn.Act` applies `can_act?`, runs the action and moves `lastaction`, and the `game.cgi` handler calls it for a POST only.
6. **Ticks.** *(Done.)*
   All twelve, the scheduler, the `tick` subcommand.
   *Done when:* each tick has a test with a fixed clock and seed, and the scheduler test covers a restart across a boundary.
7. **Remaining pages.** *(Done.)*
   Profile, settlement, rankings, map, world, settle, map editor, terrain list, admin subcommands.
   *Done when:* every row of table 4.1 is served.
   The `admin` subcommand has the tasks `grant-ap`, `set-donor`, `unset-donor`, `set-admin`, `unset-admin`, `donors` and `admins`.
   `/isaac.html` and `notfound.html` of `.htaccess` are not carried over.
8. **Cutover.**
   Play-through checklist (section 8), update `README`, delete the Ruby, CGI and cron files and `.htaccess`.
   Last of all, take the CSRF token out of the front end: the hidden `csrf` field of every form, the view fields that feed it, the check in `authenticate` (`errBadCSRF`), the `csrf` column of `sessions`, the tests that send it, and the rule in `CLAUDE.md`.
   `http.CrossOriginProtection` has guarded every POST since 0.15.0 (section 5.5), so the token is a second check of the same thing.
   Before removing it, confirm that no GET changes state and that the proxy in front of the server passes `Host`, `Origin` and `Sec-Fetch-Site` through unchanged.
   Done at 0.23.0: the staging proxy was confirmed to pass the three headers unchanged.

Phase 5 is roughly half the work.
Phases 6 and 7 are independent of each other and can be done in either order.

## 7. Known quirks

Fix (crashes, dead code, security):

- `signup.cgi` checks `$cgi['password)_1']`, so the maximum password length is never enforced.
- `settle.cgi` links back to `game.php`.
- `signup.cgi` starts a new player on a random tile without looking at it, so one can begin in the middle of a lake, where only a swimmer may move, and never leave.
  The port picks again until the tile is one a player with no skills may enter (`game.Signup`); when the first pick will do, the dice are thrown as the Ruby threw them.
- `User` declares a `combat_xp` field; the column is `warrior_xp`.
- `map.cgi` and `skills.cgi` crash or act on user `false` when logged out.
- `edit-map.cgi`, `admin.cgi`, `mondo.cgi` have no access control.
- `hours_mins_to_daytick` is unfinished and unused; do not port.
- Password-hash-as-credential, missing escaping, GET-reachable mutations (5.4, 5.5).
- `mysql_get_messages`, `html_chat_box` and the stockpile and inventory amount lookups interpolate values into SQL.
- `signup.cgi` tested the length of `$cgi['password)_1']`, a field that does not exist, so no password was too long.
  The limit is now 72 bytes, the most bcrypt hashes.
- `get_validated_id` took `username` and `password` from the query string as readily as from a form, which puts passwords in server logs.
  Login is POST only.
- `logout` only redirected; the cookie, and so the login, lived on.
  It now deletes the session.
- Nothing limits how often a password may be guessed, in the Ruby or in the port: `ip_hit` counts only requests that are already logged in.
  Since 0.22.0 the port limits failed logins per address (`loginLimiter` in `internal/web/ratelimit.go`): ten in a row, then one more every 90 seconds.
  An address that is out of tries is refused before its password is checked (`msg=too_many_tries`), and a successful login forgets its failures.
  The counts are kept in memory, so a restart forgives every address.
- User names could hold anything, including control characters and surrounding spaces.
  Signup now trims spaces and refuses a name with characters that cannot be printed (`msg=bad_name`), and refuses an e-mail address over 100 bytes (`msg=bad_email`).
  Name length is counted in characters, where Ruby 1.8 counted bytes.
- The beehive has `:immobile => :true`, the symbol and not the boolean.
  It worked because any symbol is truthy.
  `data.json` has `true`.
- Nothing stopped two users, or two settlements, taking the same name between the check and the insert.
  Both names are now unique in the schema, compared without regard to case as the MySQL collations did.
- `html_chat_box` fetched the newest N chat messages and then skipped those with no speaker, so it could show fewer than N.
  `ChatMessages` leaves them out of the query.
- The first time a holder gained an item, `mysql_change_inv` inserted the amount without applying `Max_Items`.
  `ChangeInventory` and `ChangeStockpile` cap it; nothing gives more than 1000 of an item at once, so no outcome changes.
- `mysql_change_stockpile` duplicated `mysql_change_inv` for tiles without the upper limit.
  It was used only by `tick_rot_food`; `ChangeStockpile` replaces both.
- `Building#writing` called `population` on `nil` for a totem pole whose tile belongs to no settlement (one in reach of a second totem pole), which crashed the page.
  Such a totem pole now has no writing.
- A building id, an animal type or a user id that the data or the database does not know crashed whatever page showed it.
  An unknown building is no building, an unknown animal is not listed, and a link to a user who is gone is empty.
- A whisper to nobody, overheard, read `Ugmumbled something under their breath`.
  It has its space.
- `html_option_animal` marked an animal as selected when the target of the request was a player with the same id.
  The kind of target must match now.
- `Settlement#link` turned double quotes in the description into single ones to keep the `title` attribute whole.
  Escaping does that, and the quotes stay double.
- `dir_to_offset` wrote `when 'N' || 'North'`, which tests only `'N'`, so the long compass names never matched (apart from `Northwest`).
  Nothing sent them; `DirToOffset` does not accept them either.
- Tooltips cut a description at 140 bytes, which could split a character.
  The cut now falls between characters.
- `drop`, `give` and `take` passed the amount from the form straight to `mysql_change_inv`, where a negative amount ran the transfer backwards.
  `drop` of -5 made five of any item out of nothing, and `give` of -5 took five from the other player.
  An amount below zero is zero.
- The resource message of `search` matched the total odds against ranges of whole numbers, so a total such as 10.5 (seasons and worn tiles make fractions) matched none, and adding the `nil` message to the outcome crashed.
  The bands meet now: below 11, below 21, below 31.
- `give` with an animal as the target called `exists?` on a class that has none.
  Nothing happens.
- `move` threw `bad number` for an offset outside -1 to 1.
  The request is answered 400.
- `game.cgi` performed an action from a query string as readily as from a form.
  Actions need a POST from the session's own site.
- `random_select` walked a hash, in whatever order Ruby 1.8 kept it.
  The options are tried in the order of `data.json`; the odds of each are the same.
- `say` stored the volume from the form as the type of the message, whatever it was.
  A forged form could post a `game` or a `persistent` message, which are shown with no speaker, as the game's own.
  A volume that is not Talk, Whisper or Shout is Talk.
- `say` with an animal or a building as the target stored that id as a player's.
  Only a player can be spoken to; anything else is nobody.
- `say` and `chat` stored an empty message, and nothing on the server held any text to the 200 characters of the text box.
  Saying nothing does nothing, and text is cut to 200 characters (`game.MaxTextLength`).
- `chat.cgi` took a login and performed its action from a query string.
  The chat page needs a session, a message is a POST, and the answer is a redirect back to the page.
- Nothing on the server stopped a player who was knocked out from attacking, taking or writing; only the page, which showed them no form for it.
  `Turn.Act` now refuses a knocked-out player any action that `user_actions` does not offer them.
  A player who is up is still checked by each action alone, as before.
- `attack` let a player attack themselves from a forged form; knocking yourself out paid 20 warrior XP and a kill.
  It does nothing.
- `attack` on a building where there is none, and `attack` or `use` with an item the data does not know, crashed.
  They do nothing.
- `attack` stored an action message with no target for every blow at an animal, which no page could show.
  It is not stored.
- `use` took the id of an animal, or the place of a building, for a player's when one was forged as its target, and fed or healed that player wherever they were.
  A target that is not a player who exists is the user themselves.
- `destroy_building` found the settlement of a totem pole with `Tile#settlement`, which gives nothing where two totem poles are in reach of each other; the settlement then outlived its totem pole.
  The settlement founded on the tile is the one destroyed.
- `craft` with an item, and `build` with a building, that the data does not know crashed, as did `build` of building 0 on an empty tile, which was taken for a repair.
  They do nothing.
- `add_fuel` stored an action message with no target, `$ACTOR threw a stick on the fire`, which no page could show.
  It is not stored.
- `chop_tree` set the terrain to `NULL` when the tree cover fell on a terrain its `case` did not list.
  Every terrain with trees is listed (`thinned` in `actions_make.go`), and one that is not would be left as it is.
- `Building#repair` had no multiplier for a building with more hp than its maximum, which a campfire fed at 30 hp has, and crashed the page that listed it.
  Such a building is repaired as a sound one is.
- `sow` of an item that cannot be planted answered `You cannot plant #{item[:plural]}.`, in single quotes, so as written.
  It names the item: `You cannot plant sticks.`
  An item the data does not know crashed; it does nothing.
- `settle` took any name at all, the empty one included.
  The name is trimmed and cut to the 32 characters of the text box on `settle.cgi` (`game.MaxSettlementName`), and one that is empty or has characters that cannot be shown is refused: `You must choose a name for your new community.`
- `join` at a totem pole with no settlement, which is one in reach of a second, made the player a resident of nothing: `You pledge allegiance to .`
  Such a totem pole is no totem pole.
- `skills.cgi` took its action from a query string, and with no login it acted on user `false`.
  The page needs a session, and buying and selling are POSTs.
- `buy_skill` with a skill the data does not know crashed, and `sell_skill` of one named nothing: `You cannot sell  until`.
  They do nothing.
- `html_skill` set a skill in with `&nbsp` five times and a sixth with no semicolon.
  All six have theirs.
- `water` gave a growing crop no upper limit; the `building_hp` column, an unsigned byte, stopped it at 255.
  `game.MaxCrop` says so.
- `tick_move_animals` crashed on an animal of a kind the data does not know, and `tick_damage_buildings` on such a building, which ended the whole cron script.
  The animal stays where it is and the storm passes the building by.
- Cron kept no record of what it had run, so a tick due while the machine was down was lost.
  The `ticks` table records each group's last run, and a group that was missed runs once on startup (5.6).
- `settle` set the tile's building and not its hp, so a new totem pole had the hp the tile had, which was none.
  With no hp it `is already knocked out` to anyone who attacked it, so a settlement could not be destroyed until somebody repaired its totem pole.
  Decided after cutover as an accident: a new totem pole has the hp a build gives (`build_hp`, else `max_hp`, which is 30).
  The later CoffeeScript port did the same, setting the totem pole's hp when the settlement is founded.
- `settle` took one log and nothing else: no AP and no XP, though the data gives a totem pole a `build_ap` of 30.
  Decided after cutover as the same accident: `settle` charges the `build_ap` and pays the `build_xp` (which is 0) as `build` would, and like any build it may leave a player with less AP than that below zero.
  The CoffeeScript port charges the 30 AP too.
- The founder of a settlement was not made a resident of it, and it had no leader until the day's tick found one.
  Decided after cutover: the founder becomes a resident and the leader, and supports themselves so that the day's tick keeps them as leader until another resident has more support.
  A founder who belonged to another settlement leaves it, as `join` would, and is told so.
  The CoffeeScript port also makes the founder a member, the leader, and their own supporter.

Preserve and document (affects balance; change only on purpose):

- `tick_spawn_animals` uses integer division (`tiles / 300`), so a region with fewer than 300 habitat tiles for an animal never spawns it.
- `attack` misses when `rand(100) > accuracy`, so accuracy 100 never misses and accuracy 0 still hits one time in a hundred.
- Buildings take `rand_to_i(0.333)` damage per hit regardless of weapon.
- `random_select` and the auto-eat in `tick_hunger` walk a hash whose order was arbitrary in Ruby 1.8.
  Go map order is random per iteration; iterate in id order so results are reproducible under a fixed seed.
- `season` and `month` derive from Unix time: a three-day season, one-day months.
  Keep the arithmetic exactly.
- Unknown tiles read as terrain 3 (wilderness), region 3, hp 3 without existing in `grid`; the editor inserts rows only for non-wilderness.
- Messages are visible if posted within a minute before the player's previous action, 24 hours for persistent ones.
- Signing up does not log the player in; they are sent back to the home page to do that.
- `game.cgi` answers a request with no cookie the same way as a wrong password: a redirect to `index.cgi?msg=bad_pw`.
- A new player's starting tile is random and its terrain is not checked, so a player can begin in water.
- A posted `username` is a login attempt even from a browser that is already logged in.
- The IP limit counts requests to `game.cgi` only, against the address and not the player, and a donor's requests are not counted at all.
  The warning reads "for their day", as in the original.
- The mountain lion's habitats were `[:open, :hills]`, but the terrain class is `:hill`, so lions have only ever spawned on and crossed open ground.
  `data.json` lists only `open`, which is the same behaviour and lets validation reject an unknown class.
  Adding `hill` would be a balance change.
- The bakery's size is `:big`, which is neither `:small` nor `:large`.
  `can_build?` tests only for `:large`, so the bakery follows the small-building rules.
  `data.json` keeps `big` and validation allows it.
- `mysql_bounded_update` sets a value that is already beyond the bound back to the bound.
  A player given 999 AP by `admin.cgi` drops to 100 at the next hourly tick, and a `maxhp` below 25 is raised to 25 by the next hunger loss.
  `Tx.bounded` does the same.
- AP can be spent down to -100, not zero; `mysql_change_ap` uses `-Max_AP` as the floor.
- `mysql_give_xp` takes the absolute value of the amount, so a negative award adds XP.
- An inventory or stockpile row that reaches zero is kept, not deleted.
  Listings leave zero rows out, as the Ruby queries did.
- `Tile#settlement_id` looks for a settlement within two tiles using `mysql_row`, which returns nothing when more than one row matches.
  A tile within reach of two totems therefore belongs to neither.
  `SettlementsInRect` returns them all, and the rule is for the game package to keep.
- The `field` and `dirt_track` buildings have no `:materials`; `build` iterates over `nil`, which the `NilClass` patch allows.
- A building's bonuses and actions belong to its tile, not its inside: `ap_recovery`, `item_building_bonus` and `user_actions` never look at `z`.
  A player standing outside a hut recovers AP as one inside does.
- `altitude_mod` allows a step one level up or one level down.
  Two levels down is refused just as two levels up is.
- `html_userlink` shows a player's hp, to those with triage, when it is below `Max_HP` (50), not below the player's own `maxhp`.
- `user_actions` offers Write on any building, the unwritable ones included, and Sow lists every plantable item whether the player has one or not.
  The actions themselves refuse.
- A dazed player is offered `:offer`, which no form or function ever used.
  `ActOffer` is kept so the list of actions matches.
- A repair that needs none of a material lists it as nothing: `Repair Hut (13ap, , )`.
- `minutes_to_hour` says 61 minutes on the hour, and `Float#to_t` never uses the singular: `1 minutes ago`.
- In the wilderness at the origin the way home has no name: `Civilisation is somewhere to the .`
- A message with no target has its `$TARGET` replaced by `0`.
- Lists that the Ruby built by walking a hash (inventory, craft and build menus, materials, animals on a tile) are in id order.
- `give` costs its AP and leaves its message when the giver has none of the item: `You give  to Og.`
  What would take the receiver past `Max_Items` of an item is lost.
- `drop` of nothing reads `You drop .`, and costs nothing whatever is dropped.
- `search` costs its AP before anything else is looked at, inside a building too.
- A player whose `z` is not 0 on a tile whose building is gone may walk straight off it.
- Going in or out of a building costs 1 AP, whatever the terrain.
- A move with no offset at all is a move onto the player's own tile at full cost: `You head .`
- `say` costs a fifth of an AP, and a shout 2 more. An emote (`/me`) is never a shout, whatever the volume.
- `/you` in an emote aimed at nobody reads `0`.
- `write` with no text costs its 3 AP and wipes what was written.
  A totem pole takes the writing and the AP, though it only ever shows its settlement.
- `write` looks at the tile and not the floor: a player outside a hut writes on its outside, and one inside on its inside, each kept apart.
- Chat costs nothing, and is the one action a player who cannot act may take.
  From the chat page it does not move `lastaction`; from `game.cgi` it does.
- A weapon hits when `rand(100) > accuracy` is false, so an accuracy of 0 still hits one time in a hundred and one of 99 never misses.
- A building takes `rand_to_i(0.333)` damage from any weapon: one point one blow in three, and `for 0 hp damage` the rest.
  Every blow costs its AP and leaves `$ACTOR attacked a hut` for a day.
- Warrior XP is `(dmg + 1) / 2` in whole numbers for a blow and `20 + dmg` for the one that finishes; a blow that does 0 to a building pays nothing.
- A weapon can break only on a blow that lands.
- An animal answers a miss as well as a hit. One that is killed does not answer.
- An animal is always outside: from inside a building it `isn't in the vicinity`. A building can be attacked from inside it.
- `"#{target.name.capitalize} isn't in the vicinity."` puts the rest of a player's name in lower case: `Mcog`.
- A building with no hp left `is already knocked out`, as a player is.
- The message a knocked-out player gets tells them `Three of their frags were transferred to you`, as the victor's does.
- A totem pole cannot be attacked while a building that can be entered, or one only a settlement can build, stands within the settlement's reach (distance squared 5); the count is announced as `There are still 1 large buildings`.
- Eating costs no AP. `heal` costs 1 and `revive` 10; `revive` ignores the healer's skills and the hospital's bonus and uses the item's own effect.
- Herbal XP for healing is half the hp healed plus one, a half rounding up or down at random.
- `use` on oneself reads `healing 2 hp` with no full stop.
- A noobcake feeds only a player with at most one skill.
- `craft` never applies the workshop's `craft_ap_bonus`; nothing reads it.
  What a craft lacks is needed `to build` the item: `You need a stone to build a hand axe.`
- A tool can break only once the work is done, and each tool leaves a space in the outcome whether it breaks or not: `You craft a hand axe. `
- `build` of the building that already stands on the tile is its repair, sound or not.
  Repairing a sound building costs a third of its AP and no materials; only a forged form asks for it.
- `build` of a totem pole builds nothing: with `can_settle?` satisfied the browser is sent to `settle.cgi`, and the `settle` action (batch 6) builds it.
  `Turn.Redirect` carries that out of the game package.
- `can_settle?` makes its verb agree with the number of totem poles, also when it counts huts: `There are only 1 huts near here`, and `There is already 1 settlements`.
- A field or a dirt track can be made only on grassland or cleared wood, and sets the tile's hp: 2 for a field, 0 for a track.
- A felled tree thins the forest 12 times in 100. Woodland and the thinnest pine forest become cleared wood, or a dirt track if the tile has no hp left.
- `quarry` costs 4 AP and frees a boulder half the time, for 2.5 craft XP, the half going either way at random. The pick can break either way.
- `add_fuel` asks only that the fire has 30 hp or less, so a fire can reach 31, one more than a campfire's maximum.
- `chop_tree`, `quarry` and `add_fuel` look at the tile and not the floor, except that no tree is felled from indoors.
- `dig` costs its 2 AP and pays its XP only when something is found; an empty hole is free.
  The digging stick can break either way, and the outcome ends in a space: `You dig a hole, but find nothing of use. `
- A crop lives on its tile: the terrain is the wheat field, `building_hp` is the size of the crop, and the tile's `hp` is how fertile the ground is (`tick_grow_fields` grows a crop by three times it).
- `sow` wears the ground down by one, one time in five, and that is all.
  It meant to turn ground with 1 hp or less into a dirt track (`This field has been overfarmed`), but tested `(0..1) === tile['hp']` against the string the database gave it, which is never true.
  Ground with no hp is still sown; nothing grows on it.
- `sow` leaves `$ACTOR sowed the field with wheat` whatever was sown (only wheat can be), pays no XP, and does not reset the size of the crop.
- `water` that grows nothing wears the ground down by one: one pot in four on a small crop, most pots on a crop of 15 or more, and every pot in Autumn and Winter.
  The outcome then ends in a space, and a damaged crop is `be be waterlogged`.
- `harvest` of a field with no crop costs its AP, yields `0 measures of wheat` and clears the field. It pays no XP.
  `You need an sickle or an axe`.
- `dig`, `fill`, `sow`, `water` and `harvest` look at the tile and not the floor.
- `join` and `leave` cost nothing. Neither touches the player's vote, and a leader who leaves is leader until the day's tick.
- `leave` works anywhere, though the button is shown only at the totem pole of the player's own settlement.
- The skills page is outside the game's limits: it does not count against the IP limit or move `lastaction`, and a player who is knocked out or out of AP may buy and sell.
- A skill costs `(level + 2) * 30` XP of its type, where the level counts only the skills of that type; the limit of `Max_Level` (17) counts them all.
- Selling a skill gives no XP back.
  A player who does not have the skill is told to sell `all the skills that come after it` first.
- The page offers Buy below the maximum level and Sell only at it, never both.
  `sell_skill` itself sells at any level, so a forged form can; it gains nothing.
- `vote` is not an action of `game.cgi`: `settlement.cgi` calls it, and `Turn.Vote` is called by its handler.
  A player may support themselves, and anyone whose account is in the same settlement, asleep or knocked out.
- `tick_hunger` reaches the active players who have acted in the last 24 hours or whose AP is not exactly 100; a player asleep at full AP does not get hungry.
- A player with no hunger left eats one piece of the first food they carry, in id order, and that only keeps the damage off: their hunger stays at 0, so they eat again eight hours later.
  A noobcake is not food to the tick.
- Starving costs 3 hp and 2 max hp. It can take a player to 0 hp, which is not counted as a death, and leaves hp above a max hp that has fallen below it.
  A max hp already under 25 is raised to 25 and reported as `lost <b>-5 max hp</b>`.
- `tick_restore_search` would turn a dirt track into grassland with 1 hp, but a dirt track's `restore_odds` are 0, so it never does.
  Tracks grow over through `tick_terrain_transitions`, 20 times in 100 each day, and keep the hp they had.
- `tick_campfires` removes a fire that has burned out without `destroy_building`: nothing says it `was destroyed`, and what was written on it stays on the tile for the next building there to show.
- `tick_grow_fields` grows a crop to 200 at most, and cuts one that was watered past 200 back to it.
  A crop that dies in Winter becomes an empty field with the size of the crop still in `building_hp`.
- `tick_change_leader` gives a tie to the resident with the lowest id. Only an active resident can lead, a supporter who is knocked out or inactive does not count, and with no supporters at all the settlement has no leader.
- `tick_damage_buildings` sends a storm across a region one day in ten. Each building takes `rand(15) - 5` damage if that is more than nothing, a totem pole excepted, and one with no more hp than that is destroyed.
  A building that falls gets the storm's message as well as its own.
- `tick_spawn_animals` never looks at how many animals a region already has; only hunters keep the numbers down.
- An emote is stored as `$ACTOR waves`, so its author reads `You waves`. Kept.
- `tick_inactive` goes by `lastaction` alone, which the skills page and the chat page do not move.
- `rankings.cgi` meant to rank by frags when given no `metric`, but tested the parameter against `nil` where a missing one is `""`, so it showed an empty table.
  Fixed: no `metric` ranks by frags. An empty or unknown one, which the line of dashes in the list sends, still shows an empty table.
  Players who are level, and settlements, are in id order; the Ruby left that to MySQL and an unstable sort.
- The `survival` ranking leaves out players who are knocked out; the others list them, marked `[dazed]`.
  Inactive players are in no ranking.
- `profile.cgi` and `settlement.cgi` took edits by GET, with the cookie as the only check, and stored the text unescaped.
  Fixed: POST only, guarded by `http.CrossOriginProtection` (5.5), and the escaping of 5.4.
  `settlement.cgi` let a player with no settlement "lead" one with no leader, both ids being 0 or nil; a settlement with no leader has no editor.
- A settlement's new name goes through the checks of `settle`: trimmed, cut to 32 characters, not empty, and not the name of another settlement. The Ruby checked none of that.
- `allow_new_users` is open only for the value `1`; a form sent with neither button chosen closes the settlement, as in the Ruby.
- `world.cgi` counts only the tiles that have rows, so one tile of grass among ninety-nine of unmapped wilderness makes the block grass. Kept.
  It shows a terrain's usual picture whatever the season, names a block's region and not its settlements when it has more than one, and knows no viewer, so every settlement is neutral. Kept.
  Terrains that are equally common were chosen between by hash order; the lowest id wins.
- `map.cgi` shows animals and people only to a player with `tracking`; buildings show to everyone.
- `edit-map.cgi` stored any number as a terrain or a region. Fixed: an id the data does not know is skipped, and with no known region nothing is stored.
  A tile set to the terrain it already has is left alone, region and all, as in the Ruby; so is an unmapped tile "set" to wilderness, which gets no row.
  The map is at most 41 tiles across; the Ruby had no limit.
- `terrain.cgi` sorted the ids as strings (`1, 10, 11, 2`). Fixed: numeric order.
- `markov.cgi` meant to add a player's in-game speech to the source when the player asked about themselves, but compared the cookie's id as a number with the query's as a string, so it never did. Kept as it behaved: chat messages only, the latest 1000.
  It crashed for a player who had said nothing; the page is empty. It needs a session now, and the words are escaped.
- `admin.cgi` and `mondo.cgi` carried the ids of the players they acted on. The `admin` subcommand takes names, and one unknown name stops the task with nothing changed.

Add to this list while porting; anything surprising in the Ruby goes here with a decision, instead of being quietly normalised.

## 8. Checking correctness

- **Traceability.**
  Each Go function names the Ruby function it came from in its doc comment.
  A script compares `grep '^def '` over the Ruby files with those comments, and the list of unported functions must be empty (or explicitly waived) before cutover.
  Done: `go run ./tools/traceability` (add `-v` for the whole list), and its test runs the check with `go test ./...`.
  A function is traced when a Go comment with a `Ruby:` line names it; a method must be named as `Class#name`.
  The waivers, each with its reason, are in `tools/traceability/waived.txt`: the self-loading classes, the patches to core classes, the SQL builder, and five functions nothing called.
  Of 265 functions, 212 are traced and 53 waived.
  The check is by name, so it finds what was forgotten and does not prove what was done; `test.rb`, `importdb.rb` and `data.rb` are left out.
  The tool was deleted with the Ruby at cutover, with 0 missing.
- **Unit tests.**
  Port the cases in `test.rb` (done; reviewed at 0.22.0, see `PORTING_FILE_STATUS.md`), but against a temporary database with fixtures created by the test, a fixed clock and a seeded random source.
  Add table-driven tests for the pure functions first (`a_an`, `describe_number`, `offset_to_dir`, `insert_names`, `season`, `ap_cost`, `item_stat`, `random_select`), since they need no database and everything else depends on them.
- **Handler tests.**
  `httptest` for signup, login, an action round trip, permission checks on profile, settlement and admin pages.
- **Play-through.**
  A written checklist run by hand before cutover: sign up, move, search until an item is found, craft, build a hut, enter it, speak and shout with a second account, attack an animal, be knocked out and revived, found a settlement, join and vote, buy a skill, run each tick group and observe its effect.
  Done: the checklist is the script `scripts/playthrough.jsonl`, which `go test ./...` runs; `PLAYTHROUGH.md` says what it covers and what is left to check by hand.
  It found no fault in the port, and one gap in the plan: a new database has no map, and the original's is not in the repository.
- **Optional.**
  If a container with Ruby 1.8 and MySQL 5.0 can be made to run the original, capture HTML for a fixed database and seed and diff it against the Go output.
  Worth trying for an hour, not worth a week.

## 9. Housekeeping

- The game is AGPL-3.0-or-later (see `README` and `LICENSE`).
  The Go port is a derivative work under the same licence, and the index page must keep linking to the source of the running version.
- `.gitignore` currently ignores `mysql*` and `*sql`.
  Narrow it so `schema.sql` can be committed, and add the database file and the built binary.

