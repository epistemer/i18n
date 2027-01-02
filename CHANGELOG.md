# Changelog

## [Unreleased]

### Fixed
- **A translation that numbers its arguments could show one in place of another**
  (interface §5.2). When the code's text got another argument in front, from
  `"Your code is %s"` to `"%s: your code is %s"`, a saved `"%[1]s"` still fitted by
  its verbs and showed the new one. `T` skips such a translation now and shows the
  source text, `Entry.Misfit` marks it and `Load` warns of it, as with one whose
  verbs don't fit. Saving it again, changed or not, puts it back.
  **What you may notice:** after the update, a numbered translation that was saved
  for a text with another number of arguments shows the source text until somebody
  has looked at it, also one where the numbers happened to be right. To add an
  argument without that, put it last in the call and number the code's text:
  `"%[2]s: your code is %[1]s"`.
- **Hiding a source text** with `""`, or showing it again, no longer makes its
  translations `Stale`, and an untouched file that is imported meanwhile no longer
  confirms them.
- **`Change.Stale`** of a regional locale says what `Entry.Stale` says after the
  import. It was true where the base language's text had come to be the source's own,
  or didn't fit.
- **`po`:** the error for an escape that isn't UTF-8 names the line with the escape,
  and not the one after the text.

## v0.10.0 (2026-12-28)

- **XLIFF files** (interface §8.8, amendment I4): the new package `xliff` writes
  and reads XLIFF 2.0, the format translation agencies and their tools exchange,
  with the same two functions as `po`. Formatting verbs are placeholders in the
  file: a translator can move one or leave it out, and the text that comes back
  has the explicit indexes (`%[2]d`) it needs.

## v0.9.0 (2026-12-28)

- **Translations as files** (interface §8.6, amendment I4).
  `tr.Export(code, query)` gives a locale's texts as plain data, all of them,
  only the `Untranslated` ones, or those that need a second look
  (`NeedsReview`). `tr.Preview(code, f)` says what importing a file would do
  and writes nothing; `tr.Import(code, f)` does it in one transaction.
  - Each `Change` is added, edited, confirmed, a conflict, unfinished or
    refused, with the reason. One bad entry doesn't stop the others.
  - An edit made in the running app after the export wins over the file, unless
    the import names its key.
  - An import never deletes a translation.
- **PO files** (§8.7): the new package `po` writes and reads them, with plural
  forms, for Poedit and any other gettext tool. A text whose source changed is
  marked fuzzy, with the text it was made from.
- **New errors** (§8.5), all public: `ErrFileSize`, `ErrFileSyntax`,
  `ErrFileLocale` and `ErrFilePlurals`. `FileError` makes the second for a
  package that reads another format.

## v0.8.0 (2026-12-28)

- **Texts that depend on a count** (interface §3.5 and §5.4, amendment I4).
  `i18n.Plural("cart.books", i18n.Forms{One: "%d book", Other: "%d books"})`
  declares a text with the forms its language needs, and `L10nBooks.T(ctx, n)`
  picks the right one: English has two, Arabic six, Japanese one. The rules are
  CLDR 49's, generated into the package; the core gains no dependency.
  - `With(n)` gives a component a `Ter` with its count. The handle itself isn't
    a `Ter`, so the count can't be forgotten.
  - `Load` lists every wrong form at once: missing, not the language's, or with
    other verbs.
- **Editing them** (§8.1). `Translator.SetForms(code, key, forms)` saves a
  translation with all its forms, and `i18n.FormsOf(code)` lists the ones a
  language needs, with example numbers for the fields' labels. `Set` on such a
  key gives the new `ErrForms`, public like the other errors (key
  `errors.i18n.forms`, kind `invalid`). `Entry` has `Plural`, `Forms`,
  `SourceForms` and `BaseForms`.
- **`Entry.Stale`** (§8.2): the source text changed since this translation was
  made. It works for every text, plain ones and those already saved included.
  It only marks; saving the text again clears it.
- **Changing a key from `Key` to `Plural` loses nothing.** Its translations
  show for every count until someone saves forms, and a rollback shows them
  again. Nothing in the store is migrated, and its layout version stays 1.
- `Query.Contains` looks in every form of a text.

## v0.7.1 (2026-12-26)

- **A text with a plain percent sign can be translated** (interface §5.2).
  `Set` refused "50% Rabatt" for "50% off" with `ErrFormat`, because `fmt`
  reads `% o` as a verb. The same went for "5% discount", "Save 10%!" and
  "(100%)", in every locale and for white-label edits of the source text.
  `Entry.Misfit` and `Load`'s warning used the same reading and are fixed too.
- `T` is unchanged: it never formats without arguments, and with them it still
  skips a translation that doesn't fit.
- One case is looser: for a code text whose only verb could be a plain percent
  sign, `Set` now accepts a translation without it. That's a verb with a space
  flag (`% d`, `% x`), one with a `-` and no width (`%-d`), and one that only a
  type's own `Format` method knows. `T` with arguments skips such a
  translation.
- No exported API changes.

## v0.7.0 (2026-12-22)

- **`With`** (interface §3.2, amendment I3): a label with its arguments
  recorded, for components that take a `Ter`. `Success(L10nReviewed.With(n))`
  replaces `Success(i18n.Static(L10nReviewed.T(ctx, n)))`. The text is looked
  up and formatted when the component renders, so a label argument shows in
  the visitor's locale.
  - Arguments given to the result's `T` are ignored.
  - The result is a `Ter` without `K`, so a flash renders it to text instead
    of keeping a key without its arguments.
- `Key` and `DynamicWrap` return `*Translatable`, which implements `TKer` and
  has the method `With`. The package function `With(t Ter, args ...any) Ter`
  does the same for any other `Ter`, and gives nil for a nil one. Every neozp
  module compiles unchanged. Outside neozp, one change can bite: a variable
  inferred from `Key` now has the type `*Translatable`, so it can't be
  reassigned another `TKer`.
- `Ter` and `TKer` are unchanged.

## v0.6.0 (2026-12-22)

- **Offered locales** (interface §6.4, issue #18): a locale can exist, with
  its texts, before visitors get it.
  - `Translator.SetOffered(code, on)` says whether visitors are given a
    locale. A new one is offered, as before. `Translator.Offered()` lists the
    locales that are, the default first, for a language picker.
  - `Middleware`, `Match` and `ParseAcceptLanguage` choose among offered
    locales only, and `Cookie` and `SetCookie` refuse the others with
    `ErrUnknownLocale`. `Locales`, `Locale`, `Codes`, `Set`, `Search` and the
    rest see every locale, and texts still fall back to a base language or a
    source that isn't offered.
  - The default locale is always offered, whatever the configuration makes the
    default. `SetOffered(code, false)` for it gives the new
    `ErrDefaultLocale`, public like the other errors (key
    `errors.i18n.default_locale`, kind `conflict`).
- With nobody calling `SetOffered`, nothing changes. The store's layout
  version doesn't either: v0.5.0's files offer every locale, and v0.5.0 opens
  a file with marks, but it ignores them and offers every locale.

## v0.5.0 (2026-12-02)

- **`ErrUnknownLocale` is a public error** (interface §8.5, amendment I2,
  neozp D13, Confab's F35). It implements `TKer` and `Kind() string` with a
  key of its own, `errors.i18n.no_locale` ("that language isn't available",
  kind `not_found`, no argument), so an app that finds a locale missing
  (`Translator.Locale` answers with a bool) returns the variable and people see
  it in their language; `errors.T`, `Public` and `KindOf` work on it, and an
  API writer maps it to 404. The key is registered like the other six, so a
  deployment edits it in the running app.
- `Translator.Locale` still returns `(Locale, bool)`. `errors.Is`,
  `errors.Unwrap`, every `Error()` text and the other five variables are
  unchanged (the other five stay bare-not-public). The `Translator`'s own
  errors still carry the code under `errors.i18n.unknown_locale`.
- A program that tested that `ErrUnknownLocale` does *not* implement `Ter`
  would now see the opposite; nothing else changes.

## v0.4.0 (2026-11-24)

- **Public errors** (interface §8.5, D11, amendment I1): every error the
  `Translator` returns that wraps one of the six sentinel variables
  (`ErrInvalidCode`, `ErrUnknownLocale`, `ErrLocaleExists`,
  `ErrSourceLocale`, `ErrUnknownKey`, `ErrFormat`) now implements `TKer` and
  `Kind() string`, so `github.com/epistemer/errors` can display them to people
  and classify their kind without `i18n` importing `errors`.
- `i18n` registers the six `errors.i18n.*` keys with their default texts and
  `{"kind":"...","args":["string"]}` meta, so deployments can edit them like
  any key. `ErrFormat` lists the distinct format directives of the key's code
  text in order of first appearance.
- The sentinel variables, `errors.Is`, `errors.Unwrap`, and all `Error()`
  strings are unchanged; the bare variables do not implement `Ter`.
- No new exported API.

## v0.3.1 (2026-11-15)

- The store's protobuf file is registered as `i18n_records.proto` instead of
  `records.proto`, so a program that imports i18n and another library with
  its own `records.proto` no longer panics at start ("proto: file
  \"records.proto\" is already registered"). The proto package, the messages
  and the stored bytes are unchanged; no API change.

## v0.3.0 (2026-11-14)

- **Label arguments** (interface §5.2, amendment of 2026-11-14): an argument
  to `T` that implements `Ter` is rendered with the same context before the
  text is formatted. `L10nHello.T(ctx, L10nServer)` now shows the label in
  the request's locale (the code's text without a translator) instead of a
  struct dump. Errors that implement `Ter`, such as
  [errors](https://github.com/epistemer/errors) values, show their message
  for people.
- Arguments render before `T` opens its read transaction, and the text is
  formatted after it, so no argument's code (a label's `T`, a `String` or
  `Error` method) runs inside it and can nest a bbolt transaction.
- `Ter` wins over `error`, `fmt.Stringer` and `fmt.Formatter`; a nil pointer
  or `Tfunc` label renders as `<nil>`. The fit rules are unchanged: use `%s`
  or `%v` for a label argument.
- No new exported API.

## v0.2.0 (2026-11-13)

- **The `labels` generator** ([ADR 0003](docs/adr/0003-labels-generator.md),
  interface §3.4): a trivial generator for
  [genx](https://github.com/epistemer/genx) v0.1.0, shipped as data
  (`genx.meta.yaml` and `labels.go.tmpl`) in the core package's directory.
  Switched on in an app's `genx.yaml` (`github.com/epistemer/i18n:
  [labels]` under `use`), it turns every `labels/v1` file into
  `zz_<package>_i18n.go`: a variable per label that names one, and
  `L10n(path)` over the labels that have a path.
- It refuses one key with two texts across the app, a `var` or `path`
  declared twice in a package, and one directory with two package names,
  naming the producers involved.
- No new exported API, and no new dependency of the core: the generator's
  tests live in a nested module, `labels`, which requires genx.
- `examples/basic` generates its settings and their labels through genx, with
  cfgx's `App.Labels()`.

## v0.1.0 (2026-11-12)

The first release, built against the interface locked on 2026-11-12
([docs/interface.md](docs/interface.md)).

- **Keys:**
  - `Key` declares a translation key with its default text and optional meta.
  - `Ter`, `TKer` and the `Static*` adapters make any value a label.
  - `Dynamic` and `DynamicWrap` handle keys known only at runtime.
- **Storage:** bbolt, under one top-level bucket, safe to share with cfgx's
  store.
  - A translation is stored only once someone edits it, with the source text
    it was based on. Untranslated keys never copy the code's text into the
    store.
  - Locale records and a catalog of keys complete the store. `Load` refreshes
    the catalog and writes nothing when the registered keys match it.
- **Resolution:** the locale's edit, then its base language's, then the
  source language's, then the code's text. Text is formatted only when
  arguments are passed, and a translation whose format verbs no longer fit
  the code is skipped.
- **Locales:** canonical BCP 47 codes. A source locale fixed by the app and a
  default locale from config. `Locales`, `CreateLocale`, `UpdateLocale`,
  `DeleteLocale`, `Match`.
- **HTTP:** a `net/http` middleware (cookie, then `Accept-Language` unless
  ignored, then the default; one read per request, `Vary` when the header
  takes part), and cookie helpers.
- **Editing:** `Set`, `Reset`, `Search`, `Orphans`, `Prune`. Keys removed from
  the code are kept as orphans until pruned, so rollbacks lose nothing.
- **Integration:**
  - `i18nschema` (its own module, tagged `i18nschema/v0.1.0`) declares the
    default locale for cfgx apps.
  - `i18ntest` builds Translators for tests.
  - `examples/basic` is a complete cfgx app with an end-to-end test.
