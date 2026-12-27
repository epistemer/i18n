# ADR 0004: Plural rules and translation files

| | |
|---|---|
| Date | 2026-12-26; storage changed on 2026-12-27, while building M7.1 |
| Status | Accepted, with amendment I4 (interface §13) |
| Roadmap items | M7.1-M7.3 |
| Deciders | epistemer chose the scope and the order: plural forms, PO, XLIFF, and locked the API on 2026-12-26. The rest was decided by Claude; overturnable |

## Context

Interface §3.5, §5.4 and §8 say what a developer writes. This record holds what it
rests on: where the plural rules come from, how the forms are stored, and how
each format was checked with real tools. The checks used hand-written sample
files, unless they say otherwise.

## Decision

### Plural rules: a generated table, no dependency

The rules are generated from CLDR's `plurals.json` (`cldr-core`, pinned) into
`internal/plural`, which `Plural`, `po` and `xliff` share. `plurals.json` is
committed next to the generator with the Unicode License, so generating needs
no network, and CI regenerates and compares, as ADR 0001 does for protobuf.
The generator stops at a rule it can't read. The tests compare the result with
the sample numbers CLDR gives for each form, which the generator doesn't use.

`golang.org/x/text/feature/plural` was the alternative. At v0.45.0:

- it holds CLDR 32. CLDR 49 has since dropped Hebrew's `many`, so x/text picks
  `many` for 100 in Hebrew where today's rules say `other`;
- it brings ten packages into the core, which depends on bbolt and protobuf
  only (interface §2);
- it doesn't export which forms a language has, or examples of the numbers
  each is for. An editor page needs both.

CLDR 49 lists 225 locales with 39 distinct rule sets. Whole numbers need one
to six forms. Two groups need care:

- **Millions.** In br, ca, es, fr, gl, it, lld, pt, pt-PT, scn and vec, a
  category is used by whole numbers only at exact millions. Folding it into
  `other` keeps these languages at the forms PO tools give them: Poedit warns
  that a French file with three forms is "unusual". The cost is "1000000
  livres" where French wants "de livres".
- **No `other`.** In be, pl, ru and uk no whole number is `other`, so the form
  isn't asked for. `Other` stands for all the forms in several places
  (the catalog's `text`, `Entry.Text`, a call without a count), and there it's
  the last form the language has.

### Storage: one record per text, in a bucket next to today's

- `p:<code>` holds key → `Forms`, a protobuf record with all the forms of one
  translation. A lookup reads it, then `t:<code>` for a single text saved while
  the key was a plain one.
- **The design had one raw entry per form,** `<form>:<key>`, so that `T` still
  never decoded a message (D4). Its review found that this can't work with one
  `Get`: when the code's verbs change and one form no longer fits, `T` has to
  know about it while showing another, or a page mixes two languages by count.
  With one record `T` sees them all, a translation can't be half saved or half
  deleted, and the time is small: a plural text with six forms takes about 5 to
  8 µs, a plain one 1 to 1.5 µs. Plain texts are still raw.
- `Base` gains two fields, `forms` and `forms_set_unix`, next to what it says
  about the single text. An edit of one leaves the other's, so a rollback finds
  both as they were. `CatalogEntry` gains `forms`; its `text` holds the main
  form, which an older release shows for an orphan.
- `Set` on a key that was plural and is plain again leaves the forms in place.
  They show again if the key goes back, also over a single text saved in
  between: they're the better text for a count. `Reset` removes both.
- The store's `version` stays 1. An older release ignores `p:` buckets, as it
  ignores `unoffered` (implementation §2.1). Its `DeleteLocale` leaves one
  behind, so `CreateLocale` clears it.

### Formats: packages of this module

`po` and `xliff` need only the standard library, and a program that doesn't
import them doesn't link them. A nested module (ADR 0002) would only add a tag
to push. The core sees `Translations`, never a format.

### PO: what the tools do

| Checked | Result |
|---|---|
| `go-format` | A real flag: gettext knows it since 0.25 (May 2025). Go verbs in the wrong type are refused by `msgfmt -c` 1.0; reordering with `%[2]d` passes |
| `go-format` with plurals | `msgfmt -c` 1.0 refuses a form without the count, even for zero, one and two in Arabic. The same file with `c-format` passes. So plural entries carry no flag |
| The flag after an edit | Poedit 3.4.2 drops `go-format` from the entry on save. The reader relies on no flag but `fuzzy` |
| The export's time | `X-I18n-Exported` survives a save in Poedit 3.4.2 and in translate-toolkit 3.21.4 |
| Six Arabic forms | Poedit labels the fields with their numbers. `msgfmt -c` 0.21 and 1.0 pass |
| Missing forms | `msgfmt -c` refuses them, as `SetForms` does |
| A whole file | Checked again with the real writer: `msgfmt -c` 0.21 and 1.0 pass it; saved by Poedit 3.4.2, translate-toolkit 3.21.4, polib and `msgcat` 0.21 and 1.0, it reads back with nothing to save |
| Other tools' rules | Matching by sample numbers accepts 196 of the 200 rules in Poedit 3.10's table whose language CLDR lists, and 130 of 138 in translate-toolkit's. The rest really differ, such as Poedit's Hebrew, and would be refused |

### XLIFF: 2.0's core

| Version | Plurals | Why not |
|---|---|---|
| 1.2 | none; gettext's convention is a `group` with one unit per form | An older schema, with different elements. Added when someone needs it |
| **2.0** | none; the same `group` works | Picked. 2.1 (ISO 21720:2024) keeps this core and its namespace |
| 2.2 | the Plural, Gender and Select module (`pgs:switch`, `pgs:case`), a Committee Specification of March 2025 | Its published schema refuses its own `pgs:case` on `segment` ([issue 6](https://github.com/oasis-tcs/xliff-xliff/issues/6)), the repair is meant for 2.3, and Poedit's support is new in 3.10 |

- The writer's files validate against the TC's core schema, for every language
  CLDR lists (its 2.2 draft, with the namespace set to 2.0's: the 2.0 schema
  wasn't reachable from the test machine).
- Poedit 3.4.2 opens and saves it. It shows the verbs as `{%d}` and a stale
  text as "Needs work", and changes only the edited target. A file it saved reads
  back with nothing to save but that edit.
- translate-toolkit 3.21.4 reads and saves it, and it reads back the same way. It fills in a target without
  setting `state`, which is why a missing `state` counts as finished. Its plain
  text view leaves placeholders out, so a text edited there can lose a verb;
  the import refuses that text.

### Safe XML

`encoding/xml` never fetches anything and refuses entities it wasn't given, so
the usual entity attacks fail (checked with an internal and an external
entity). It has no limit of its own on depth or size when tokens are read one
by one, so the reader sets both, and refuses a `DOCTYPE` outright.

## Consequences

- The core gains no dependency. The generated table has to be refreshed when
  CLDR changes a language, and a language that gains a form makes its saved
  translations incomplete. They show their main form for the new one until
  edited.
- A French or Spanish text for exactly a million reads slightly wrong.
- PO can't tell an empty translation from a missing one, so hiding a text is
  done in the app and never by a file.
