# Play-through

The checklist of `PORTING.md` section 8, played before cutover.
Most of it is now a script, which `go test ./...` runs; the rest is a short list to do by hand in a browser.

## The script

```sh
go run ./cmd/shintolin -env agent play -db :memory: scripts/dev-map.jsonl scripts/playthrough.jsonl
```

`scripts/playthrough.jsonl` is a script for the `play` command (`cmd/shintolin/README.md`), which calls the rules directly and prints a JSON result for each step.
Every step says what it expects, so the play-through passed if the command exits with status 0, and the first line with `"ok":false` is where it did not.
`TestPlaythrough` runs it in each of the four seasons, and it has been run with 80 different seeds of the dice on the present map.

It plays on `scripts/dev-map.jsonl`, the map for development and testing, which comes from another port of the game (see Sources in `README.md`).
Ug finds flint in the Northern Crags and builds in the Westwood; Og hunts in the Feral Hills, on the far side of the lake.
`admin grant-ap` stands in for days of waiting.
Everything else is the game's own actions: where the script says `walk`, `forage` or `hunt`, the command takes the steps, searches and attacks one at a time and pays for each in AP.

| # | Step | Seen |
|---|------|------|
| 1 | Sign up two players | Each starts with 9 noobcakes and 100 AP |
| 2 | Move, and search until something is found | A walk to the rocky flat, in through the gap in the cliffs; flint or stone |
| 3 | Craft | Six hand axes, for 60 crafter XP |
| 4 | Buy a skill | Construction learned; a second skill refused for want of XP |
| 5 | Build huts, enter one, write on it | Three huts of 20 sticks and 5 staves; `You head inside.`; the writing shown, escaped |
| 6 | Chop a tree, light a campfire, feed it | A log; a fire from 10 sticks; `You throw a stick on the fire.`; a digging stick crafted at the fire |
| 7 | Found a settlement | Refused on a tile with a building; the totem pole answers with `settle.cgi`; `settle` founds Dunmoor |
| 8 | Speak, whisper, emote, shout, give | Each heard by the other player; the shout heard from the next tile as `Someone nearby shouted`; markup shown as text |
| 9 | Join, vote, leave and rejoin | The totem pole counts the population |
| 10 | The ticks | `ap`, `hunger`, and three days of `day`, after which Ug leads |
| 11 | Lead | The motto set; the settlement opened; a new player starts in it |
| 12 | Hunt | A walk round the lake and the steep hills to a deer, chased as it flees and killed: meat, a pelt and warrior XP |
| 13 | Knock a player out and revive them | Thyme refused while dazed; a poultice revives to 5 hp; thyme then heals 5 |

`TestPlaythrough` also checks what the script cannot say for itself: where the players end, their skills, and that the new player began beside the totem pole.

## By hand

The script does not go through the web server.
After a change to the pages, check these in a browser against a server on the development map (`play scripts/dev-map.jsonl`, then `serve`):

- sign up from the home page, log in, log out, and a wrong password;
- the game screen: the map, the forms offered, the messages;
- the map editor and the terrain list, as an administrator (`admin set-admin`);
- the profile, settlement, rankings, world, map, chat and markov pages.

The handler tests in `internal/web` cover each of these; the browser is for what a test does not see, such as the layout.

## Not played

Covered by tests only:

- farming (`dig`, `sow`, `water`, `harvest`), which needs the agriculture skill and three seasons;
- `take` from a stockpile, `repair`, `quarry`, `fill`, and selling a skill;
- an animal fighting back, starving, going inactive, storm damage, and the IP limit.

## What the play-throughs turned up

The first run, on 2026-11-29 at version 0.15.2-alpha, was by hand over HTTP; the script replaced it at 0.18.0-alpha. Neither found a fault in the port.

- **A new database is an empty world.** It has no tiles, so every player starts in wilderness with nothing to find.
  The map of the original game lived in its MySQL database, which is not in this repository.
  `scripts/dev-map.jsonl` is a map for development and testing, not a replacement for it.
  Since 0.19.0-alpha it is the map of another port of the game, and not the world of the original either.
- **A new player could start where they could not move.** The original starts a player on any tile of the square around the origin, whatever it is made of.
  On the development map about one tile in twenty of that square is deep lake, which only a swimmer may enter, and three seeds of 48 left Ug or Og in the middle of it.
  Since 0.20.0-alpha a new player starts on a tile that a player with no skills may enter (`PORTING.md` section 7).
- **The Westwood had no animals.** As it came it had 182 tiles of forest and open ground, short of the 300 the next finding speaks of.
  `tools/mapimport/additions.tsv` adds 118 along its western edge, and stags now appear there.
- **Animals need room.** A region gets no animals of a kind until it has 300 tiles of that kind's habitat (`PORTING.md` section 7), and then only a few a day.
- **Tools and weapons break.** The stone used to make a hand axe can break, and so can the axe; the script carries spares.
- Behaviour that looks wrong and is the original's, all in `PORTING.md` section 7 or the code's comments: the founder of a settlement is not a resident of it; a new totem pole reads as `ruined`; an emote reads `You waves` to its author; the player knocked out is told of `their frags`; a player who is knocked out may still search; dropping an item the player does not hold answers `You drop .`.
