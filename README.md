# keyforge-bingo

Part of [keyforge.cards](https://github.com/dmikalova/keyforge.cards).

KeyForge Bingo at [bingo.keyforge.cards](https://bingo.keyforge.cards): a
weekly bingo board that players play and track on their phone.

This site replaces the ImageMagick generator in
[keyforge-scripts](https://github.com/dmikalova/keyforge-scripts). The
vocabulary is in [CONTEXT.md](CONTEXT.md). The open work is in Notion, on the
"Projects / KeyForge" page.

## How it works

1. A new week starts each Monday at midnight in the player's time zone. The
   page writes the zone to the `tz` cookie, and the server reads it. Without
   the cookie, the week starts at 00:00 UTC. The first request in a week
   lays out the week's board and stores it in Postgres.
2. Every week back to the week of 2018-11-15 has a board. A past week gets its
   board the first time someone opens it.
3. Random week (the `r` key) opens the board of a random week, from the week
   of 2018-11-15 to the current week. ← and → step one week.
4. The browser keeps the marked spots in `localStorage`. Each complete row,
   column or diagonal forges a key. Three keys unlock the Vault.
5. "Print boards" makes up to 100 new random boards, two to a landscape page or one to a
   portrait page. Each one has a QR code that links to it.
6. The Feedback dialog stores a suggestion with the board, and posts it to a
   Discord channel webhook.

A stored board keeps its spot IDs, title, logo and key colors, so a later
change to the spot data does not change it.

## Board rules

`internal/board` lays out a board. The rules are the same as in the old
generator, except for the pick of a spot.

- The board is 6x6.
- Each row has 2 easy, 2 medium, 1 hard and 1 free spot.
- The free spot of row `n` goes in column `n`. Then the rows are shuffled.
- One board in 12 has an impossible row: the hard spot of one row becomes an
  impossible spot.
- To pick a spot of a difficulty, the generator picks a category at random
  first, then a spot of that category. Thus a category with many spots (the
  house matchups) gets the same share as a category with few spots. The old
  generator picked from all spots, so a house matchup was on every board.
- When the generator takes a spot, the other spots of its category leave the
  pool for that board.
- Each board has a random title ("The {prefix} {suffix}", from
  `internal/spots/titles.go`), a random KeyForge logo and a random order of
  the 3 key colors.
- Random boards use the same rules as weekly boards. There is no difficulty
  option.
- Spots have no release date. A past week can show a spot from a later set.
  This is accepted.

## The page

- The 6x6 grid fills the width of the screen, up to 720px. The cell text
  scales with container query units.
- On a phone (640px wide or less), a tap opens a bottom sheet with the full
  text, the background and a Mark button. On a larger screen, a tap marks the
  cell, and a long press or a right click opens the sheet.
- A board has 14 lines: 6 rows, 6 columns and 2 diagonals. The page finds
  complete lines itself. There is no manual forge.
- The page always shows 3 key slots. Each complete line forges the next key,
  from left to right, in the key color order of the board. At 3 keys, the page
  shows "Vault unlocked!" one time. After 3 keys, each new line adds a key, and
  the colors continue in the same order.
- The calendar of the date controls shows each played week as won or in
  progress (`mklvCalendar.status` in `bingo.js`).
- The How to play text is in the Help dialog.

## Print

- The print dialog asks for the number of boards (1 to 100) and the
  orientation. Landscape is the default and prints 2 boards on each page.
  Portrait prints 1 board on each page.
- The print tab shows a spinner until the boards are ready, then prints.
- Each printed board is a new random board, so it has a URL. Its footer has 3
  unforged key slots, the rules of the old printed boards and a QR code that
  links to the URL.
- The board page also has print CSS: it prints 2 blank copies of its board.
- The rate limit for each IP address of random boards also covers print. A
  print run can use its full count in one request.

## Suggestions

- The Feedback dialog sends each suggestion with the board ID. The mklv-ui
  `feedback` package stores it in the `keyforge_bingo.suggestions` table.
- After the insert, the app sends the suggestion to a Discord channel
  webhook. If the send fails, the app logs the error, and the form still
  succeeds.
- The webhook URL is `BINGO_SUGGESTIONS_WEBHOOK_URL` in
  `infrastructure/secrets/discord.sops.json`.
- There is no admin view. Read the table in Supabase Studio.

## Routes

| Route                | Purpose                                            |
| -------------------- | -------------------------------------------------- |
| `GET /`              | The current week's board                           |
| `GET /week/{n}`      | Week `n`'s board                                   |
| `GET /week?date=`    | Redirect to the week of a date                     |
| `GET /calendar`      | One month of the week picker, as HTML              |
| `GET /b/{id}`        | A random board, from a printed QR code             |
| `GET /random`        | Redirect to the board of a random week             |
| `POST /random`       | The same, for the form of old pages                |
| `GET /print`         | The print tab: a spinner until the boards load     |
| `POST /print`        | Make the boards to print (Datastar SSE)            |
| `POST /api/feedback` | Store a suggestion, then send it to Discord        |
| `GET /static/*`      | The CSS, JS, fonts, the mklv-ui assets, the themes |
| `GET /favicon.svg`   | The key favicon of the default theme               |
| `GET /og.jpg`        | The link preview image                             |
| `GET /sitemap.xml`   | The sitemap: the home page only                    |
| `GET /health`        | Liveness, no database                              |

## Developing

```sh
mage ci:fix && mage ci:check # must print ALL GREEN
mage templ                   # after editing a .templ file
mage ui:check                # the browser checks, see below
```

Run it against a local Postgres with `db/schema.hcl` applied:

```sh
docker run -d --name kfbingo-pg -e POSTGRES_PASSWORD=bingo -e POSTGRES_DB=bingo \
  -p 127.0.0.1:55432:5432 postgres:17-alpine
docker exec kfbingo-pg psql -U postgres -d bingo -c 'CREATE SCHEMA keyforge_bingo'
docker run --rm --network host -v "$PWD/db:/db" arigaio/atlas schema apply \
  --url 'postgres://postgres:bingo@127.0.0.1:55432/bingo?sslmode=disable&search_path=keyforge_bingo' \
  --to file:///db/schema.hcl --auto-approve

echo '{"DATABASE_URL_TRANSACTION": "postgres://postgres:bingo@127.0.0.1:55432/bingo?sslmode=disable"}' > tmp/config.json
go run ./cmd/keyforge-bingo -secrets tmp/config.json
```

Then open <http://localhost:8080>. Add `BINGO_SUGGESTIONS_WEBHOOK_URL` to the
config file to post suggestions to Discord.

The `internal/store` tests and `mage ui:check` need no database setup. Each
run starts a throwaway Postgres in Docker with `db/schema.hcl` applied, and
removes it at the end (project-standards `testdb`). Docker must run. Without
Docker the store tests skip.

`mage ui:check` builds the site, starts it against that throwaway database,
and checks the pages in headless Chrome at a desk
width and a phone width, in dark and light mode. The screenshots go to
`tmp/ui`. Run it before you push a change to a page, the CSS or `bingo.js`.

## Spots

The spots are a Go literal in `internal/spots/data.go`. Give a new spot the
next ID and raise `highestID` in the spots test. Never delete or reuse an ID:
set `Retired: true` instead.

## License

Apache-2.0, with Datastar under the MIT License. See [LICENSE](LICENSE) and
[NOTICE](NOTICE).
