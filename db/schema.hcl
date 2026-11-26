schema "keyforge_bingo" {}

// One row per board: a week's board or a random board. The row keeps the
// whole layout, so a later change to the spot data does not change a board.
table "boards" {
  schema = schema.keyforge_bingo

  // "w<week>" for a week's board, or a random 8-letter ID.
  column "id" {
    type = text
    null = false
  }

  // The week number, from 1 for the week of 2018-11-12. Null for a random
  // board.
  column "week" {
    type = integer
    null = true
  }

  // The 36 spot IDs, row by row.
  column "spot_ids" {
    type = sql("integer[]")
    null = false
  }

  column "title_prefix" {
    type = text
    null = false
  }

  column "title_suffix" {
    type = text
    null = false
  }

  column "logo" {
    type = text
    null = false
  }

  // The order of the key colors: key n takes key_colors[n % 3].
  column "key_colors" {
    type = sql("text[]")
    null = false
  }

  column "created_at" {
    type    = timestamptz
    null    = false
    default = sql("now()")
  }

  primary_key {
    columns = [column.id]
  }

  index "boards_week_key" {
    unique  = true
    columns = [column.week]
  }

  check "boards_week_positive" {
    expr = "week IS NULL OR week >= 1"
  }

  check "boards_spot_count" {
    expr = "cardinality(spot_ids) = 36"
  }

  check "boards_key_count" {
    expr = "cardinality(key_colors) = 3"
  }
}

// Spot suggestions from the form. Read them in Supabase Studio.
table "suggestions" {
  schema = schema.keyforge_bingo

  column "id" {
    type = bigint
    null = false
    identity {
      generated = ALWAYS
    }
  }

  column "text" {
    type = text
    null = false
  }

  // The board the player was on, if any.
  column "board_id" {
    type = text
    null = true
  }

  column "created_at" {
    type    = timestamptz
    null    = false
    default = sql("now()")
  }

  // Set when Discord accepted the post. Null means the post failed or is
  // still in flight.
  column "discord_sent_at" {
    type = timestamptz
    null = true
  }

  primary_key {
    columns = [column.id]
  }

  check "suggestions_text_length" {
    expr = "char_length(text) BETWEEN 1 AND 1000"
  }
}
