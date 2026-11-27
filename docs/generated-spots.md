# Plan: Spots from the card data

Status: accepted. Do not run the generator until the dataset has all sets.

This plan makes spot families from the keyforge-data card dataset. Today all
574 spots are hand-written in `internal/spots/data.go`.

## Decisions

- A generator writes Go code. The generated code is committed and reviewed
  like other code. The site does not read the dataset at run time.
- The generator runs by hand first. Later, a weekly job opens a pull request
  when the dataset changed, and posts to Discord.
- The house matchups stay ordered. "Brobnar vs Dis" and "Dis vs Brobnar" are
  2 spots.
- A board picks a category first, then a spot of that category. Done:
  `board.take`. The share of boards with a house matchup went from 100% to
  48%.
- All the families in "Spot ideas" are wanted.
- A generated spot can show a crop of the card art as its background.

## The data

- The pointer `data/latest.json` in the public bucket
  `mklv-keyforge-cards-public` names the current dataset version file,
  `data/cards/<version>.json` (keyforge-data ADR 0007). The keyforge-data
  publisher writes both. The `card` package of keyforge-data has the types.
- `data.keyforge.cards` does not resolve yet (2026-11-26). The bucket files are
  live.
- Each card has: the house, the type, the traits, the power, the armor, the
  printed Æmber, the keywords with numbers, the ability triggers, the Enhance
  counts, the flags (`tokencreature`, `gigantic`, `eviltwin`, `skybeast`,
  `revenant`), the mentions, and the related threads.
- Each printing has: the set, the rarity, the anomaly flag, the image, the
  flavor text, and the artist.
- The dataset has no deck data. The full deck crawl is deferred (keyforge-data
  ADR 0003). Ideas that need deck data are in phase 2.

## Spot ideas

### Phase 1: card data only

| Family | Example text | Source | Difficulty rule |
| --- | --- | --- | --- |
| Named card | "Bad Penny in play" | cards, printings | By the rarity and the set count. See below. |
| House matchup | "Brobnar vs Dis matchup" | houses | Medium. |
| Deck with a house | "deck with Ekwidon" | houses | Easy. Hard for a house in 1 set. |
| Deck from a set | "deck from Grim Reminders" | sets | By the age of the set. |
| Set matchup | "Mass Mutation vs Dark Tidings matchup" | sets | Hard. |
| Trait count | "3 Giant trait cards in play" | traits | By the trait frequency. See below. |
| Card with 2 or 3 traits | "card with 3 traits in play" | traits | By the count of such cards. |
| Keyword creature | "Hazardous 4+ creature" | keywords | By the count of cards at that number. |
| Keyword count in play | "6+ Elusive creatures in play" | keywords | By the keyword frequency. |
| Ability trigger | "creature with an Omni ability" | abilities | By the trigger frequency. |
| Power and armor | "12+ power creature" | power, armor | Thresholds at percentiles. |
| Printed Æmber | "card with 3+ printed Æmber" | aember | By the count of cards. |
| Enhance | "card that enhances 4+ icons" | enhance | By the count of cards. |
| Card flags | "gigantic creature in play", "evil twin card" | flags | By the count of cards. |
| Houseless kinds | "skybeast card", "revenant card" | flags | By the count of cards. |
| Rarity | "special rarity card", "anomaly card" | printings | By the count of printings. |
| Card names a card | "card that names another card in play" | mentions | Medium. |
| Card family | "2 Horsemen in play" | related | Hard. |
| Artist | "card by Caravan Studio" | artist | By the count of printings. |

Notes:

- **Named card.** The text depends on the card type:
  - A creature, an artifact or an upgrade: "{card} in play".
  - An action: "{card} played".
  - The difficulty comes from the rarity of each printing and the number of
    sets that print the card. A first rule, to tune on the first run:
    - Common in 3 or more sets: Easy.
    - Common, or uncommon in 2 or more sets: Medium.
    - Rare, or uncommon in 1 set: Hard.
    - Special rarity, anomaly, or evil twin in 1 set: Impossible.
  - Reference cards (archon powers, prophecies, the tide) and token creatures
    have no named-card spot. Other families cover them.
  - The family has about 4000 spots. The category-first pick keeps its share
    of boards fair.
- **Trait frequency.** Count the printings of each trait. Give each printing a
  weight from its rarity, because a deck has more commons than rares. Put each
  trait in a band by its weighted count:
  - The top band: "3 X trait cards in play", Easy.
  - The middle band: "2 X trait cards in play", Medium.
  - The low band: "X trait card in play", Hard.
  - Traits on 1 or 2 cards: Impossible.
  - A trait can have a spot in more than one band. For example: Easy
    "1 Giant", Medium "3 Giant", Hard "5 Giant".
- **Categories.** Each family has one category for each difficulty, as the
  trait spots do today (`trait-easy`, `trait-medium`). A board can then have
  one named card of each difficulty, but not two of the same difficulty.

### Phase 2: deck data

These ideas need the full deck crawl.

- **Effective trait rates.** Use the real share of decks that have N cards of
  a trait. This replaces the rarity weights of phase 1.
- **Named card rates.** Use the real share of decks that have the card. This
  replaces the rarity and set count rule.
- **House trios.** "deck with Brobnar, Dis and Logos". Use only the trios that
  real decks have. Set the difficulty by the share of decks.
- **Deck features.** "4+ rares in a deck", "4+ copies of a card", "deck with
  a maverick". Set the thresholds from the deck distribution.

### Keep hand-written

These families need judgment. The generator does not touch them: social,
perspective, trap card, time rules, card text puns, game-warping artifact,
useless artifact.

## Card art backgrounds

- The card images are in the public bucket under `images/cards/`.
- The art box has a different place for each card type. Measure one crop box
  for each type (creature, artifact, action, upgrade, gigantic).
- Make a prototype first: crop with CSS `object-fit` and `object-position` on
  the full image. Use it to choose the crop boxes.
- Then the generator makes a small cropped WebP for each card that has a spot,
  and uploads it to `images/bingo/art/<card id>.webp` with an immutable cache
  header. A board then loads 36 small images, not 36 full cards. This matters
  for a print of 100 boards.
- The `Background` field of a spot takes the value `card:<card id>`. The view
  turns it into the bucket URL.

## Spot IDs

Boards store spot IDs. A generated spot must keep its ID for all time.

- Give each generated spot a key, for example `house-pair:brobnar:dis`,
  `trait:giant:3` or `card:bad-penny-shadows`.
- Keep a committed registry: `internal/spots/registry.json`, key to ID.
- Map the existing hand-written spots of a generated family into the
  registry. They keep their IDs.
- A new key gets the next free ID.
- A key that the generator no longer makes stays in the registry. Its spot
  becomes `Retired`.
- A test fails if a registry ID changes, if 2 keys share an ID, or if a
  generated spot has no registry entry.

## Overrides

A committed file `internal/spots/overrides.go` changes generated spots:

- Drop a key.
- Change the text of a key.
- Change the difficulty of a key.
- Pin the threshold of a family.

## The generator

- `mage spots:generate` reads `data/latest.json` and then the version file
  that it names. It writes `internal/spots/generated.go` and
  `internal/spots/registry.json`. It uploads the missing art crops.
- The output is deterministic: the same dataset gives the same file.
- The generated spots join the hand-written spots in `spots.All`.

## The weekly job

New sets come out a few times each year. The dataset changes after a crawl.

1. A GitHub Actions workflow runs each Sunday, before the Monday week starts.
   It can also run by hand (`workflow_dispatch`).
2. It runs `mage spots:generate` without the upload.
3. If the output changed, it opens a pull request assigned to `dmikalova`.
4. It posts the pull request link to Discord.

Open items for the job:

- The Discord webhook for the job. Use the maintenance channel webhook that
  keyforge-data uses. Add it as a GitHub Actions secret through the
  infrastructure repo.
- The art upload needs bucket write access. Run it from the generator on a
  local machine when the pull request merges, or give the workflow a
  workload identity.

## Steps

1. Done: pick a category first, then a spot.
2. Add the registry. Map the existing house, trait, keyword, rarity and
   upgrade spots into it.
3. Write `mage spots:generate` with the house matchup family only. Check that
   the output matches the 256 hand-written matchups and their IDs.
4. Add the named card family. Give the difficulty counts to the user for
   review.
5. Add the trait family with the rarity weights. Give the band thresholds to
   the user for review.
6. Add the other phase 1 families, one family per commit.
7. Prototype the card art crop. Then add the cropped WebP upload.
8. Add the weekly job and the Discord post.
9. After the deck crawl: phase 2.
