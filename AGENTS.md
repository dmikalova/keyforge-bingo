# keyforge-bingo

Conventions for this repository. The vocabulary is in `CONTEXT.md`. The
README describes the board rules, the page, print and the suggestions. The
open work is in Notion, on the "Projects / KeyForge" page. Record new open
work there, not in a file in this repository.

## Validation

Run `mage ci:fix && mage ci:check` before calling work done. It must print
`ALL GREEN`. The build step also fails when a `.templ` file changed without
`mage templ`. Run `mage ui:check` before you push a change to a page, the
CSS or `bingo.js` (README: Developing). Check that the board renders real
spots, not only that the page loads.

A local `mage ui:check` sends no request to a live site. Chrome sends each
request to a keyforge.cards host to the guard in `uicheck/liveguard.go`. The
guard answers a stub URL, such as `/api/view` of login, and blocks every
other live request. A blocked request fails the check. A signed-out page
sends no request to `/api/me` of login, and the check fails if it does. Add a
stub in `accountStubs` for a new live URL of a page.

## Package layout

| Path                 | Role                                                        |
| -------------------- | ----------------------------------------------------------- |
| `cmd/keyforge-bingo` | The Cloud Run entrypoint: load, connect, serve              |
| `internal/spots`     | Every spot and the title words, as a Go literal             |
| `internal/spotgen`   | Makes spots from the card dataset for `mage spots:generate` |
| `internal/board`     | Board layout rules, weeks and board IDs                     |
| `internal/store`     | The Postgres queries                                        |
| `internal/server`    | The routes, the rate limits and the suggestion store        |
| `internal/web`       | templ pages, view models and the embedded static files      |
| `internal/config`    | Reading `/secrets/config.json` and validating it            |
| `db/schema.hcl`      | The Atlas schema that CI applies to Supabase                |
| `uicheck`            | The browser checks of `mage ui:check` (its own Go module)   |

## Rules

- **Spot IDs are permanent.** Stored boards refer to spots by ID. Never
  delete a spot or reuse an ID: set `Retired: true`. Raise `highestID` in
  `internal/spots/ids.go` when you add a spot.
- **Do not edit `internal/spots/generated.go`.** Run `mage spots:generate`.
  To change a generated spot, edit `internal/spotgen/overrides.go` and run
  it again. Plan: `docs/generated-spots.md`.
- **A stored board never changes.** The store keeps the whole layout. Do not
  derive a board from a seed.
- **The database decides the week's board.** A week is claimed with an insert
  that does nothing on conflict, then read back. Do not replace it with a read
  followed by a write.
- **Progress stays in the browser.** The board page keeps marks in
  `localStorage` through `internal/web/static/js/bingo.js`. The server never
  receives them. Signals that must stay local start with `_`, so Datastar
  does not send them with `@post`.
- **Shared images come from keyforge-data.** A spot background, a key or a
  logo maps to a bucket image in `internal/web/images.go`. Add a new shared
  image to keyforge-data `assets/` (its ADR 0010). Only an image that is
  bingo's own, such as `cool-moor`, goes in `static/img/bg`.
- **Commit the generated templ code.** Run `mage templ` after editing a
  `.templ` file.
- **The frame and the themes come from keyforge-ui and mklv-ui.** Do not
  add a header, a footer, a dialog of the frame or a theme file here.
  `web.Site` gets them from `kfui.NewSite`. Change the house themes in
  keyforge-ui, and the components in mklv-ui.
- **Use theme roles on the screen.** Do not set a screen color in `app.css`.
  Use a role, such as `var(--primary)`. Only a printed board keeps the paper,
  ink and gold of the old printed boards.
- **Every HTML page has a canonical link.** The page shell makes it from
  `web.Origin` and the `Path` of the page: the routed path and the query
  parameters that pick the page content. Never use `r.Host`. Only `/print` keeps parameters: `count` and
  `layout`. Drop all other parameters, such as `utm_source`. A week page and
  a random board page link to themselves. An error page has no canonical
  link.
- **robots.txt and the sitemap come from mklv-ui.** `robots.Handler` serves
  the shared policy with a `Sitemap:` line. `/sitemap.xml` lists only
  `https://bingo.keyforge.cards/`. It has no `lastmod`, because the site has
  no real date for the page content.
- **`/health` never touches the database.**
- **The Discord webhook URL is a credential.** It never appears in a log or an
  error.

## Talking to Supabase

The connection string is the transaction pooler on port 6543. That pooler
hands a different backend to each statement, so prepared statements do not
survive. `internal/store` sets `pgx.QueryExecModeSimpleProtocol` and zeroes
both caches. Do not remove those lines.

Migrations run in CI, not at boot. CI finds `db/schema.hcl`, reads
`DATABASE_URL_SESSION` from the `keyforge-bingo-config` secret and runs
`atlas schema apply` against the `keyforge_bingo` schema. It refuses to drop.
