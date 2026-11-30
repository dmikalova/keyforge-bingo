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
  - An evil twin: "evil twin {card} in play". It is a separate spot from
    its normal card.
  - The key is the folded name (`card:alakas-brew`), so cards with one name
    in different houses are one spot. Example: Volax the skybeast and Volax
    the Saurian reprint. The key of an evil twin ends in `-eviltwin`.
  - The difficulty comes from the rarity of each printing and the number of
    sets that print the card, over all the cards of the spot:
    - Common in 3 or more sets: Easy.
    - Common in fewer sets, or uncommon in 2 or more sets: Medium.
    - Rare, or uncommon in 1 set: Hard.
    - Only special or anomaly printings, or an evil twin in 1 set:
      Impossible.
  - Reference cards (archon powers, prophecies, the tide) and token creatures
    have no named-card spot. Other families cover them.
  - Each difficulty has its own category (`named-card-easy` and so on).
- **Trait count.** The text is "N {trait} trait cards in play".
  - The weight of a trait is the sum over its printings of the rarity weight:
    common 1, uncommon 0.5, rare 0.2, special 0.1, anomaly 0.05. Token
    creatures and reference cards do not count.
  - The score of "N cards in play" is weight / N². The bands are: Easy 10
    and up, Medium 3 to 10, Hard 0.75 to 3, Impossible 0.1 to 0.75. Under
    0.1 there is no spot.
  - Each trait gets at most one spot in each band: the N from 1 to 6 with
    the score nearest the band center (20, 5.5, 1.5, 0.3). N is at most the
    number of cards with the trait.
  - Example: Giant (weight 121) gets Easy "3 Giant" and Medium "5 Giant".
    Dragon (weight 15) gets Easy 1, Medium 2, Hard 3 and Impossible 6.
  - The background is the image of the house with the most weight of the
    trait.
  - The spots use the trait categories (`trait-easy` and so on).
  - The family adopted 9 hand-written trait spots with the same text. The
    other 41 hand-written spots for one trait are retired. The 3 general
    trait spots stay (cards with 2 traits, a card with 3 traits, 6+
    creatures with one trait).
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

- Each generated spot has a `Key`, for example
  `house-matchup:brobnar:dis`, `trait:giant:3` or `card:bad-penny-shadows`.
  A hand-written spot has no key.
- `internal/spots/generated.go` is the record of the keys and their IDs.
  The generator reads it through `spots.All` before it writes it again.
- A key that is in `generated.go` keeps its ID.
- A spot keeps its old background when the family gives none. So an adopted
  hand-written spot keeps its image.
- A new key takes the ID of a hand-written spot with the same text and
  category. The generator moves that spot from `data.go` to `generated.go`.
  If the family gives the spot another difficulty or background, the run
  reports the key as changed.
- Any other new key gets the next free ID.
- A key that the generator no longer makes stays in `generated.go`, with
  `Retired: true`. If the key comes back, the spot is active again.
- `internal/spotgen` has the tests of these rules.

`TestIDsArePermanent` compares the IDs with `highestID` in
`internal/spots/ids.go`. The generator raises it when it adds spots. A person
raises it when they add a spot to `data.go`.

## Overrides

The file `internal/spotgen/overrides.go` holds the choices that the data
cannot make:

- `ExcludedHouses`: the houses that have no spots. Now Elders and Ironyx
  Rebels (8 cards each), and Keyraken (not the house of a player deck). The
  31 Keyraken matchups are retired.
- `RareHouses`: a matchup with one of these houses is impossible. Now none.
  Ouboros matchups are medium.
- `Dropped`: the keys that have no spot.
- `Texts`: a new text for a key.
- `Difficulties`: a new difficulty for a key.
- Later: the thresholds of a family.

## The generator

- `mage spots:generate` reads `data/latest.json` and then the version file
  that it names. Set `SPOTS_DATASET` to a file to read a dataset from disk.
- It writes `internal/spots/generated.go`, removes the adopted spots from
  `internal/spots/data.go`, and prints the keys that it added, changed,
  retired and revived. Then it runs `ci:fix`.
- The output is deterministic: the same dataset gives the same files. A
  second run with no new data changes nothing.
- Later, it uploads the missing art crops.
- There is no CI check for new data. The weekly job finds new data.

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
2. Done: the `Key` field, the `internal/spotgen` package and
   `mage spots:generate`.
3. Done: the house matchup family. It adopted the 256 hand-written matchups
   with their IDs. It made 2 matchups impossible that `data.go` had as
   medium: Unfathomable vs Keyraken and Unfathomable vs Ouboros. Every other
   Keyraken and Ouboros matchup was already impossible.
4. Done: the named card family. The generator raises `highestID` in
   `internal/spots/ids.go`. The first run (dataset c8981f9fb91a) added 2596
   spots: 293 easy, 1082 medium, 950 hard, 271 impossible. A board has about
   1.1 named cards.
5. Done: the trait family. The first run added 215 spots and adopted 9: 42
   easy, 62 medium, 69 hard, 51 impossible.
6. Add the other phase 1 families, one family per commit.
7. Prototype the card art crop. Then add the cropped WebP upload.
8. Add the weekly job and the Discord post.
9. After the deck crawl: phase 2.
