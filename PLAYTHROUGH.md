# Play-through

The checklist of `PORTING.md` section 8, played before cutover.
Run it again after any change that touches more than one page.

## Last run

- 2026-11-29, version 0.15.2-alpha, by the coding agent.
- A real server (`shintolin -env agent serve -db tmp/playthrough.db`) on a new database, driven over HTTP with a cookie jar for each player: the same requests a browser makes, CSRF field included.
- The maintenance commands (`admin`, `tick`) were run against the same database file while the server was up.
- Every step passed. The server logged no errors.

To get through a week of play in minutes, the run leaned on two commands: `admin grant-ap` before each stretch of work, and `admin set-donor` to lift the IP limit.
Both are the game's own, and nothing else was changed behind its back; the database was only read, to find where players and animals were.

Since that run the binary has a `play` subcommand, which runs a script of commands against the rules and prints JSON (`cmd/shintolin/README.md`).
The next run should be a script for `play`, kept in the repository, with the pages checked by hand only where the script cannot reach: the forms, the session and the map editor.

## Checklist

| # | Step | How | Seen |
|---|------|-----|------|
| 1 | Sign up | `POST /signup.cgi` | Logged in on the game screen with 9 noobcakes, 100 AP, in the wilderness |
| 2 | Make a world | `admin set-admin`, then `POST /edit-map.cgi` | A 9x9 map and later a 41x41 one painted; `terrain.cgi` listed the ids |
| 3 | Move | the move buttons | `You head North.`; each terrain's AP cost; over 70 weight, `You are over-encumbered and cannot move.` |
| 4 | Search until an item is found | Search | Flint and stone on rocky ground; sticks, staves, bark and chestnuts in forest; nothing in a winter grassland at first, then thyme and onions at half odds; a tile searched out says it is `picked clean` |
| 5 | Craft | Craft | Hand axes, digging sticks (at a campfire only), a herbal poultice; crafter XP for each |
| 6 | Chop a tree | Chop Tree | `You chop down a tree, taking the heavy log.` |
| 7 | Buy a skill | `POST /skills.cgi` | Construction and settling bought at 60 XP; the next costs 90 |
| 8 | Build a hut and enter it | Build, Enter, Exit | Hut built for 20 sticks and 5 staves; `You head inside.`, `You head outside.` |
| 9 | Speak and shout with a second account | Say | Talk, whisper and `/me` reach the other player in the hut; a shout reaches a player one tile away as `Someone nearby shouted`; talk does not. Markup in speech is shown as text |
| 10 | Give | Give | Bark and staves handed over; both players told |
| 11 | Attack an animal | Attack | A deer chased across the grassland as it fled, killed after 87 swings of a staff: eight hunks of raw meat and a pelt, warrior XP |
| 12 | Be knocked out and revived | Attack, Use | Og knocked Ug out and took their frag; Ug was `[dazed]` at 1 AP an hour; thyme refused (`must be revived`); a poultice revived to 5 hp; thyme then healed 5. A staff broke twice on the way |
| 13 | Found a settlement | Build a totem pole, `settle.cgi` | With three huts in view the build sent the browser to `settle.cgi`; the form founded Dunmoor. On a tile with a hut: `You cannot build a totem pole here.` |
| 14 | Join and vote | Join Settlement, `POST /settlement.cgi` | Both players joined; both supported Ug; the totem pole counted the population |
| 15 | Lead | `tick day`, then the settlement page | Ug became leader; set the motto; opened the settlement; a third player signed up into it from the home page and started two tiles from the totem pole |
| 16 | Leave and rejoin | Leave Settlement, Join Settlement | `You are no longer a resident of Dunmoor.`, then `You pledge allegiance to Dunmoor.` |
| 17 | Write, add fuel | Write, Add Fuel | Writing shown on the hut, escaped; `You throw a stick on the fire.` |
| 18 | The other pages | profile, rankings, world, map, chat, markov | Profile edited and shown with the day's statistics; rankings by frags and by population; the world map showed the painted land and the settlement; chat reached the other player; markov made five paragraphs from one player's chat |
| 19 | Log out | Log out | Back on the home page; the next request for a player's page went to the login |
| 20 | `tick ap` | `shintolin tick ap` | AP of 999 cut to the cap of 100; searched-out tiles recovered; the campfire burned down from 9 hp to 4 |
| 21 | `tick hunger` | `shintolin tick hunger` | Hunger fell from 9 to 8 |
| 22 | `tick day` | `shintolin tick day` | Animals appeared (34 deer and 12 wolves over three days on 1700 tiles); the settlement got its leader |

## Not played

These are covered by tests only:

- Farming (`dig`, `sow`, `water`, `harvest`): sowing is refused outside Spring, and the run was in Winter.
- `take` from a stockpile, `repair`, `quarry`, `fill`, and selling a skill.
- An animal fighting back: the deer does not.
- Starving, going inactive, storm damage, and the IP limit on a player who is not a donor.

## What the run turned up

- **A new database is an empty world.** It has no tiles, so every player starts in wilderness with nothing to find.
  The map of the original game lived in its MySQL database, which is not in this repository, and nothing in the port makes or imports one.
  Until that is decided, the first administrator has to paint a map with the editor.
- **Animals need room.** A region gets no animals of a kind until it has 300 tiles of that kind's habitat (`PORTING.md` section 7), so a small test map has none.
- Nothing else surprising that is not already in `PORTING.md` section 7: the founder of a settlement is not a resident of it, a new totem pole reads as `ruined`, an emote reads `You waves` to its author, and the player knocked out is told of `their frags`.
