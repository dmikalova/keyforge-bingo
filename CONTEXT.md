# Context

The vocabulary of this repository.

## Spot

One bingo square: a text, a difficulty, a category and an optional faded
background image. A spot has a permanent ID.

## Difficulty

How hard a spot is: free, easy, medium, hard or impossible.

## Category

A group of spots that must not share a board. When a board takes a spot, the
other spots of its category leave the pool for that board. A board picks a
category first, then a spot of that category.

## Retired spot

A spot that new boards never pick. It stays in the data so old boards still
render it.

## Board

A 6x6 grid of spot IDs, with a title, a logo and a key color order. The store
keeps every board whole.

## Layout

The random part of a board: the spot IDs, the title words, the logo and the
key color order.

## Week

Seven days by date, Monday to Sunday. Week 1 starts on 2018-11-12, the week
that KeyForge released. Each week has one board, which every player shares.

## Current week

The week that holds the player's local date. The page writes the browser's
IANA time zone name to the `tz` cookie, and the server takes the date from it.
Without a valid cookie, the date is the UTC date. So a new week starts at
Monday midnight in the player's zone. A week opens once its Monday has started
somewhere on Earth, at UTC+14. The server refuses a later week.

## Random board

A board that a player makes with "Random board" or "Print". Its ID is 8
letters, and its URL is `/b/<id>`.

## Line

A complete row, column or diagonal. A board has 14 lines.

## Key

A token under the board. Each line forges the next key, from left to right, in
the board's key color order. Three keys unlock the Vault. More lines add more
keys.

## Mark

A spot the player says they got. The browser stores marks per board. Free
spots start marked.

## Suggestion

Text from the Feedback dialog. The store keeps it with the board, and the
server posts it to a Discord channel webhook.

## Config secret

The single JSON object the `cloud-run-app` module mounts at
`/secrets/config.json`. It holds `DATABASE_URL_TRANSACTION` for the app,
`DATABASE_URL_SESSION` for CI's schema apply, and
`BINGO_SUGGESTIONS_WEBHOOK_URL`.
