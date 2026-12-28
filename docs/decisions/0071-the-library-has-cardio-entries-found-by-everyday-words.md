# 0071 — The library has cardio entries, found by everyday words

- **Status:** accepted; adds fourteen library entries and ten equipment values (`1.3.0+2026-12-28`), and widens the matching of 0063 (design §5.5, §5.8, §7.2, §7.3, §7.4)
- **Date:** 2026-12-28
- **Context:**
  - Hewn tracks cardio as movements (0069), but the library had none. A ride had no family to substitute within, no equipment to filter by, and always became an unlinked movement.
  - Everyday words for cardio often share nothing with an entry's name: "airdyne", "erg", "cross trainer", "skipping". The mechanism of 0063 renames phrases by replacing substrings, so a "cycle" there would also change "bicycle".
- **Decision:**
  - **One pattern and one family, both `cardio`.** Any cardio activity can fill a cardio slot, so the existing search by family and `available_equipment` finds substitutes unchanged. `body_region` gains `cardio` too.
  - **Fourteen entries**, listed in `docs/movement-schema.md`. Each counts seconds, is bilateral, lists no muscles, so cardio never counts as lifting volume, and has an empty `client_demo`, as in 0066. Outdoor Run and Outdoor Walk need only `bodyweight`, so every gym supports them.
  - **Everyday words are whole words.** `everydayWords` renames one or two whole words of a query, compared singular, to the entry's own words. The query is still tried as typed and with 0063's phrases, so a reading only adds matches, and a user's own "Morning Jog" still matches "jog" in `list_movements`. The table holds only words that don't already begin a word of the name: "bike", "ride" and "walk" need no help.
  - **`Closest` measures each reading by its own length.** It asked for more than half of the words typed, which "Cross Trainer" can't meet once it reads as the one word Elliptical. It now asks for more than half of the words of the reading.
- **Consequences:**
  - A search by a strength pattern or family returns what it did. A query can gain a cardio entry whose name it begins: "row" also finds Rowing Machine, and "machine row" finds it first, as it has the fewest words.
  - "Romanian Deadlift", in an import or a recap, now has the library's RDLs as candidates. It had none, because it reads as the one word RDL.
  - Inflections outside the table, such as "running" and "jogging", still find nothing. A common name per entry (stress test item 7) remains the wider fix.
  - Nothing is linked automatically: a user's existing cardio movements stay unlinked until `link_movement`. No migration is needed.
  - The contract only gains enum values, and `TestToolContractsCompatible` passes against the untouched baseline.
- **Links:** issue #61; design §5.5, §5.8, §7.2, §7.3, §7.4; `docs/movement-schema.md` 1.3.0; decisions 0043, 0063, 0064, 0066, 0069; A91.
