# Plan: KeyForge Bingo on the web

This plan replaces the ImageMagick bingo generator in
[keyforge-scripts/bingo-generator](https://github.com/dmikalova/keyforge-scripts/tree/main/bingo-generator)
with a web site at `bingo.keyforge.cards`. Players play and track a board on
their phone.

## Goals

- Show one shared weekly board. A new week starts each Monday at midnight, local time.
- Show every past week, back to the week of 2018-11-15 (the KeyForge release).
- Let a player make a random board that has a shareable URL.
- Track the marked spots and the forged keys on the device of the player.
- Print boards for in-person events.
- Collect spot suggestions.

## Stack

- Go, templ and Datastar (project-standards: new services use this stack).
- Postgres schema `keyforge_bingo` on the mklv Supabase project. Atlas applies
  `db/schema.hcl` in CI.
- Cloud Run through the `cloud-run-app` module, with the same layout as
  keyfordle.

## Spots

- The spot data is a Go struct literal in `internal/spots`. Difficulty and
  category are typed constants, so the compiler checks them.
- Each spot has a permanent `ID`. Do not reuse an ID. Do not delete a spot.
  Set `Retired` instead. A test fails if an ID is reused or missing.
- A text edit changes the spot on old boards too, because the ID stays the
  same.
- A one-time conversion makes the Go file from `data.ts`. The conversion fixes
  the `impossibleible` typo.
- Spots have no release date. A past week can show a spot from a later set.
  This anachronism is accepted.

## Board rules

The rules are the same as in the old generator, with one change: the pick of
a spot.

- The board is 6x6.
- To pick a spot of a difficulty, pick a category at random first. Then pick
  a spot of that category. A category with many spots (the house matchups)
  gets the same share as a category with few spots. The old generator picked
  from all spots, so a house matchup was on every board.
- Each row has 2 easy, 2 medium, 1 hard and 1 free spot.
- The free spot of row `n` goes in column `n`. Then the rows are shuffled.
- A board has one impossible row (the hard spot becomes impossible) with a
  chance of 1 in 12.
- When a spot is picked, all other spots of its category leave the pool for
  that board.
- Each board has a random title ("The {prefix} {suffix}"), a random KeyForge
  logo and a random order of the 3 key colors.
- Random boards use the same rules as weekly boards. There is no difficulty
  option.

## Storage of boards

- Postgres stores every board: the 36 spot IDs, the title, the logo and the
  key order. A later change to the spot data does not change a stored board.
- The first request for a week makes the board for that week. The insert does
  nothing on conflict, then the app reads the stored row. No cron job is
  necessary.
- A past week gets its board the first time that someone opens it. The board
  uses the spot pool of that day.
- A random board gets a short ID when someone makes it. Random boards stay
  forever.
- A rate limit per IP address applies to random boards and to print.

## Weeks and URLs

- A week starts on Monday at midnight in the time zone of the player. The page
  writes the zone to the `tz` cookie. Without the cookie, the week starts on
  Monday at 00:00 UTC.
- Week 1 starts on Monday 2018-11-12. It contains 2018-11-15.

| Route            | Purpose                                              |
| ---------------- | ---------------------------------------------------- |
| `GET /`          | The board of the current week                        |
| `GET /week/{n}`  | The board of week `n`, with its date                 |
| `POST /random`   | Make a random board, then redirect to it             |
| `GET /b/{id}`    | A random board                                       |
| `GET /print`     | Print `count` new random boards                      |
| `POST /suggest`  | Store a suggestion and send it to Discord            |
| `GET /health`    | Liveness, no database                                |

The board page has previous and next arrows, a "This week" button and a
calendar. Each calendar row is one week. A row shows a played week as won or
in progress.

## Progress and keys

- The browser stores the marked spots in `localStorage`, keyed by board ID.
  The server does not store progress. Accounts come later.
- A board has 14 lines: 6 rows, 6 columns and 2 diagonals.
- The page detects complete lines automatically. There is no manual forge.
- The page always shows 3 key slots. Each complete line forges the next key,
  from left to right, in the key color order of the board.
- At 3 keys, the page shows "Vault unlocked" one time.
- After 3 keys, each new line adds a new key. The colors continue in the
  order of the board.

## Phone layout

- The 6x6 grid fills the width of the screen, to a maximum of about 720px.
- The text of a cell scales with container query units.
- On a phone, a tap opens a bottom sheet. The sheet shows the full text, the
  background and a Mark button.
- On a large screen, a tap marks the cell. A long press opens the sheet.
- The layout is a first version. Iterate on it with a local server.

## Look

- Font: TeutonFett.
- Gold cell borders.
- Spot backgrounds at 10% opacity.
- The key token art for the keys.
- The page colors come from the keyforge.cards themes of mklv-ui. The player
  picks a theme in the header. The choice is shared with the other
  keyforge.cards sites.
- The board cells stay paper, ink and gold in every theme. A marked cell uses
  the primary color of the theme.
- The rules text is in a "How to play" section that opens and closes.
- The binary embeds the images as WebP.

## Print

- A dialog asks for the number of boards (1 to 100) and the orientation.
- The print tab shows a spinner until the boards are ready, then prints.
- Each printed board is a new random board, so it has a URL.
- Landscape is the default and prints 2 boards on each page. Portrait prints
  1 board on each page.
- Each printed board has 3 grey key slots, the rules and a QR code that
  links to its URL.
- The board page also has print CSS.

## Suggestions

- A form stores each suggestion in the `keyforge_bingo.suggestions` table.
- After the insert, the app sends the suggestion to a Discord channel webhook.
  If the send fails, the app logs the error. The form still succeeds.
- The webhook URL is `BINGO_SUGGESTIONS_WEBHOOK_URL` in
  `infrastructure/secrets/discord.sops.json`.
- A honeypot field and a rate limit per IP address protect the form.
- There is no admin view. Read the table in Supabase Studio.

## Rollout

1. Make the `keyforge-bingo` repository in `infrastructure/github/dmikalova`.
2. Add the `gcp/apps/keyforge-bingo` stack in infrastructure, without the
   domain mapping.
3. Deploy. Validate the board on the `run.app` URL.
4. In one infrastructure change, remove `bingo` from the `keyforge-cards`
   subdomains and map `bingo.keyforge.cards` to `keyforge-bingo`.
5. Remove the bingo site from the `keyforge.cards` app. Add a link to bingo on
   the apex page.

## Cleanup

Do the cleanup after the new site is validated.

1. Make the `keyforge-amasser` repository and move `amasser` into it.
2. Remove `amasser` and `bingo-generator` from `keyforge-scripts`. Keep the
   other folders.
3. Keep the `amasser.keyforge.cards` landing page in `keyforge.cards`. Update
   its links to the new repository.
4. Update every reference to the old paths in the other repositories:
   - `infrastructure/github/dmikalova/main.tf`
   - The `keyforge.cards` README and tests
   - The diatom config in `dotfiles`
   - The amasser `manifest.json` and the store listings

## Later

- Accounts and synced progress, through the login service.
- An admin view for suggestions.
- A Discord bot, if one is made. Only the sender changes.
