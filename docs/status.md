# Status log

Newest first. Every working session adds an entry: what landed, the decisions
taken for you, what's next, and what's waiting on you. The terms are in
[ownership.md](ownership.md).

## 2027-01-02: a numbered translation of an older text, and issue 31

- **Numbers of another list:** where a text got an argument in front of its others,
  a translation with `%[1]s` from before showed the new one in place of the old.
  *How it got in:* the fit rule asks which verbs each argument has, and an
  index was allowed to leave one out. That the numbers were those of another list
  was never written down, though the store has kept the text each override was
  made from since v0.1. *Why nothing caught it:* the tests of a changed text used
  overrides without indexes, which the count of arguments catches. *Now:* an
  override with an index has to come from a text with as many arguments
  (`numbered_test.go`, 12 pairs of texts, a region, a plural text, and the
  source locale's own edits). *What can't be told:* two arguments of one verb
  that change places. §5.2 says what to do then.
- **Issue 31,** three points from the review of M7: a source text hidden after an
  export, a region whose base language came to the source's own text, and the line
  of a bad escape in a PO file. *How they got in:* the empty text was taken back to
  the code's in the file and not in the store; `Change.Stale` was worked out from
  times, apart from `Entry.Stale`; and the PO reader checks a text once it has all its
  lines, and named the line where it stood by then. *Why nothing caught them:*
  the tests compared the two answers only where the source changed, and the one of
  the line asked for the line after the escape.
- **What changes for an app:** see the changelog. Numbered translations of
  texts whose arguments changed fall back until somebody has looked.
- **Next:** the release.
- **Waiting on you:** nothing; the rule in §5.2 is yours to overturn.

## 2026-12-28: the third, fourth and fifth looks at M7.3, by Gemini

Nothing here was released. Fifteen faults were real and are mended:

- **Typed verbs, ten of the fifteen:** `%-d`, `%[2d` and `%* items` were shown to
  people; `%02d` beside `%*d`, `%s` after a verb with an index, and "%discount" after
  a number printed an argument where none belongs; and two texts that nobody had
  touched came back marked. *How they got in:* `Read` tried to tell a typed verb
  from a percent sign. Five times it got a better rule for that, and each had its
  own holes, because the text alone doesn't say it. Now `Read` doesn't ask. `Write`
  makes a placeholder of each percent sign, as it does of each verb, so one in the
  text was typed, and a person looks. Some 230 lines of code went. *What it costs:* a
  translator who types "50%" in a text that has verbs gets it marked, and uses the
  source's placeholder, or saves it on the page of that text. *Why nothing caught it:* the tests held
  the mistakes somebody had thought of, and the fuzz test excused every text that
  shows a verb. It excuses nothing now, and any typed percent sign fails
  `TestRead_TypedPercent`.
- **Memory and time, four:** files of nothing but `%s`, or `<ph/>`, took up to 170
  times their size; a thousand typed placeholders before them took minutes; and a placeholder of 16 MB
  that is named 10,000 times was put together each time. *Why nothing caught it:*
  the test with large texts looked at the time only, and had each shape alone.
- **A placeholder's own text, one:** a percent sign in it that is no verb needs
  work now, and so does one that shows another argument's index, or nothing.
- **Seen in Poedit, before the push:** a percent sign shown as `%` is put by Poedit
  in the place of every percent sign of the text, those in its verbs too. It's
  shown as `%%`.

## 2026-12-28: the second look at the mends, by Gemini

Nothing here was released. M7.1 and M7.2 were clean. In M7.3 six faults were real
and are mended:

- **Typed verbs, four times over:** `%[1]s` and `%s` typed for two arguments
  printed the first one twice; `%[2].2f`, which `fmt` can't read, and a mistyped
  count beside "One book" were shown to people; and a verb split over two
  placeholders at the end of a text put arguments in another's place. *How it got
  in:* the last mend took each case that was found, and had no rule for the rest.
  The rule now: what's typed is a placeholder, or plain text that can't be meant
  for one, or a person has to look. *Why nothing caught it:* the tests held the
  cases somebody had thought of, and the fuzz test starts from files that `Write`
  made, which have no typing in them. `TestRead_TypedVerbs` now types and moves at
  random, 40,000 times, and compares what is printed with what was put where. It
  found one more.
- **Time, and memory, by the square of the size:** looking for the text of a
  placeholder that has only its id, and a placeholder of very many verbs. One that
  repeats its id could also make a huge text of a small file: each id now counts
  once. *Why nothing caught it:* the test with large texts had none of this shape.
- **Later points taken along:** "100%er" and "50%off" beside a placeholder that's
  left out stay as they are, and a tool's own "50% off" makes no format of a text.

## 2026-12-28: the review of M7.3, by Gemini

Nothing here was released. Five faults were real and are mended:

- **A verb typed as text** passed the check and was shown to people in two
  cases: `%d` in the place of "One book", and a mistyped one where another
  placeholder had moved. *How it got in:* `Read` made a percent sign of all it
  didn't know, and `Set` takes a percent sign. *Why nothing caught it:* two tests
  asserted it, with "and the import refuses it" in mind, and none imported it.
- **An argument in another's place:** a placeholder that repeats an argument
  didn't say which, and a tool's own placeholder in the source made `Read`
  forget what the others stand for. *Why nothing caught it:* the tests moved the
  source's own placeholders only.
- **Time by the square of the size,** for very many placeholders with as many
  percent signs. The same gap in the tests as for PO, and now a test like it.
- **Later points taken along:** a group known by its id, segments that are far
  apart in `order`, a copied space in an untranslated unit, a width or precision
  that the translator changed, and the note of a text from before its key had
  forms, for a source language without `other`.

## 2026-12-28: the reviews of M7.1 and M7.2, by Gemini

Nothing here was released. Nine faults were real and are mended:

- **Plural texts:** `Load` took `%*d`, `%T`, `%c`, `%q` and `%U` as showing the
  count. *How it got in:* the check listed the verbs `fmt` takes for a whole
  number, and what matters is which of them tell two numbers apart.
  *Why nothing caught it:* the fuzz test asked the same question as the check.
  It now formats two numbers and compares.
- **Wrong marks:** `Stale` was missing when a hidden English text was shown
  again, when a regional file had no time, and when a key changed its kind in a
  language with one form. *Why nothing caught it:* each was tested alone, and
  these need two changes at once.
- **PO's rule:** a file whose header counts fewer forms than its entries have
  was read, and the rest dropped; and Cornish has numbers above 40,000 that
  weren't tried. *Why nothing caught it:* a test asserted the first. The tests
  used rules with other forms, never a header that contradicts its file.
- **Time by the square of the size:** a text on very many lines, and an argument
  index without its `]`. *Why nothing caught it:* fuzzing tries small inputs.
  Both have a test with a large one.
- **Later points taken along:** `Reset` of a plural text, a base record made for
  the forms alone, `\x` escapes and letters split over two strings, more
  spellings of the charset, strings after `#|` and `#~`, and an export time that
  is still to come.

## 2026-12-27: XLIFF files (M7.3, v0.10.0)

- **Landed:** the package `xliff`, as locked. Its files validate against the
  core schema for every language, come back from Poedit and translate-toolkit
  with nothing to save, and a placeholder that a translator moved gets its
  explicit index.
- **Settled while building** (interface §8.8): a unit that's cut into segments
  and only partly translated needs work; a verb that a translator typed in place
  of moving its placeholder is read as the placeholder; and when a unit may show
  the main source form in place of its own, the import doesn't compare that form.
- **M7 is complete.** What it leaves out (XLIFF 1.2, 2.2's plural module, CSV,
  JSON) is in the roadmap's Later list.
- **Next:** the three releases in order: v0.8.0, v0.9.0, v0.10.0.
- **Waiting on you:** nothing.

## 2026-12-27: export, import and PO files (M7.2, v0.9.0)

- **Landed:** `Export`, `Preview`, `Import` and the package `po`, as locked,
  with `Unit.Hidden`. A file written by it passes `msgfmt -c` 0.21 and 1.0, and
  comes back from Poedit, translate-toolkit, polib and `msgcat` with nothing to
  save.
- **Settled while building** (interface §8.6): a conflict that's overwritten by
  name is reported as edited, so what's left under conflicts is what wasn't
  saved; an edit in the very second of the export counts as after it; and a file
  without a `Language` is refused.
- **Moved:** the readers of formatting verbs and language codes are internal
  packages now, because `po` needs them. They do what they did.
- **Next:** the release, then XLIFF (M7.3).
- **Waiting on you:** nothing.

## 2026-12-27: plural texts built (M7.1, v0.8.0)

- **Landed:** `Plural`, `Forms`, `Counted`, `SetForms`, `FormsOf`, `ErrForms`
  and `Entry.Stale` as locked, with the rules of all 225 locales CLDR lists.
  Checked with CLDR's own sample numbers, with a key that goes from `Key` to
  `Plural`, back and forward again, and by fuzzing the fit rule against `fmt`.
- **Settled from the design's review** ([issue 27](https://github.com/epistemer/i18n/issues/27)),
  in interface §3.5, §5.4 and §8 for what's built and in §14 for the files.
- **Decided for you:** a translation's forms are stored as one record, where
  the design had an entry for each. That's what keeps a page from mixing two
  languages when one form stops fitting ([ADR 0004](adr/0004-plurals-and-files.md)).
- **Decided by you:** an exported text says when it was hidden on purpose
  (`Unit.Hidden`, 2026-12-27). It comes with `Export`.
- **Next:** a review by the other model family, the release, then PO (M7.2).
- **Waiting on you:** nothing.

## 2026-12-26: "50% off" can be translated (v0.7.1)

- **The bug:** `Set` refused "50% Rabatt" for "50% off" with `ErrFormat`.
  `fmt` reads `% o`, a verb with a space flag, in the English. Nine common
  shapes were tried; eight were refused, "Save 10%!" and "(100%)" among them.
  A white-label edit of such an English text was refused too.
- **Where else:** `Entry.Misfit`, `Load`'s warning and the fallback texts in
  `Search` read texts the same way, and are fixed. `T` was right: it doesn't
  format without arguments, and with them it checks the whole text. The
  `labels` generator copies the text and reads no verbs.
- **How it got in:** M1.1's parser copies `fmt`, which only ever runs on texts
  that are formats. `Set` runs on every text, and nothing told the two apart.
  Interface §5.2 said "when the code's text has verbs" without saying what
  counts as one.
- **Why nothing caught it:** the regression test for a percent sign, from an
  app's bug, translates a text whose English has none. `FuzzFit` checks the
  other direction only: that what fits formats cleanly, not that what a
  translator writes is accepted. The skill called `50%` safe, which is true of
  showing it and wasn't of translating it.
- **What catches it now:** `percent_test.go` saves, lists, shows and reloads a
  translation for each of the nine shapes, and holds the real formats to the
  old rule.
- **Next:** a review by the other model family, then the release.
- **Waiting on you:** nothing.

## 2026-12-26: plural texts, PO and XLIFF designed and locked (amendment I4)

- **Asked by you:** plural forms, then PO, then XLIFF, as one design you see
  before any code. Not a priority.
- **Landed:** the design only. [Interface §13](interface.md#13-amendments)
  has the API and a sample of each file, [ADR 0004](adr/0004-plurals-and-files.md)
  the choices and what the tools did with sample files, and the roadmap has
  M7. Its "JSON first" is gone: PO comes first.
- **Decided by you:** §14 is locked as written.
- **Next:** a design review by the other model family, then the merge. M7
  isn't started: other neozp work goes first.
- **Waiting on you:** nothing.

## 2026-12-22: `With` brought up to date (v0.7.0)

- **Landed:** main merged into pull request 16, which had waited since
  2026-12-11; the `i18n` skill now covers `With`; and the version is v0.7.0,
  because offered locales took v0.6.0. The code of `With` didn't change.
- **Reviewed** by the other model family on 2026-12-22, which the entry of
  2026-12-11 below still owed: no findings.
- **Next:** the release.
- **Waiting on you:** nothing.

## 2026-12-22: no Arabic written in the repository

- **Asked by you:** no Arabic letter in the code, and the English written
  beside one goes with it (2026-12-22).
- **Landed:** 97 lines. Tests take their text in Arabic letters from
  `internal/testtext`, which makes it from another text and keeps the
  formatting verbs. The README, the package's examples and the skill show a
  French translation; the README's output is from a real run.
- **How it got in:** each test that needed a second language wrote some by
  hand, and nothing looked for it. neozp's `tools/agents/check` has that
  check now.
- No change to the exported API.

## 2026-12-22: offered locales, issue 18 (v0.6.0)

- **Asked for in** [issue 18](https://github.com/epistemer/i18n/issues/18): a
  shop's staff translate a new language over a few days, and visitors got it
  from the moment it was created.
- **Decided by you:** the issue's API as written, `SetOffered` and `Offered`,
  with `ErrDefaultLocale` for the default locale.
- **Landed:** both methods; `Middleware`, `Match`, `ParseAcceptLanguage`,
  `Cookie` and `SetCookie` go by them; interface §6.4 and the amendment log,
  implementation §2.1, the README, the CHANGELOG (under "Unreleased") and the
  `i18n` skill. The mark is a bucket of its own, `unoffered`, and the layout
  version stays 1. Checked with v0.5.0's own code: a file it wrote reads as
  all offered, it opens a file with marks, and its `UpdateLocale` keeps them.
- **Decided for you:**
  - The new error's key (`errors.i18n.default_locale`), text and kind
    (`conflict`).
  - `SetOffered` gives `ErrUnknownLocale` for an invalid code, because the
    issue lists only two errors.
  - `Codes(ctx)` still lists every locale: the issue leaves everything it
    doesn't name as it was. So a language picker built on `Codes(ctx)`, as
    this repository's skill used to suggest, shows a language that visitors
    can't choose yet. Build it on `Offered()`.
- **Next:** the review by the other model family, then the release. Pull
  request 16 (`With`) plans v0.6.0, so no version is named here.
- **Waiting on you:** nothing.

## 2026-12-16: project skills for Claude and Gemini (docs and CI only)

- **Asked by you:** "Add skills to the repos" (2026-12-16): the neozp skills
  lived only in `~/.claude/skills` on one computer, so cloud sessions and agy
  never loaded them.
- **Landed:** `.claude/skills/i18n/SKILL.md`, brought up to this repository's
  current release, plus neozp's design rules (`.claude/skills/neozp/`,
  vendored from epistemer/neozp); identical copies in `.agents/skills/` for
  agy; `AGENTS.md` with a Skills section, which `CLAUDE.md` and
  `GEMINI.md` import; a `Skills` CI job running neozp's `tools/agents/check`
  (copies identical, the skill changed with the API, release tags listed).
- **Next:** update the skill in the same pull request as any public API
  change.

## 2026-12-11: `With`, amendment I3 (planned as v0.6.0)

- **Asked for by you:** a component that takes a `Ter` couldn't be given a
  key whose text needs arguments, so code wrote
  `Success(i18n.Static(L10nReviewed.T(ctx, n)))`. That pattern appears 8
  times in the example app, and ui hand-wrote `pagerLabel` for the same job.
- **Decided by you (2026-12-11):**
  - `With` lives on what `Key` returns, which is now `*Translatable`,
    not in the `Ter` or `TKer` interfaces. Those are implemented in
    errors, ui, handlers, auth and models, and would all have broken.
  - It returns a `Ter`. A `TKer` would have let handlers' flash keep the key
    and drop the arguments.
  - One `With`, which ignores arguments given at render time. Your four
    modes (append, prepend, override, default) are on the roadmap's Later
    list until a caller needs one.
- **Landed:** `Translatable` and its `With`, the package function
  `With(t, args...)`, tests in two locales, a godoc example, amendment I3 in
  interface §3.2 and §13, the README, the CHANGELOG and the `i18n` skill.
  Every neozp module that requires i18n builds and vets against it (errors,
  models, handlers, ui, auth, messages, the example app, cfgx's backend
  example), and the example's `talks.go` compiles with `L10nReviewed.With(n)`.
- **Reviewed:** not cross-family this time. Every Gemini tier and agy's
  Orchestrator were in quota cooldown for about 70 hours, so the advisor
  reviewed it. I fixed all three of its findings:
  - The docs no longer say `With` binds arguments to a declared error:
    `errors.Def` ignores its arguments, so `With` documents that it hands
    the arguments to the wrapped `T`.
  - A nil `*Translatable` (a map miss) now gives a nil `Ter` instead of one
    that panics when it renders.
  - The redirect path is verified, not just compiled. In an overlay test
    in handlers, a bound label added in another language shows in it on the
    next request, and the English one reads "Welcome Order".

  The test suites of errors, models, handlers and ui (32 packages) pass
  against this branch.
- **Next:** follow-ups in other repos. The example drops its 8
  `i18n.Static(L10nX.T(…))` sites; ui replaces `pagerLabel`. Optionally,
  handlers' flash learns to keep a bound message's key and arguments, so it
  renders in the next page's locale.
- **Waiting on you:** nothing.

## 2026-12-02: `ErrUnknownLocale` is public, amendment I2 (v0.5.0)

- **Asked for by** Confab's finding F35: `Translator.Locale` reports a missing
  locale with a bool, and an app that returned `ErrUnknownLocale` showed a
  500, so Confab declared its own error.
- **Decided by you:** neozp D13 (2026-12-02), the default: the variable
  becomes a public error with its own key, mapped to 404; `Locale` keeps
  `(Locale, bool)`.
- **Landed:** `ErrUnknownLocale` implements `TKer` and `Kind() string` with the
  key `errors.i18n.no_locale` (no argument, "that language isn't available",
  `not_found`); interface §8.5, the amendment log, CHANGELOG v0.5.0, the
  roadmap and the `i18n` skill say so. `errors.Is`, `errors.Unwrap` and every
  `Error()` are unchanged; the `Translator`'s own errors still carry the code
  under `errors.i18n.unknown_locale`. errors needs no change: `errors.T`,
  `Public` and `KindOf` work on it, bare or wrapped (checked against errors
  v0.2.0).
- **Waiting on you:** nothing.

## 2026-11-24: public errors, amendment I1 (v0.4.0)

- **Asked for by** Confab's finding F29. `/admin/translations/xx` answered
  500 "something went wrong", and a translation that dropped a `%d` was
  refused without saying why. i18n can't import errors, which imports i18n.
- **Decided by you:** the direction ("I1 yes, structurally"), then the draft
  locked as written on 2026-11-24, all four questions on their defaults
  (relayed through the Confab session). All six errors are public, each
  message carries its detail, keys are `errors.i18n.<name>` with the §8.5
  table's texts and kinds, and errors gets amendment E1 (`KindOf` reads
  `Kind() string`). D11 changes from "out of scope" to this.
- **Landed:** every error the `Translator` returns is an unexported
  `pubError`. It implements `TKer` and `Kind() string`, `Unwrap` returns the
  variable, and `Error()` is unchanged byte for byte. Six keys are
  registered by i18n with errors' meta. `formatVerbs` lists the code text's
  verbs for `ErrFormat`. Gemini 4 Hydrogen (High) wrote it from a brief
  (about 223k tokens), because Argon is cooling down until about
  2026-11-28. Claude reviewed it.
- **Reviewed:** Gemini 4 Hydrogen (High), about 173k tokens, with errors'
  E1, in a scratch folder holding the diffs and spec excerpts. No critical
  or major findings, and four minor ones:
  - `Load`'s invalid-source error stays a public error itself, as the spec
    says. Claude had reverted it to a plain `fmt.Errorf` wrap, and restored
    it.
  - A code text `fmt` can't parse (`%d of %*`) left `ErrFormat`'s argument
    empty, so it now falls back to the code text. Recorded as a
    clarification in §8.5 and §13.
  - Each kind is now written once.
  - The suggested tests were added where they test something new.
  An end-to-end check against errors' branch gave 404 "there's no locale
  with the code xx", 400 naming `%d`, and 409.
- **Decided for you:** that fallback. Also, the T argument of
  `Cookie("DE")` is the canonical `de`, while `Error()` keeps `"DE"` as
  before.
- **Released:** [PR #13](https://github.com/epistemer/i18n/pull/13) merged
  on green (12 of 12 checks), and `v0.4.0` tagged, with errors `v0.2.0`
  ([epistemer/errors#4](https://github.com/epistemer/errors/pull/4)). A
  module that requires only the two tags, through proxy.golang.org, gets
  404 "there's no locale with the code xx" from `errors.T` and `KindOf`.
- **Waiting on you:** nothing.

## 2026-11-15: a unique protobuf file path, v0.3.1

- **Asked for by** auth's M1.3: its tests panicked because auth and i18n both
  registered a protobuf file named `records.proto`, and protobuf-go keeps one
  registry of file paths per process. auth renamed its file; i18n shouldn't
  rely on others avoiding the name.
- **Landed** ([PR #12](https://github.com/epistemer/i18n/pull/12)): `internal/storepb/records.proto`
  is now `i18n_records.proto`, regenerated with protoc 3.21.12 and the pinned
  protoc-gen-go v1.36.12. The `go:generate` directive names the new file; the
  drift check is unchanged and passes locally. The proto package, messages
  and wire format are unchanged, so existing bbolt files read as before.
  ADR 0001 records the naming rule and the rename; implementation.md follows.
- **Tests:** `TestRegisteredPathIsUnique` looks up `i18n.store.v1.LocaleRecord`
  in the global registry and fails if its file is the bare `records.proto`
  or doesn't name i18n. It failed before the rename.
- **Reviewed:** [review 0010](reviews/0010-gemini-proto-path-review.md),
  Gemini 3.8 Flash (High) through the agy CLI (its MCP server didn't
  connect), a few thousand tokens: no findings.
- **Decided for you:** the `i18n_` prefix, matching auth's `auth_records.proto`.
- **Released:** [PR #12](https://github.com/epistemer/i18n/pull/12) merged
  on green (12 of 12 checks), `v0.3.1` tagged. Through proxy.golang.org, a
  module that requires only `v0.3.1` registers its own `records.proto`
  beside i18n's `i18n_records.proto` without a collision.
- **Waiting on you:** nothing.

## 2026-11-14: label arguments, v0.3.0

- **Asked for by** the errors package (its interface §9): a label passed as
  an argument to `T` should show in the request's locale, not as a struct
  dump.
- **Landed on branch `ter-args`:** `resolveCtx` renders every `Ter` argument
  with the same context before `T` opens its read transaction, and formats
  the text after it, so no argument's code runs inside a bbolt transaction.
  Interface §5.2 gains the rule and §13 records it; implementation §4,
  README, CHANGELOG (v0.3.0) and the skill are updated. No new exported API.
- **Tests:** a label argument in the locale and, without a translator, in
  the code's text; nested labels in the locale; mixed arguments with the
  caller's slice untouched; `Ter` beats `error`; nil labels;
  `TestArgs_OutsideTransaction` (a `Ter` and a `Stringer` that force bbolt
  to remap), each shown to fail when its rendering is moved inside the
  `View`; `TestArgs_Stress` with concurrent `Set`s and `Reset`s, 10 minutes
  clean under `-race` (`I18N_STRESS=10m`). The fit tests are unchanged.
- **Reviewed:** [review 0009](reviews/0009-gemini-label-args-review.md),
  Gemini 4 Hydrogen (High), about 70k tokens, since every Argon tier was out
  of quota. It caught that formatting still ran inside the transaction.
- **Decided for you:** `Ter` wins over `error`, `Stringer` and `Formatter`;
  a nil pointer or `Tfunc` label renders as `<nil>`.
- **Decided by you:** the §5.2 amendment, approved on 2026-11-14.
- **Released:** [PR #11](https://github.com/epistemer/i18n/pull/11) merged,
  `v0.3.0` tagged. Through proxy.golang.org, an empty module that requires
  only `v0.3.0` prints `Hello Server` for `hello.T(ctx, server)`.
- **Waiting on you:** nothing.

## 2026-11-13: M6.4, v0.2.0

- **Landed:**
  - **M6.4** ([PR #10](https://github.com/epistemer/i18n/pull/10)):
    - Interface §2 says where the generator lives.
    - The new §3.4 describes what it writes and what it refuses.
    - §11 keeps only reading an app's schema out of scope.
    - The README has a "Generated labels" section, and the CHANGELOG
      covers v0.2.0.
    - `labels/` and `examples/basic` require genx `v0.1.0`.
  - **`v0.2.0`** is tagged. The done-when holds: in a fresh app that
    requires only i18n, `go get github.com/epistemer/i18n@v0.2.0` worked
    through the module proxy, and genx `v0.1.0` found the generator, wrote
    `zz_ui_i18n.go`, and `genx check` passed.
- **Decided for you:** nothing new.
- **Next:** the roadmap's "Later" items, as neozp needs them. The models
  package on sqlc, genx's next item, will be the generator's second
  producer.
- **Waiting on you:** nothing.

## 2026-11-13: M6.1–M6.3, the labels generator through genx

- **Landed:**
  - **M6.1, M6.2** ([PR #8](https://github.com/epistemer/i18n/pull/8)):
    `genx.meta.yaml` and `labels.go.tmpl` in the root package directory,
    where genx ADR 0003 puts generators so `go mod vendor` keeps them. The
    query refuses one key with two texts, a var or path twice in a package,
    and one directory with two package names, naming the producers. Tests
    live in the nested module `labels/` (genx's `genxtest.Render`), so the
    core never requires genx. The labels of cfgx's backend example render to
    the same 117 lines of declarations as the file `App.I18n()` wrote.
  - **M6.3** ([PR #9](https://github.com/epistemer/i18n/pull/9)):
    `examples/basic` generates through genx: cfgx's `App.Labels()` writes
    the labels, this generator writes the Go. Its test fails on a stale
    labels file, and the e2e test translates a settings label.
- **Reviewed:** Gemini 3.8 Flash (High), about 228k tokens; 2 of 6
  findings taken, the rest already handled by genx or by ADR 0003's own
  template.
- **Found:** genx passed `go generate`'s `GOPACKAGE` to cfgx, which then
  wrote `zz_main.go`; fixed in genx `v0.1.0-rc.3`.
- **Decided for you:** the nested test module is called `labels`.
- **Next:** M6.4 (interface §2 and §11, README, CHANGELOG, `v0.2.0`) once
  genx tags `v0.1.0`.
- **Waiting on you:** nothing.

## 2026-11-13: the labels generator (ADR 0003); design only

- **Landed:** design records, no code:
  [ADR 0003](adr/0003-labels-generator.md), the amendment in interface §13
  with notes in §2 and §11, roadmap milestone M6 under a new v0.2.0, and a
  line in implementation §1. They are in
  [PR #7](https://github.com/epistemer/i18n/pull/7), which is open and not
  merged: a change of scope is yours to approve.
- **Asked by you:** a second, critical look at the generation pipeline you
  proposed for neozp (generators publish metadata, other packages ship
  declarative generators over it, a driver runs them), and then the records
  for it here and in cfgx.
- **Decided by you:** the direction. It replaces the rule in interface §2
  that each generator writes its own `i18n.Key` calls, which cfgx's
  `App.I18n()` followed.
- **Decided for you, overturnable:**
  - i18n ships one generator, `labels`, as a metafile and a template. No Go
    package, no command, no new dependency.
  - It writes `zz_<package>_i18n.go` with the same names cfgx's `App.I18n()`
    wrote, so moving over changes only comments.
  - It checks what no single producer can see: one key with two texts
    across the app, and a variable or a path declared twice in a package.
  - `labels/v1` belongs to the driver's documents, not to i18n.
  - `meta` bytes for labels wait for the routes generator.
- **Checked:** a prototype (one jq query, one Go template; both are in the
  ADR) rendered the 62 labels of cfgx's backend example with the same 117
  lines of declarations as cfgx's file. It also merged two files for one
  package and stopped on both checks.
- **Not reviewed yet:** this session ran in Claude's cloud workspace, which
  can't reach agy, so Gemini hasn't seen the ADR. The PR is the place for
  that review.
- **Next:** nothing in i18n until the driver freezes its metafile format
  (genx roadmap M1.6); then M6.1.
- **Waiting on you:**
  - the PR;
  - earlier: deleting the merged branches.

## 2026-11-12: a skill for using i18n

- **Landed:** a global Claude Code skill, `~/.claude/skills/i18n/`, like
  cfgx's. `SKILL.md` covers the model, the workflow for a new text, key
  naming, the rules, locales, use outside requests, an admin page, tests and
  gotchas. `reference.md` lists every identifier. Every API claim in it was
  compiled against v0.1.0 from the module proxy. Your global CLAUDE.md points
  to it.
- **Corrected:** the previous entry asked whether to move an existing
  app onto the library. That's out of scope: neozp is built from scratch.
- **Next:** unchanged. The Argon (High) whole-repo review once its quota
  returns, then the roadmap's "Later" list.
- **Waiting on you:** nothing beyond deleting the merged branches.

## 2026-11-12: M2–M5, v0.1.0 released

- **Landed:**
  - **M2** ([PR #3](https://github.com/epistemer/i18n/pull/3)): locale
    management, `Set`, `Reset`, `Search`, orphans. The four regression
    tests pass. `Search` over 1,850 keys takes about 3.6 ms.
  - **M3** ([PR #4](https://github.com/epistemer/i18n/pull/4)): the
    middleware (one read per request, `Vary` whenever the header takes part)
    and the cookie helpers.
  - **M4** ([PR #5](https://github.com/epistemer/i18n/pull/5)): `i18nschema`
    as its own module ([ADR 0002](adr/0002-nested-modules.md)), `i18ntest`,
    and `examples/basic`. The example's end-to-end test changes the default
    locale at runtime through cfgx's store.
  - **M5** ([PR #6](https://github.com/epistemer/i18n/pull/6)): godoc
    examples, a README whose quickstart was run for real,
    [api-review.md](api-review.md), and the CHANGELOG.
  - **v0.1.0** is tagged, with `i18nschema/v0.1.0`. Both resolve through
    proxy.golang.org: `go get github.com/epistemer/i18n@v0.1.0` in an empty
    module builds and runs.
- **Reviewed:**
  - [0005](reviews/0005-gemini-m2-review.md): Flash (High), about 382k
    tokens.
  - [0006](reviews/0006-gemini-m3-review.md): Flash (High), about 307k.
  - [0007](reviews/0007-gemini-m4-review.md): Flash (High), about 341k.
  - [0008](reviews/0008-gemini-m5-review.md): Flash (Medium), about 311k.
  - Gemini also wrote M2.1 (Flash High, about 205k), which I reviewed.
  - Across the session, Gemini spent about 3.1M tokens on Flash models;
    Argon was out of quota throughout.
  - The catches that mattered:
    - `Prune` before `Load` could delete a key that came back;
    - `Vary` was missing when the store read failed;
    - the first quickstart reseeded translations on every boot, overwriting
      people's edits.
- **Decided for you:**
  - `i18nschema` and the example are separate modules (ADR 0002).
  - I wrote M3.2 and M4 myself instead of delegating them; each was smaller
    than writing its brief.
  - M4.2's done-when now names the example's handler test, since the e2e
    test runs on cfgx's real store on purpose.
- **Next:** after v0.1.0, the roadmap's "Later" list. The first Argon (High)
  review is due once its quota returns, around 2026-11-15. It's a whole-repo
  review the Flash runs couldn't replace.
- **Waiting on you:** deleting the merged branches (`m0-foundations` through
  `m5-release`), which the safety checks leave to you. (An earlier version
  of this entry asked whether to move an existing app onto the library. That
  was wrong: it's out of scope, because neozp is built from scratch.)

## 2026-11-12: M0 and M1, the read path

- **Landed:**
  - **M0** ([PR #1](https://github.com/epistemer/i18n/pull/1), merged with
    12 green checks): the module, CI on three OSes and two Go versions, and
    [ADR 0001](adr/0001-protobuf-generation.md) on protobuf generation.
  - **M1** (PR #2): the format check, locale codes, the `Ter` adapters, the
    registry, the store, `New`, `Load`, the resolution order, and the context
    helpers.
- **Measured:** a hit in the visitor's locale takes 1.4 µs; a miss through
  three buckets to the code's text, 2.1 µs. Both are within the plan's
  budget. `Load` on 1,850 unchanged keys takes 4.9 ms and writes nothing.
  `FuzzFit` ran 10 minutes (about 10.8 million cases) clean, after it caught
  one real divergence from `fmt`: a width over 1,000,000.
- **Reviewed:**
  - [Review 0003](reviews/0003-gemini-m0-review.md), M0: Gemini 3.8 Flash
    (Medium), about 274k tokens. 5 of 7 findings accepted; the Windows
    line-ending fix was the important one.
  - [Review 0004](reviews/0004-gemini-m1-review.md), M1: Gemini 3.8 Flash
    (High), about 427k tokens. 8 of 11 findings accepted.
  - Gemini wrote M1.2 and M1.3 (about 244k tokens), and I reviewed them. I
    fixed one bug: the singleton rule for private-use tags.
  - Every Argon tier is still out of quota until about 2026-11-15.
- **Decided for you:**
  - I wrote M1.1 (the format check) myself instead of delegating it, because
    the rest of M1 depends on it.
  - `Codes(ctx)` moves to M2.1 with `Locales`.
  - An unknown key renders as itself, never formatted.
- **Next:** M2. Locale management, `Set` and `Reset`, `Search`, orphans.
- **Waiting on you:** nothing. Deleting merged branches (`m0-foundations`) is
  blocked by the safety checks, so they stay until you remove them.

## 2026-11-12: interface locked, implementation plan, milestones

- **Landed:** the interface is locked, with your decisions and the proposed
  answers to its open questions. [implementation.md](implementation.md) covers
  the bucket layout, the resolution path, the fit check, `Load`, the editor
  operations, locale codes, HTTP and the test plan. The
  [roadmap](roadmap.md) has milestones M0–M5 up to v0.1.0, each item with a
  done-when, and a split between Claude and Gemini. The repository is pushed
  to [github.com/epistemer/i18n](https://github.com/epistemer/i18n).
- **Reviewed:** [review 0002](reviews/0002-gemini-plan-review.md), Gemini
  3.8 Flash (High), about 147k tokens, because Argon is still out of quota.
  All 16 findings accepted (two as clarifications), none touching the
  interface. The most serious: `Reset` would have returned stale text, and
  `DynamicWrap` would have panicked on unregistered keys.
- **Next:** M0. The module, CI, and ADR 0001 on protobuf generation.
- **Waiting on you:** nothing.

## 2026-11-12: draft interface, ownership

- **Landed:** the first commit of the repository: [interface.md](interface.md)
  (draft, not locked), [roadmap.md](roadmap.md) (the ideas parked for after
  v1), this log, [ownership.md](ownership.md), a README and the MIT license.
- **Four failures to rule out,** each with a regression test: a changed English
  default that never reaches the store, a rollback that deletes translations, a
  `%` in a translation that breaks the text, and restoring a key that returns
  its meta bytes.
- **Decided by you:** the database wins over the code; record edits and their
  base text; format only with `args`; split source and default locale; bbolt
  read directly (it measured about 1.3 µs per lookup); protobuf for records;
  errors, authorization and the editor UI out of scope; soft delete if cheap.
- **Decided for you:**
  - The store holds only overrides plus a key catalog, instead of a value and
    an "edited" flag for every key (D1).
  - `New` takes a `*bbolt.DB` with no storage interface; tests use a temp file.
  - [Review 0001](reviews/0001-gemini-design-review.md): 10 of 15 findings
    accepted and amended in place. Gemini 3.8 Flash (High), about 86k tokens,
    because every Argon tier was out of quota.
- **Next:** the roadmap's v1 milestones and implementation.md, then M0
  (module, CI) once the GitHub repository exists.
- **Waiting on you:**
  - Creating the empty `github.com/epistemer/i18n` repository, since gh can't
    create repos under epistemer.
  - Locking the interface. It's API design, so it's yours. That includes D1's
    override-only store and the three open questions in §12, each of which
    has a proposed answer.
