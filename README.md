# keyforge-bingo

KeyForge Bingo at [bingo.keyforge.cards](https://bingo.keyforge.cards): a
weekly bingo board that players play and track on their phone.

This site replaces the ImageMagick generator in
[keyforge-scripts](https://github.com/dmikalova/keyforge-scripts). The plan is
in [docs/plan.md](docs/plan.md).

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

The `internal/store` tests run against that database when
`KEYFORGE_BINGO_TEST_DATABASE_URL` names it, and skip otherwise.

`mage ui:check` builds the site, starts it against the database in
`BINGO_TEST_DATABASE_URL`, and checks the pages in headless Chrome at a desk
width and a phone width, in dark and light mode. The screenshots go to
`tmp/ui`. Run it before you push a change to a page, the CSS or `bingo.js`.

## Spots

The spots are a Go literal in `internal/spots/data.go`. Give a new spot the
next ID and raise `highestID` in the spots test. Never delete or reuse an ID:
set `Retired: true` instead.

## License

Apache-2.0, with Datastar under the MIT License. See [LICENSE](LICENSE) and
[NOTICE](NOTICE).
