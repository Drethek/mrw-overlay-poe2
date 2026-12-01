# Trial danger warnings

Press the Trial shortcut (Alt+W by default, Settings → Price check) in the
Trial of the Sekhemas or the Trial of Chaos. The app reads the game's screen
once with Windows OCR, finds the modifier names it knows and draws a
coloured border and label on each:

| Tier | Colour | Meant for |
| --- | --- | --- |
| `danger` | red | build-breakers: no Energy Shield, Armour or Evasion, no Honour recovery, less recovery, monsters always crit… |
| `caution` | yellow | worth a look, but rarely run-ending |
| `helpful` | green | strong Boons |
| `ignore` | none | not drawn |

A click, Escape, a second press or 30 seconds take the marks away. Nothing
watches the screen between presses.

## Where the code is

- `internal/overlay/data/trials.json`: the modifier list (embedded in the
  binary).
- `internal/overlay/trials.go`: OCR text normalisation, fuzzy name matching
  (two-line names, a trailing rank numeral, one misread letter in seven) and
  tier classification. Tests in `trials_test.go`.
- `internal/overlay/ocr_windows.go` `ReadClientText`: one capture of the
  game's client area, read by the same recognizer as the gem and Expedition
  reads.
- `internal/app/trial_service.go`: the shortcut, and the overlay window's
  lifecycle (copied from the Expedition labels).
- `frontend/src/TrialApp.svelte` draws the marks;
  `frontend/src/lib/TrialTiers.svelte` is the settings list.
- Settings: `trial_hotkey` and `trial_tiers` (only the modifiers the player
  changed, by id) in `overlay.json`.

## `trials.json` schema

```jsonc
{
  "version": 1,            // bump when the shape changes
  "patch": "0.5.5",        // game patch the list was taken for
  "updated": "2026-12-01", // when it was last refreshed
  "verified_in_game": false,
  "sources": { "sekhemas": "<url>", "chaos": "<url>" },
  "modifiers": [
    {
      "id": "sekhemas.worn_sandals", // stable: players' tier choices are saved by it
      "trial": "sekhemas",           // "sekhemas" | "chaos"
      "kind": "affliction",          // sekhemas: affliction | boon
                                     // chaos: debuff | monster | hazard | wager
      "name": "Worn Sandals",        // exactly as the game prints it (English)
      "rank": "minor",               // sekhemas: minor | major; chaos: numerals ("I-V") or ""
      "effect": "25% reduced Movement Speed", // short summary for the label
      "default": "danger",           // danger | caution | helpful | ignore
      "aliases": ["…"]               // optional: other spellings to match
    }
  ]
}
```

Matching uses `name` and `aliases` only. A Trial of Chaos name is listed once
per family ("Reduced Recovery"); the numeral shown in game ("III") is read
separately and shown on the label.

## Refreshing after a patch

1. Compare the in-game names with the list (or the sources above, poe2db,
   the patch notes). Add new modifiers, fix renamed ones (keep the old name
   in `aliases` for a while), and remove the ones the game dropped.
2. Never change an existing `id`: saved tier choices point at it. A new
   modifier gets a new `id` (`<trial>.<name in snake case>`).
3. Update `patch`, `updated` and, once someone has checked the names in
   game, `verified_in_game`.
4. Run `go test ./internal/overlay -run Trial`: it checks for duplicate ids,
   unknown tiers and two names that would read the same.

## Known limits

- English names only: a game client in another language is not matched yet.
- The 0.5.5 list was put together from community pages, not game files:
  Sekhemas names and effects from Game8, Trial of Chaos names from
  allthings.how's 0.5.5 list. Most Trial of Chaos hazard and wager effects
  were not given there, so their labels ask to check the in-game text.
  Effects are summaries, not the game's wording.
