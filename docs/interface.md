# i18n — Developer Interface (v1, locked)

> Status: **locked on 2026-11-12.** Any change needs an explicit amendment,
> recorded in §13. This document covers only what a developer writes and what
> they get back. How it's built (bucket layout, record formats) is in
> [implementation.md](implementation.md). Ideas left out of v1 are in
> [roadmap.md](roadmap.md).

## 0. Decisions so far

| # | Decision | Choice |
|---|----------|--------|
| D1 | Source of truth | **The code holds keys and their default text. The store holds what people wrote (overrides), plus a catalog of keys that `Load` refreshes.** An override always beats the code (§5.1) |
| D2 | Declaring keys | Package-level `var X = i18n.Key("dotted.key", "Default text")`. A global registry, frozen by `Load` |
| D3 | Store | bbolt. The app passes in a `*bbolt.DB`, normally cfgx's `Store().DB()`. Everything lives under one top-level bucket. No storage interface |
| D4 | Record format | Protobuf for records. A plain text's translation is stored as raw bytes, so its `T` never decodes a message; a plural one is a small record (ADR 0004). Generated protobuf types never appear in the API |
| D5 | Locales | The **source** locale (the language of the code's defaults) is fixed by the app's code. The **default** locale (what visitors get) comes from config and can change at runtime |
| D6 | Formatting | Text goes through `fmt.Sprintf` only when `args` are passed. Saving an override checks its verbs against the code's text |
| D7 | Keys removed from code | Marked orphaned, not deleted. Their overrides survive a rollback. `Prune` deletes them on purpose |
| D8 | Context | The translator and the locale ride in the `context.Context`. With no translator in it, you get the code's text |
| D9 | HTTP | A `net/http` middleware in the core package. No web framework dependency |
| D10 | Logging | `log/slog`, replaceable with `WithLogger`. Apps that use logrus bridge it |
| D11 | Errors | The `Translator`'s errors are public, found structurally: each implements `TKer` and `Kind() string`, so the errors package shows them to people without i18n importing it (§8.5; amendment I1, locked 2026-11-24) |
| D12 | Module path | `github.com/epistemer/i18n`, package `i18n` |
| D13 | License | MIT, like cfgx |

D1 is how the agreed "record per key and locale whether it was edited, and from
which original" takes shape. An override *is* an edit, and it records the
source text it was based on. Values nobody edited aren't stored, so a changed
default in the code reaches them at once. The catalog (each key's code text and
meta, §9) serves `Search` and orphaned keys. `T` never reads a registered key's
text from it: that comes from the running code.

---

## 1. Principles

1. **The database wins.** Every deployment can rewrite any text, the source
   language included. No code default, sync or upgrade overwrites what a person
   wrote. This is what makes the library the white-labeling mechanism.
2. **One declaration per text.** A key is declared once, next to its use, with
   its default text in the source language. Its handle is a typed Go value, not
   a string to look up.
3. **Defaults follow the code.** Anything nobody edited always shows the code's
   current text.
4. **Nothing is lost by deploying.** Deploying an older or newer release never
   deletes what people wrote.
5. **Reads go to the store.** `T` reads bbolt directly. Edits are visible at
   once, and there's no cache to invalidate.
6. **Fail at startup, not later.** Registry problems (duplicate keys with
   different texts, empty keys) fail `Load` with every problem listed at once.

---

## 2. Project layout

```
github.com/epistemer/i18n             the core: keys, Translator, T, middleware
                                      + genx.meta.yaml, labels.go.tmpl: the labels generator (§3.4)
github.com/epistemer/i18n/po          reads and writes gettext PO files (§8.7)
github.com/epistemer/i18n/xliff       reads and writes XLIFF 2.0 files (§8.8)
github.com/epistemer/i18n/i18nschema  cfgx schema fragment (the only package that imports cfgx)
github.com/epistemer/i18n/i18ntest    test helpers
github.com/epistemer/i18n/labels      the generator's tests, a nested module (requires genx)
```

The core depends on bbolt and protobuf only. The `labels` generator is data
in the core package's directory, which genx reads; it adds no Go API and no
dependency.

Code generators that read an app's schema (tables, enums, routes, cfgx's
settings) belong to the packages that own them. They don't import i18n:
they write their labels as data, in `labels/v1` files, and i18n's `labels`
generator turns every such file into `i18n.Key` declarations
([ADR 0003](adr/0003-labels-generator.md)).

---

## 3. Declaring keys

### 3.1 `Key`

```go
package pages

import i "github.com/epistemer/i18n"

var (
	L10nLocalizations = i.Key("page.i18n.title", "Localizations")
	L10nAddLocale     = i.Key("page.i18n.add_locale", "Add Locale")
)

templ Title() {
	<h1>{ L10nLocalizations.T(ctx) }</h1>
}
```

```go
func Key(key, text string, meta ...byte) *Translatable // implements TKer; see §3.2 for With
```

- `text` is the default in the source locale.
- `meta` is opaque bytes stored with the key, once per key (not per locale).
  Search returns it (§8.3). A route key can hold its route's details there,
  so a search over routes matches their names in the user's language.
- **Call `Key` only in package-level variable initializers.** `Load` freezes
  the registry, and `Key` panics after that with a message naming the key.
  Package initialization finishes before `main` or any test runs, so the
  registry is read-only by the time anything reads it, and concurrent `Load`
  calls (parallel tests) are safe.
- The same key registered twice with the same text and meta is fine.
  Registering it with different text or meta makes `Load` fail.

### 3.2 The label types

```go
type Ter interface {
	T(ctx context.Context, args ...any) string
}
type Ker interface {
	K() string
}
type TKer interface {
	Ter
	Ker
}

// Tfunc adapts a function to Ter.
type Tfunc func(ctx context.Context, args ...any) string
```

`Ter` is the label type for UI code: anything that renders a string in a
context. Translated keys, static values and computed labels all implement it.

#### A label with its arguments: `With` (amendment I3)

```go
type Translatable struct{ /* unexported */ } // what Key and DynamicWrap return
func (k *Translatable) K() string
func (k *Translatable) T(ctx context.Context, args ...any) string
func (k *Translatable) With(args ...any) Ter

func With(t Ter, args ...any) Ter // the same for any Ter; nil for a nil Ter
```

A component that takes a `Ter` can show a key whose text needs arguments:

```go
components.Reply(w, r).Success(L10nReviewed.With(n))
```

- **Rendering is deferred.** The text is looked up and formatted when the
  returned `Ter` renders, by the rules of §5.1 and §5.2. A recorded argument
  that is itself a `Ter` renders in the context the result renders in, so a
  label argument shows in the visitor's locale. A translation that no longer
  fits is skipped.
- **The arguments are recorded once.** They're copied, so changing the
  caller's slice afterwards has no effect. Arguments given to the result's
  `T` are ignored, as every `Ter` that already holds its arguments does.
  There's no validation and no panic at `With` time.
- **`With` hands the recorded arguments to the wrapped `T`.** A `Ter` that
  ignores its arguments (an `errors.Def`, a `Static`) still ignores them.
- **A nil gives nil.** `With` of a nil `Ter`, or of a `Ter` that holds a nil
  pointer or function (such as a miss in a `map[X]*Translatable`), is
  nil, and so is `With` on a nil `*Translatable`.
- **The result is a `Ter`, not a `TKer`.** Code that stores a label by its
  key, such as a flash carried across a redirect, would keep the key and
  lose the arguments. Without `K`, such code renders the result to text
  instead.
- **Not in the interfaces.** `Ter` and `TKer` don't gain `With`, because
  types outside i18n implement them. `With` lives on the handle `Key`
  returns, and the package function covers every other `Ter`: `L10n(path)`
  or an enum's `Label()`.

### 3.3 Adapters

```go
func Static(s string) Ter                     // s, never translated
func StaticOptional(s *string) Ter            // *s, or NoneString when nil
func StaticInt(n int) Ter
func StaticInt32(n int32) Ter
func StaticInt64(n int64) Ter
func StaticFloat64(f float64, fmt byte, prec, bitSize int) Ter
func StaticBool(b bool) Ter
func StaticDate(t time.Time) Ter              // time.DateOnly
func StaticStringer(s fmt.Stringer) Ter       // any type with a String method
func StaticOptionalInt(n *int, none string) Ter
func StaticOptionalInt32(n *int32, none string) Ter
func StaticOptionalInt64(n *int64, none string) Ter
func StaticOptionalFloat64(f *float64, fmt byte, prec, bitSize int, none string) Ter

var NoneString = " - "

func Dynamic(key string) Ter     // T(ctx, key) at render time
func DynamicWrap(key string) *Translatable // a handle for a key known only at runtime
```

`Dynamic` and `DynamicWrap` look up a key by name when the name is only known at
runtime, such as a record that stores the key of its name. The key itself is
still registered with `Key` somewhere, which is what makes it editable and
keeps it out of the orphans. Text that people create as data (a category's
name, say) isn't a translation key. Keys stored in data are permanent:
renaming one is a new key ([roadmap](roadmap.md#renaming-keys)).

A number type from another package has no function of its own here, because it
would pull that package in. One with a `String` method works with
`StaticStringer`.

### 3.4 Generated labels: the `labels` generator

Generated code declares keys like hand-written code, through a trivial
generator that the neozp generation driver,
[genx](https://github.com/epistemer/genx), runs. An app switches it on in
its `genx.yaml`:

```yaml
use:
  - github.com/epistemer/i18n: [labels]
```

It reads every `labels/v1` file in the app (genx's interface §11: a key,
the English text, and optionally a `var` and a `path` for each label) and
writes one file per package, `<dir>/zz_<package>_i18n.go`:

```go
// Code generated from labels by github.com/epistemer/i18n. DO NOT EDIT.

package settings

import "github.com/epistemer/i18n"

var (
	L10nServer     = i18n.Key("settings.server", "HTTP server")
	L10nServerAddr = i18n.Key("settings.server.addr", "Listen address")
)

// l10n holds every label that has a path.
var l10n = map[string]i18n.TKer{
	"server":          L10nServer,
	"server.addr":     L10nServerAddr,
	"log.format.json": i18n.Key("settings.log.format.json", "json"),
}

// L10n returns the label at path, or nil when there is none.
func L10n(path string) i18n.TKer { return l10n[path] }
```

- A label with a `var` is a variable of that name. One with only a `path`
  is declared in `l10n`. One with neither is still declared, as `_`, so
  it's editable and not an orphan.
- `l10n` and `L10n(path)` appear only when a label of the package has a
  path. Generic code, such as a settings page, finds a label by the path
  its data gives.
- Labels keep their order: files in path order, then each file's order.
- The generator stops the run, naming the producers involved, when one key
  has two texts anywhere in the app, when a package declares a `var` or a
  `path` twice, or when one directory gets two package names.

Keys from labels files follow §3.1 like any other: they're permanent, and
their texts are the English that people translate.

### 3.5 Texts that depend on a count: `Plural` (amendment I4)

```go
var L10nBooks = i18n.Plural("page.cart.books", i18n.Forms{
	One:   "%d book",
	Other: "%d books",
})

L10nBooks.T(ctx, 3)                   // "3 books"
components.Badge(L10nBooks.With(len(books))) // a Ter
```

```go
type Forms struct{ Zero, One, Two, Few, Many, Other string }

func Plural(key string, text Forms, meta ...byte) *Counted

type Counted struct{ /* unexported */ }
func (c *Counted) K() string
func (c *Counted) T(ctx context.Context, n int, args ...any) string
func (c *Counted) With(n int, args ...any) Ter
```

- `Forms` has a field for each of CLDR's six plural categories. A language
  uses some of them: English `One` and `Other`, Arabic all six.
- **The count can't be forgotten.** `T` takes it as a parameter of its own, so
  a call without one doesn't compile. A `Counted` isn't a `Ter`, so it can't be
  handed to a component either, until `With` gives it a count.
- `n` is the text's first argument, and `args` follow it: in
  `"%[2]s bought %[1]d books"`, `%[1]d` is the count.
- **A form for a single number may leave the count out:** English `One` can be
  `"One book"`. A form that several numbers share must show the count: Russian
  `One` is 1, 21, 31 and so on, so "one book" would be wrong for 21. Only the
  count may be left out this way: a text with more arguments keeps them,
  `"%[2]s bought one book"`.
- **Checked by `Load`,** with the registry's other problems (§9): a form that
  the source language needs and isn't given, a form it doesn't use, and forms
  whose verbs disagree. A count is shown with `%d`, `%v`, or as hexadecimal,
  octal or binary, and never used as a width. All problems are listed at once.
- `n` is a whole number. A negative one uses the form of its absolute value.
  Counts with decimals aren't covered.
- The rules come from CLDR, generated into the package, so the core gains no
  dependency ([ADR 0004](adr/0004-plurals-and-files.md)). A language that CLDR
  doesn't list has one form, `Other`.
- Eleven locales, French and Spanish among them, have a form that whole
  numbers use only at exact millions. It's folded into `Other`, as gettext and
  Poedit do.
- In Belarusian, Polish, Russian and Ukrainian no whole number is `Other`, so
  it isn't asked for. Where one form has to stand for all, it's `Other`, or
  the last one the language has: the text's **main form**.
- `Key`'s rules hold for `Plural` too: package-level variables only, and one
  declaration per key. `Key` and `Plural` for the same key fail `Load`.

---

## 4. Setting up

### 4.1 `New` and `Load`

```go
func New(db *bbolt.DB, source Locale, cfg Config, opts ...Option) *Translator

func (t *Translator) Load() error

type Config interface {
	I18nDefaultLocale() string // code of the default locale; "" means the source
}

func WithLogger(l *slog.Logger) Option
func WithBucket(name string) Option // top-level bucket; default "i18n"
func WithCookie(name string) Option // locale cookie; default "i18n-language"
```

- `db` is shared and never closed by the library. `New` doesn't touch it.
- `source` is the language the code's defaults are written in. Its code must
  stay the same for the life of the store. `Load` stores its record only if
  the store has none, so an edited native name or flag survives (§6.3).
- `cfg` is read on every request, so a Mutable default locale takes effect
  immediately. It's called inside transactions on the store, so an
  `I18nDefaultLocale` written by hand must not start or wait for one.
- Call `Load` once at startup, before serving. It syncs the registry into the
  store (§9). Several Translators may share one process, for example in tests.
- Every method is safe for concurrent use. A `Translator` keeps no in-memory
  copy of the store. The only thing it holds in memory is the frozen registry.

### 4.2 Config through cfgx

The library reads one setting through `Config`. `i18nschema` declares it the
same way in every app:

```go
package i18nschema

func Group() *dsl.GroupDef {
	return dsl.Group("i18n", "Translations",
		dsl.String("default_locale",
			"Locale for visitors without a chosen locale; empty means the source locale").
			Mutable(),
	).GoName("I18n")
}
```

That gives `i18n.default_locale`, `APP_I18N_DEFAULT_LOCALE`,
`--i18n-default-locale` and `I18nDefaultLocale()`. Because the key is Mutable,
a settings dashboard can change a deployment's default locale without a
restart.

### 4.3 Wiring

```go
// internal/settings/schema
var I18n = i18nschema.Group()
var Bolt = dsl.Path("bolt", "Store file").Default("app.db")
var App = dsl.App("shop", "...", I18n, dsl.Group("storage", "Storage", Bolt) /* , ... */).Store(Bolt)
var Serve = dsl.Command("Serve").Uses(I18n /* , ... */)

// the app
var English = i18n.Locale{Code: "en", NativeName: "English", FlagCode: "us"}

settings.ServeCommand(&cobra.Command{Use: "serve"}, func(ctx context.Context, s *settings.Serve) error {
	tr := i18n.New(s.Store().DB(), English, s, i18n.WithLogger(logger))
	if err := tr.Load(); err != nil {
		return err
	}
	dashboard := tr.Middleware(i18n.IgnoreAcceptLanguage())
	api := tr.Middleware()
	// echo: g.Use(echo.WrapMiddleware(dashboard))
	...
})
```

---

## 5. Resolving text

### 5.1 Resolution order

`T` for key `k` in locale `L`, with source locale `S`:

1. the override of `k` in `L`;
2. the override of `k` in `L`'s base language, if that's another existing
   locale (`ar` for `ar-EG`);
3. the override of `k` in `S`, if `L` isn't `S`;
4. the code's text: the registered text, or the catalog's last text for an
   orphaned key (§9);
5. the key itself, for a `Dynamic` key the catalog has never seen.

An untranslated key in Arabic therefore shows the deployment's English,
including any white-label edit, not just the code's English. That's one to
three bbolt reads in a single read transaction.

An override skipped by §5.2 counts as missing, and the next step applies. If
the read itself fails (the database was closed, say), `T` returns the code's
text and logs the error, at most once a minute.

### 5.2 Formatting

- With no `args`, the text is returned as is. A `%` is just a character.
- With `args`, the text goes through `fmt.Sprintf(text, args...)`. An empty
  text stays empty.
- An argument that implements `Ter` is rendered with the same context before
  the text is formatted, so `Hello.T(ctx, settings.L10nServer)` shows the
  label in the request's locale. With no translator in the context, that's
  the label's code text. The label renders with no arguments of its own.
  Labels render before `T` reads the store and the text is formatted after,
  so no code from an argument runs inside `T`'s read transaction. `Ter` wins
  over `error`, `fmt.Stringer` and `fmt.Formatter`, and a nil pointer or
  `Tfunc` renders as `<nil>`. The fit rules below don't change: the argument is a string by the
  time the text is formatted, so the code's text uses `%s` or `%v` for it.
- An override **fits** the code's text when every argument it uses has the
  same verb as in the code's text. When the code's text has verbs, a literal
  `%` is written `%%`. Explicit indexes (`%[2]s`) let a translation reorder
  arguments or leave one out: `fmt` reports unused arguments only when no
  index is used. When the code's text has no verbs, any text fits.
- **A plain percent sign isn't a verb.** `fmt` finds one in "50% off" (`% o`)
  and in "Save 10%!" (`%!`). For `Set`, `Entry.Misfit` and `Load`'s warning, a
  text has verbs only when one of its directives can't be a plain percent sign:
  a verb that `fmt` knows, with no space flag, and no `-` without a width. `T`
  with `args` still checks every directive, so a page never shows one of
  `fmt`'s errors because of a translation. The cost: for a code text whose only
  verb is written `% d` or `% x`, `Set` accepts a translation that `T` then
  skips. "100%cotton" still reads as `%c`.
- `Set` (§8.1) rejects an override that doesn't fit.
- The code can change after an override was saved, for example from
  `"Welcome %s"` to `"Welcome %s (%s)"`. `T` checks the fit whenever `args`
  are passed, and skips an override that no longer fits (§5.1), so the page
  never shows `%!(EXTRA …)`. `Load` logs every override that no longer fits,
  and `Entry.Misfit` (§8.2) shows them to editors.
- **Numbers of another list** (2027-01-02). Going from `"Your code is %s"` to
  `"%s: your code is %s"`, a translation with `%[1]s` has verbs that fit, and shows
  the new argument in place of the code. So an override with an explicit index
  doesn't fit when the text it was saved for had another number of arguments. It
  shows again once somebody saves it for the text of today. Where the store or that
  text doesn't say how many there were (one that numbers its own arguments
  may leave some out), the verbs alone decide, as before.
  - **To add an argument and keep the translations,** put it last in the call and
    number the code's text: `"%[2]s: your code is %[1]s"`. Then every number means
    what it meant. A translation without numbers still has to be looked at.
  - **Two arguments of one verb that change places** can't be told from other words:
    the translation is `Stale` and shows. Give such a text a new key.

### 5.3 The context

```go
func WithContext(ctx context.Context, t *Translator, l Locale) context.Context
func FromContext(ctx context.Context) *Translator // nil if none
func Code(ctx context.Context) Locale              // the locale in ctx; the default locale if none; Locale{} without a translator
func Codes(ctx context.Context) []Locale           // every locale, sorted by code, offered or not (§6.4); nil without a translator
func T(ctx context.Context, key string, args ...any) string // a key by name (§5.1)
```

- `TKer.T(ctx)` with no translator in `ctx` returns the code's text. That's
  what tests and early startup code see.
- Outside a request, for example an email to a customer in the language the
  customer chose, attach a locale yourself. `Match` (§6.2) picks the
  closest offered locale for a code:

```go
ctx = i18n.WithContext(ctx, tr, tr.Match(customer.Locale))
subject := L10nAcceptedSubject.T(ctx)
```

### 5.4 Plural texts

Resolution is §5.1's, with one addition: **the language a text is written in
picks its form.** An Arabic visitor who gets the untranslated English for 2
sees English's `Other`, "2 books", because English has no form for two.

- A page never mixes two languages by count. A translation is saved with all
  its forms or none (§8.1), and when the code's verbs change and one of them no
  longer fits (§5.2), the translation is skipped for every count.
- A form **fits** when it does as a plain text would (§5.2), with one
  difference: it may leave out the count when it's for a single number, and has
  to show it otherwise (§3.5). It always goes through `fmt`, so a literal `%`
  is written `%%` in every form.
- `Dynamic`, `DynamicWrap` and `T(ctx, key, ...)` reach a plural key by name:
  a whole number of any Go type as the first argument is the count. Without
  one, they give the main form unformatted.
- **A key that was a plain one** and is `Plural` now still shows its old
  translation, for every count, until someone saves forms for it.
  `"Orders: %d"` is right for any number. Rolling back to the plain key, or to
  a release before v0.8.0, shows that old translation again: `SetForms` stores
  the forms next to it and leaves it in place.
- When a newer CLDR gives a language another form, the translations saved
  before show their main form there.
- With no translator in the context, nothing says which language the code is
  written in: 1 shows `One` when there is one, and every other number the main
  form.

---

## 6. Locales

### 6.1 `Locale`

```go
type Locale struct {
	Code       string // BCP 47 tag, e.g. "ar", "en", "ar-EG"
	NativeName string // "Deutsch (Schweiz)"
	FlagCode   string // for UIs, e.g. "eg"; optional
	RTL        bool
}
```

`Locale` is a plain value: you can copy it and compare it with `==`. Codes are
validated as BCP 47 syntax (letters, digits and `-`). Every code that enters
the API (`CreateLocale`, `Set`, `Locale`, `Match`, cookies, headers, config)
is converted to canonical case first: language lowercase, script title case,
region uppercase (`AR-eg` → `ar-EG`). Codes are stored only in that form, so
two spellings can never name two locales.

### 6.2 Source and default

```go
func (t *Translator) Source() Locale  // the source locale
func (t *Translator) Default() Locale // cfg.I18nDefaultLocale() if it names a locale, else Source()
func (t *Translator) Match(code string) Locale // exact code, then its base language, then Default(); offered locales only (§6.4)
```

If the configured default names no locale, `Load` logs a warning. Requests then
get the source locale until the locale exists or the setting changes.

### 6.3 Managing locales

```go
func (t *Translator) Locales() []Locale             // sorted by code; the source is always present
func (t *Translator) Locale(code string) (Locale, bool)
func (t *Translator) CreateLocale(l Locale) error   // ErrInvalidCode, ErrLocaleExists
func (t *Translator) UpdateLocale(l Locale) error   // native name, flag, RTL; ErrUnknownLocale
func (t *Translator) DeleteLocale(code string) error // drops its overrides; ErrSourceLocale, ErrUnknownLocale
```

- A new locale starts empty. Every key shows through the resolution order
  until someone translates it. Nothing is copied.
- The source locale can be updated but not deleted.
- Deleting the configured default locale is allowed. Visitors then get the
  source locale, and `Default()` reflects that.

### 6.4 Offered locales

```go
func (t *Translator) SetOffered(code string, on bool) error // ErrUnknownLocale, ErrDefaultLocale
func (t *Translator) Offered() []Locale                     // the default first, then sorted by code
```

A locale can exist without being offered to visitors: a shop adds a language,
its staff translate it over a few days, and visitors get it once it's ready.

- A new locale is offered until `SetOffered(code, false)`. With nobody calling
  it, every locale is offered.
- **Visitors** are given offered locales only. `Middleware` (cookie and
  `Accept-Language`), `Match` and `ParseAcceptLanguage` treat any other as
  missing and go on to the next candidate, and `Cookie` and `SetCookie` refuse
  it with `ErrUnknownLocale`, as they do a code that names no locale. A
  language picker lists `Offered()`.
- **Everything else sees every locale:** `Locales`, `Locale`, `Codes`, `Set`,
  `Reset`, `Search`, `UpdateLocale` and `DeleteLocale`. A locale that isn't
  offered keeps its texts and can be edited. To show a page in it, name it in
  the context: `WithContext(ctx, tr, l)` with the `l` from `Locale`.
- **Texts resolve as before** (§5.1). An offered `fr-CA` still shows the texts
  of an `fr` that isn't offered, and so does any locale with the source's.
- **The default locale is always offered.** `SetOffered(code, false)` for it is
  `ErrDefaultLocale`. When the configuration makes a locale that isn't offered
  the default, it counts as offered for as long as it's the default, so
  visitors always have a locale. The source locale can be held back only while
  another locale is the default.
- A change shows on the next request. It survives a restart and
  `UpdateLocale`. Deleting a locale drops its mark, so one created again with
  the same code is offered.
- For `SetOffered`, an invalid code names no locale: `ErrUnknownLocale`, as
  for `Cookie`.

---

## 7. HTTP

```go
func (t *Translator) Middleware(opts ...MiddlewareOption) func(http.Handler) http.Handler
func IgnoreAcceptLanguage() MiddlewareOption

func (t *Translator) ParseAcceptLanguage(header string) Locale
func (t *Translator) Cookie(code string) (*http.Cookie, error)          // ErrUnknownLocale
func (t *Translator) SetCookie(w http.ResponseWriter, code string) error // http.SetCookie(w, Cookie(code))
func (t *Translator) ClearCookie(w http.ResponseWriter)                  // back to Accept-Language and the default
```

The middleware picks the request's locale among the offered ones (§6.4), then
calls `WithContext`:

1. the locale cookie, if it names a locale;
2. the `Accept-Language` header, unless `IgnoreAcceptLanguage` is set. Tags are
   tried in order of `q`: first an exact match, then the tag's base language
   (`ar-EG` → `ar`). When the header is consulted, the response gets
   `Vary: Accept-Language`;
3. `Default()`.

`IgnoreAcceptLanguage` is for surfaces where the deployment's choice should
beat the browser's, such as a dashboard white-labeled in Arabic for staff with
English browsers. An API for mobile apps normally keeps the header.

`Cookie` builds the locale picker's cookie: one year, `Path=/`,
`SameSite=Lax`, readable by scripts. An app that needs `Domain` or `Secure`
sets them on the returned cookie before writing it; `SetCookie` is the common
case. `ParseAcceptLanguage` applies step 2 to a header value and falls back to
`Default()`. For a single stored code, use `Match`.

---

## 8. Overrides: the editor's API

Who may edit, and the editing UI, are out of scope. These are the operations a
UI calls.

### 8.1 Writing

```go
func (t *Translator) Set(code, key, text string) error   // ErrUnknownLocale, ErrUnknownKey, ErrFormat, ErrForms
func (t *Translator) SetForms(code, key string, text Forms) error // the same errors (I4)
func (t *Translator) Reset(code, key string) (string, error) // removes the override; returns the text now shown

func FormsOf(code string) []FormUse // the forms a language uses, in CLDR's order (I4)
type FormUse struct {
	Form     Form
	Examples []int // for the field's label: 3, 4, 5, 103
	Single   bool  // one number only, so the count may be left out
}

type Form string // FormZero, FormOne, FormTwo, FormFew, FormMany, FormOther
func (f Forms) Get(x Form) string
func (f *Forms) Set(x Form, text string)
```

- `Set` stores `text` as the override of `key` in `code`. It records the source
  text the override was based on: the effective source text (§5.1, steps 2–3)
  for other locales, the code's text for the source locale. `Entry.Stale`
  (§8.2) compares that record with today's source text.
- `SetForms` wants every form that `FormsOf(code)` lists and no other. If one
  is missing or isn't the language's, `ErrForms` names the forms it needs. All
  of them empty is an edit that shows nothing, as `Set` with `""` is.
- `Set` on a plural key is `ErrForms`: an editor that doesn't know plurals
  can't replace six forms with one by accident. A plain key takes `SetForms`
  with only `Other`.
- `Set` accepts registered keys only. Orphaned keys can be read but not edited.
- `Reset` restores the default. With the override gone, the resolution
  order applies again. For a plural key it removes all the forms, and the text
  from when the key was a plain one; it returns the main form (§3.5).
- Each write is one bbolt transaction (about 2.4 ms with fsync).

### 8.2 Entries

```go
type Entry struct {
	Key      string
	Text     string // what T shows in this locale (§5.1), unformatted
	Source   string // what T shows in the source locale
	Override bool   // a person set this value in this locale
	Base     string // the source text the override was based on; "" without one
	Misfit   bool   // the override, or one of its forms, no longer fits the code's text, so T skips it (§5.2)
	Meta     []byte // the key's meta

	Plural                        bool // declared with Plural (I4)
	Forms, SourceForms, BaseForms Forms // of Text, Source and Base
	Stale                         bool // the source text changed since this override was made
}
```

An entry with `Override == false` is untranslated (in another locale) or
unedited (in the source locale).

- `Text`, `Source` and `Base` hold the main form of a plural text (§3.5), so a
  page that only knows plain texts still lists it. `Forms`, `SourceForms` and
  `BaseForms` hold all of them, each in the forms of the language it's written
  in: for an untranslated text in Arabic, `Forms` has English's two. A plain
  text is in `Other`.
- A plural key that still shows a text from when it was a plain one has that
  text in every form of `Forms`, ready to be edited and saved.
- **`Stale` is for plain texts too.** It compares what the override was based
  on (`Base`) with what `Set` would record now. So it works on every
  translation already saved, and it follows the text the override really came
  from: `ar-EG` goes by the `ar` text when there is one, and an edit in the
  source locale by the code's text. It only marks: `T` still shows the
  override. Saving the same text again clears it. A text that is hidden with `""`
  is passed over, down to the code's text, as in a file (§8.6): hiding a source
  text, or showing it again, makes nothing stale.

### 8.3 Searching

```go
type Query struct {
	Prefix   string            // keys starting with this
	Contains string            // case-insensitive, in the key, or any form of Text or Source; "" matches all
	Match    func(Entry) bool  // optional; applied before Offset and Limit
	Offset   int
	Limit    int               // 0 means no limit
}

func (t *Translator) Search(code string, q Query) ([]Entry, error) // sorted by key; orphans excluded
```

`Search` runs in one read transaction and walks the catalog once, applying
`Offset` and `Limit` as it goes. A read transaction doesn't block edits.

This one call covers two needs:
- **The editor:** `Contains` set to the search box.
- **Global search over routes:** `Prefix: "route."`, with `Match` decoding
  `Meta` and filtering, for example to searchable routes only.

### 8.4 Orphans

```go
func (t *Translator) Orphans() ([]string, error)       // keys gone from the code, sorted
func (t *Translator) Prune() (removed []string, err error) // deletes orphans and all their overrides
```

`Orphans` is the preview: `Prune` deletes exactly what it lists, unless a
`Load` ran in between.

### 8.5 Errors people see

```go
// The same variables and Error() texts. Compare with errors.Is. From I2,
// ErrUnknownLocale is a value that is public itself (see below); the others
// are errors.New values.
var (
	ErrInvalidCode   = errors.New("i18n: invalid locale code")
	ErrUnknownLocale error // public itself: errors.i18n.no_locale, not_found
	ErrLocaleExists  = errors.New("i18n: locale already exists")
	ErrSourceLocale  = errors.New("i18n: the source locale can't be deleted")
	ErrDefaultLocale = errors.New("i18n: the default locale is always offered") // from SetOffered (§6.4)
	ErrUnknownKey    = errors.New("i18n: unknown key")
	ErrFormat        = errors.New("i18n: text doesn't fit the code's format verbs")
	ErrForms         = errors.New("i18n: text doesn't have the plural forms of its language") // I4
	ErrFileSize      = errors.New("i18n: translation file is too large")
	ErrFileSyntax    = errors.New("i18n: translation file can't be read")
	ErrFileLocale    = errors.New("i18n: translation file is for another language")
	ErrFilePlurals   = errors.New("i18n: translation file's plural forms don't match its language")
)
```

Every error the `Translator` returns that wraps one of these is **public**:
besides `error` and `Unwrap() error` (the variable), it implements `TKer`
and `Kind() string`. So `github.com/epistemer/errors` shows it to people
(`errors.T`, `Public`, `All`) with a kind (`KindOf`), and i18n doesn't import
errors.

| Variable | Key | Code text | Argument | Kind |
|---|---|---|---|---|
| `ErrInvalidCode` | `errors.i18n.invalid_code` | `"%s" isn't a valid locale code` | the code as given | `invalid` |
| `ErrUnknownLocale` | `errors.i18n.unknown_locale` | `there's no locale with the code %s` | the code, canonical when valid | `not_found` |
| `ErrUnknownLocale`, bare (I2) | `errors.i18n.no_locale` | `that language isn't available` | none | `not_found` |
| `ErrLocaleExists` | `errors.i18n.locale_exists` | `the locale %s already exists` | the canonical code | `conflict` |
| `ErrSourceLocale` | `errors.i18n.source_locale` | `%s is the source locale, so it can't be deleted` | the canonical code | `conflict` |
| `ErrDefaultLocale` | `errors.i18n.default_locale` | `%s is the default locale, so visitors are always given it` | the canonical code | `conflict` |
| `ErrUnknownKey` | `errors.i18n.unknown_key` | `there's no text with the key %s` | the key | `not_found` |
| `ErrFormat` | `errors.i18n.format` | `the translation's placeholders must match the original's: %s` | the code text's verbs | `invalid` |
| `ErrForms` | `errors.i18n.forms` | `this text needs these plural forms: %s` | the forms, such as `one, few, other` | `invalid` |
| `ErrFileSize` | `errors.i18n.file_size` | `the file is larger than %s` | the limit, such as `16 MiB` | `invalid` |
| `ErrFileSyntax` | `errors.i18n.file_syntax` | `the file can't be read at line %d` | the line, an `int` | `invalid` |
| `ErrFileLocale` | `errors.i18n.file_locale` | `the file is for the language %s` | the file's code | `invalid` |
| `ErrFilePlurals` | `errors.i18n.file_plurals` | `the file's plural forms don't match the language %s` | the file's code | `invalid` |

The last four are about a translation file (§8.6). A package that reads a format
of its own makes an `ErrFileSyntax` with
`func FileError(line int, detail string) error`; `detail` is for the logs.

- The returned error is an unexported value, like an errors occurrence. Its
  `Error()` is today's text (`i18n: unknown locale: "xx"`), so logs don't
  change. `T(ctx)` renders its key with its argument in ctx's locale and
  ignores the `args` it's called with; `K()` is the key; `Kind()` is the
  kind's name as errors' `Kind.String()` spells it.
- `errors.Is(err, ErrUnknownLocale)` holds as before. `errors.Unwrap(err)`
  returns the variable, as `fmt.Errorf("%w: …")` did.
- The variables themselves aren't public, as errors' `Def1` isn't: one
  returned bare shows errors' `Unknown`. i18n never returns one bare. The
  one exception is `ErrUnknownLocale` (amendment I2, neozp D13): it is public
  itself, so an app that finds a locale missing (`Locale` reports it with its
  bool) can return it. It implements `TKer` and `Kind() string` with a key of
  its own and no argument, since there's no code to name:
  `errors.i18n.no_locale`, text `that language isn't available`, kind
  `not_found`. `errors.T`, `Public` and `KindOf` work on it, bare or wrapped
  with `%w`, so an API writer maps it to 404. Its `Error()` is unchanged
  (`i18n: unknown locale`), and the `Translator`'s own errors still wrap it
  and carry the code under `errors.i18n.unknown_locale`. Because the variable
  is public, any error that wraps it with `%w` and no public error of its own
  shows as `not_found` (404 through an API writer); an app that wraps it for an
  internal failure wraps it in an error of its own kind. `errors.As` finds the
  outermost public error, so a `Translator` error is never shadowed by it. A
  `Ter` argument is rendered as a label (§5.2), so passing the variable as an
  argument to `T` renders its text, not `Error()`.
- `ErrFormat`'s argument lists the verbs of the code's text, each once, in
  the order they first appear, separated by spaces and written as in the
  code's text: `%d`, or `%[2]d %[1]s`. For a plural text it's the verbs of the
  main form.
- The keys are registered by i18n itself, so every app's catalog lists them
  and its people can edit them like any key. Their meta is errors' (its
  §5.9): `{"kind":"not_found","args":["string"]}`, so an `errors.Key1`
  declaring the same key with the same kind agrees with it.
- The texts follow errors' D14: lowercase, no final period. They're
  permanent keys: renaming one orphans its translations.
- With errors before v0.2.0, its amendment E1 (`Kind() string`), these errors show
  their text but `KindOf` gives `Internal`.

### 8.6 Export and import (amendment I4)

The core turns a locale's texts into plain data and back. The package `po`
turns that data into PO files (§8.7), and `xliff` into XLIFF ones (§8.8).
Neither format is known to the core, so anyone can add another in a package of
their own.

```go
// Download
f, err := tr.Export("ar", i18n.Query{Match: i18n.Untranslated})
err = po.Write(w, f)

// Upload: show what would change, then save it
f, err := po.Read(r, maxBytes)
changes, err := tr.Preview("ar", f)         // writes nothing
changes, err = tr.Import("ar", f)           // one transaction
changes, err = tr.Import("ar", f, "page.cart.books") // and take the file's text for this conflict
```

```go
func (t *Translator) Export(code string, q Query) (Translations, error)
func (t *Translator) Preview(code string, f Translations) (Changes, error)
func (t *Translator) Import(code string, f Translations, overwrite ...string) (Changes, error)

func Untranslated(e Entry) bool // for Query.Match
func NeedsReview(e Entry) bool  // Stale or Misfit

type Translations struct {
	Source, Locale string
	Exported       time.Time // zero when the file doesn't say
	Units          []Unit
}
type Unit struct {
	Key       string
	Plural    bool
	Source    Forms // what the source locale shows; a plain text is in Other
	Previous  Forms // the source text a stale translation was made from
	Text      Forms // the translation; empty when there is none
	NeedsWork bool
	Hidden    bool // shows nothing, on purpose: Text is empty and that's the translation
}

// packages po and xliff, each
func Write(w io.Writer, f i18n.Translations) error
func Read(r io.Reader, limit int64) (i18n.Translations, error) // 0 means 16 MiB
```

`Export` takes `Search`'s `Query`: everything by default, `Untranslated`,
`NeedsReview`, a prefix, or any function of an `Entry`.

**The English in the file is the deployment's own:** what the source locale
shows today, white-label edits included. A translator then translates what the
deployment's visitors read. A text that the deployment hides is there as the code
has it, since nobody can translate nothing. Exporting the source locale itself puts the code's
text beside the deployment's edits, which moves a white-labeling from one
deployment to another.

```go
type Change struct {
	Key      string
	Plural   bool
	Kind     ChangeKind
	Old, New Forms
	Stale    bool  // made from a source text that has changed since the export
	Err      error // why it's refused; public, like the Translator's other errors
}
type ChangeKind string // the kinds below
type Changes []Change
func (c Changes) Of(kind ChangeKind) Changes
```

| Kind | Meaning | Saved |
|---|---|---|
| `ChangeAdded` | the locale had no translation | yes |
| `ChangeEdited` | the file's text replaces the one that was exported, or one named in `overwrite` | yes |
| `ChangeConfirmed` | the same text, kept for a source text that changed; it's no longer stale | yes |
| `ChangeConflict` | someone edited the text after the export | no; named in `overwrite`, it's a `ChangeEdited` |
| `ChangeUnfinished` | the file marks it as needing work | no |
| `ChangeRefused` | an unknown key, verbs that don't fit, missing forms | no |

- **An edit made in the running app wins** over a file exported before it
  (§1's first principle). The store already records when each edit was made,
  and the file carries the time of the export. With no time in the file, every
  text that would replace a different one is a conflict, and a time that is still
  to come counts as none. Both times are in whole
  seconds, so an edit in the same second as the export is a conflict too.
- What an import saves counts as an edit like any other. A second upload of the
  same file with other texts has conflicts, so a translator who goes on working
  gets a new export.
- `overwrite` names keys instead of saying "all", so a conflict that appears
  between the preview and the import is never overwritten unseen.
- One bad entry doesn't stop the others. A file that can't be read, is too
  large, or is for another language changes nothing.
- An empty translation in a file means "not translated", in both formats. So
  an import never deletes a translation, and a text hidden on purpose with `""`
  (§12) stays hidden. Its `Unit` has `Hidden`, and the file a comment that says
  so to the translator.
- When the source text changed between export and import, the translation is
  saved with the source text it was made from, so it's `Stale` at once.
  Otherwise it records what `Set` would (§8.1). Only the source forms that the
  `Unit` has are compared, because a format may not have room for all of them:
  PO holds two. A text made while its key was the other kind, plain or plural,
  and that still fits, is `Stale` when the source reads differently now.
- A regional translation is based on its base language's text (`ar` for
  `ar-EG`), which no file has. When someone edits that after the export, or may
  have because the file has no time, the regional text is `Stale` too.
- `Change.Stale` is what `Entry.Stale` will be after the import.
- Texts that stay as they are aren't in `Changes`. When a file has a key twice,
  the first counts; `po.Read` and `xliff.Read` refuse such a file.
- A `Translations` without a `Locale` is taken for any locale.
- A translation removed with `Reset` after the export comes back as
  `ChangeAdded`. The preview shows it.

### 8.7 The PO file (amendment I4)

Slovenian, which has four forms:

```po
msgid ""
msgstr ""
"Language: sl\n"
"MIME-Version: 1.0\n"
"Content-Type: text/plain; charset=UTF-8\n"
"Content-Transfer-Encoding: 8bit\n"
"Plural-Forms: nplurals=4; plural=(n%100==1 ? 0 : n%100==2 ? 1 : n%100>=3 && n%100<=4 ? 2 : 3);\n"
"X-Source-Language: en\n"
"X-I18n-Exported: 2026-12-26T04:00:00Z\n"

#. Forms: 1, 101, 201 | 2, 102, 202 | 3, 4, 103 | 0, 5, 6, 100
msgctxt "page.cart.books"
msgid "%d book"
msgid_plural "%d books"
msgstr[0] "%d knjiga"
msgstr[1] "%d knjigi"
msgstr[2] "%d knjige"
msgstr[3] "%d knjig"

#, fuzzy
#| msgid "Delivered to %s"
msgctxt "page.order.delivered"
msgid "Delivered to %s on %s"
msgstr "Dostavljeno: %s"
```

- `msgctxt` is the key, `msgid` the source text, `msgstr` the translation.
- `fuzzy` marks a translation that is stale or no longer fits, with the source
  text it was made from. In Poedit that's "Needs work", and editing the text
  or clearing the mark finishes it. Entries still fuzzy aren't imported.
- **Forms are matched by the numbers they're for, not by position.** `Read`
  runs the file's own `Plural-Forms` rule over sample numbers and compares it
  with CLDR's, so a tool that rewrites the header with its own order still
  imports correctly. A rule that can't be matched to the language refuses the
  file (`ErrFilePlurals`), and so does an entry with more texts than the header
  counts, as `msgfmt -c` does: the header isn't the one they were written with.
- `go-format` goes on plain texts with verbs. It isn't put on plural ones, or
  on a translation that leaves an argument out with an index (§5.2), because
  `msgfmt -c` refuses both. The import checks the verbs either way.
- `Language` is written with a hyphen and read with an underscore too
  (`ar_EG`). A file without it is refused (`ErrFileSyntax`): nothing would say
  what its plural forms are.
- A plural entry has room for two source forms: `One`, and the main form
  (§3.5). `X-Source-Language`, Poedit's header, says which they are.
- An entry without a `msgctxt` has its `msgid` as the key. Obsolete entries
  (`#~`) are left out.
- **Limits:** `Read` stops at `limit` bytes with `ErrFileSize`; the app passes
  its own limit, from its settings. It takes UTF-8 only. The plural rule is
  arithmetic on `n`, read by a small parser with a limit on its length and
  depth. A rule that divides by zero, or a file with more than six forms, is
  refused.
- For a regional locale such as `ar-EG`, a stale entry has no previous
  `msgid`: its translation may be based on the `ar` text, not on English.

### 8.8 The XLIFF file (amendment I4)

Version 2.0's core, which every 2.x tool reads:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<xliff xmlns="urn:oasis:names:tc:xliff:document:2.0" version="2.0" srcLang="en" trgLang="sl">
  <file id="i18n" xml:space="preserve">
    <notes>
      <note id="n1" category="i18n-exported">2026-12-26T04:00:00Z</note>
    </notes>
    <group id="g1" name="page.cart.books" type="i18n:plural">
      <unit id="u1.one" name="page.cart.books[one]" type="i18n:one">
        <notes>
          <note id="n1">For the numbers 1, 101, 201</note>
        </notes>
        <segment state="translated">
          <source><ph id="1" equiv="%d" disp="%d"/> book</source>
          <target><ph id="1" equiv="%d" disp="%d"/> knjiga</target>
        </segment>
      </unit>
      <!-- the same for two, few and other -->
    </group>
    <unit id="u2" name="page.order.delivered">
      <notes>
        <note id="n1" category="i18n-previous">Delivered to %s</note>
      </notes>
      <segment state="initial" subState="i18n:stale">
        <source>Delivered to <ph id="1" equiv="%s" disp="%s"/> on <ph id="2" equiv="%s" disp="%s"/></source>
        <target>Dostavljeno: <ph id="1" equiv="%s" disp="%s"/></target>
      </segment>
    </unit>
  </file>
</xliff>
```

- A plain text is one `unit` with the key as its `name`. A plural text is a
  `group` with a `unit` for each form of the target language. The source in
  each is the source form for that category. It's the main form when the source
  has none, and when the source's leaves the count out and the target's can't:
  French `one` is 0 and 1, so it's never made from "One book".
- Verbs are placeholders (`<ph>`), so a translation tool can move them but not
  break them. When a translator changes their order or leaves one out, `Read`
  writes the explicit indexes (`%[2]d`) that `fmt` needs.
- In a text with verbs, and in a plural one, each `%%` is a placeholder too,
  shown as `%%`. So a percent sign that stands in the text of a translation was
  typed, and the unit needs work, whatever follows it: `Read` doesn't guess
  whether "%d" or "50%discount" is meant for a verb. The unit needs work as well
  when a placeholder isn't one of the source's and doesn't say which argument it
  stands for. A `%` in a text without verbs stays as it is.
- A unit with more than 10,000 placeholders and percent signs in them needs work,
  and isn't taken apart.
- A translation may print an argument more often than the source does. That
  placeholder shows its index (`disp="%[2]s"`), so it can be moved too.
- A stale unit has a note with the source text it was made from.
- `state="initial"` with a translation means it needs work, as `fuzzy` does. A
  segment with no `state` and a translation counts as finished, because some
  tools fill in the translation and leave `state` out.
- `Read` puts the segments of a unit back together, in the order the file gives
  them; a unit with only some of them translated needs work. It leaves out what
  other tools add: marks around parts of a text, and elements of other
  namespaces. A unit without a `name` has its `id` as the key.
- **Limits:** `Read`'s limit and its errors are those of `po` (§8.7). It takes
  versions 2.0 and 2.1 in UTF-8 only, refuses a file with a `DOCTYPE` or a key
  twice, and elements nested more than 32 deep, and never opens an address.

---

## 9. Startup sync

`Load` runs in one write transaction:

1. Checks the registry: empty keys, the same key with different texts or
   meta, and plural texts whose forms aren't right for the source language
   (§3.5). Every problem is reported at once, and nothing is written.
2. Stores the source locale's record if absent.
3. Refreshes the catalog: for each registered key, its current code text and
   meta, and clears its orphan mark. An older release's `Load` writes its own
   texts back; that's harmless, because registered keys never read text from
   the catalog.
4. Marks every catalog key that's no longer registered as orphaned. Nothing is
   deleted.
5. Warns about the configured default locale if it doesn't exist, and about
   every override that no longer fits its code's text (§5.2).

Overrides are never touched. A rollback followed by a roll forward leaves every
override in place. A `Dynamic` key that's no longer registered keeps rendering
its last text.

---

## 10. Tests

```go
package i18ntest

func New(tb testing.TB, source i18n.Locale, opts ...i18n.Option) *i18n.Translator // temp bbolt file, loaded; closed by tb.Cleanup
func Context(tb testing.TB, t *i18n.Translator, code string) context.Context      // ctx carrying t and that locale; fails tb if it doesn't exist
```

Both use the process's registry, so a component test sees the app's real keys.
`i18ntest.New` uses an empty `Config` (the default locale is the source).

---

## 11. Explicitly out of scope

- Who may edit, and the editing UI, the page that takes an uploaded file
  included.
- Translating errors, until the errors redesign.
- Locale-aware numbers and dates, ordinals ("3rd"), counts with decimals,
  gender, translation files in the repository, fallback chains beyond the base
  language ([roadmap](roadmap.md)). Plural forms, import and export were here
  until amendment I4 (§3.5, §8.6).
- Reading another library's store. Moving existing translations over is a
  one-off migration for the app, written against the layout in implementation.md.
- Reading an app's schema. The packages that own tables, enums, routes and
  settings write `labels/v1` files; i18n only turns them into keys (§3.4).

---

## 12. Former open questions (resolved 2026-11-12)

| # | Question | Resolution |
|---|----------|------------|
| 1 | Should the source locale's record (native name, flag) follow the code, or the store once created? | The store, like every other edit (§4.1) |
| 2 | May `Set` store an empty override, for example to hide a line in one deployment? | Yes: `""` is a value, stays empty even with `args` (§5.2), and `Reset` removes it |
| 3 | Should the default locale be Mutable in `i18nschema`? | Yes, so white-labeling can change it at runtime |

---

## 13. Amendments

| Date | Change |
|------|--------|
| 2026-11-12 | From [review 0001](reviews/0001-gemini-design-review.md): base-language step in §5.1; overrides that no longer fit are skipped, and fit allows indexed omission (§5.2, §8.2, §9); empty text stays empty; canonical locale codes (§6.1); `Match` (§6.2); `Cookie` and `ClearCookie` (§7); D1 names the catalog; single-transaction `Search`; failure behavior of `T`; `Dynamic` keys must be registered. Made in place, before the lock |
| 2026-11-12 | Locked by epistemer, with D1's override-only store and the proposed answers to §12 |
| 2026-11-13 | **The `labels` generator** ([ADR 0003](adr/0003-labels-generator.md)). i18n ships one generator, as data: a metafile and a template that the neozp generation driver runs. It reads every `labels/v1` file in the app and writes `zz_<package>_i18n.go` per package: a variable for each label that names one, and `L10n(path)` over the labels that have a path. It fails when one key has two texts in the app, or when a package declares a variable or a path twice. No new exported Go API and no new dependency (§2, §11). Direction chosen by epistemer: one generation pipeline over shared metadata, in place of each generator writing `i18n.Key` calls from its own template. What the file holds and what's checked decided by Claude; overturnable. In effect from v0.2.0 (§2, §3.4, §11) |
| 2026-11-14 | **Label arguments** (§5.2). An argument that implements `Ter` is rendered with the same context before the text is formatted, so a label passed as an argument shows in the request's locale instead of a struct dump; with no translator, its code text. Arguments render before `T` opens its read transaction and the text is formatted after it, because a nested bbolt read transaction in one goroutine can deadlock behind a waiting writer. Fit rules unchanged. Asked for by the errors package (its interface §9), which doesn't depend on it. Proposed by Claude, approved by epistemer on 2026-11-14. In effect from v0.3.0 |
| 2026-11-24 | **Public errors** (§8.5, D11). Confab's finding F29: `/admin/translations/xx` answered 500 "something went wrong", and a translation that dropped a `%d` was refused without saying why. Every error the `Translator` returns implements `TKer` and `Kind() string`, with a key under `errors.i18n.`, a detail argument and a kind; the variables, `errors.Is` and `Error()` are unchanged. The kind needs errors' amendment E1 (`KindOf` reads `Kind() string`), because i18n can't import errors. Direction by epistemer ("I1 yes, structurally", 2026-11-24); the details proposed by Claude and locked by epistemer as drafted on 2026-11-24 (all six errors, a detail argument each, the §8.5 table), relayed through the Confab session. Clarified by Claude from the pre-merge review: `ErrFormat`'s argument falls back to the code's text when that text can't be parsed. In effect from v0.4.0 |
| 2026-12-02 | **Amendment I2** (neozp D13, F35). `ErrUnknownLocale` is public itself: it implements `TKer` and `Kind() string` with the key `errors.i18n.no_locale` (no argument, `that language isn't available`, `not_found`), so an app that finds a locale missing returns the variable and `errors.T` shows it in the person's language and an API writer maps it to 404. `Translator.Locale` keeps `(Locale, bool)`; `errors.Is`, `errors.Unwrap` and every `Error()` are unchanged. The key is permanent. |
| 2026-12-22 | **Offered locales** (§6.4; [issue 18](https://github.com/epistemer/i18n/issues/18)). `SetOffered(code, on)` says whether visitors are given a locale, and `Offered()` lists those that are, the default first. `Middleware`, `Match` and `ParseAcceptLanguage` choose among them only, and `Cookie` and `SetCookie` refuse the others with `ErrUnknownLocale`; every other call sees every locale, and texts resolve as before. The default locale is always offered: turning it off is `ErrDefaultLocale`, a new variable whose errors are public as in §8.5. Before this, a locale was served from the moment it was created, and the only way to take it back deleted its texts. A field on `Locale` was considered and not chosen: a caller that builds a `Locale` to change its name would offer the language again by leaving the field out. The API was proposed by Claude and approved by epistemer as written in the issue; Claude chose the `errors.i18n.default_locale` key, text and kind, and `ErrUnknownLocale` for an invalid code. With nobody calling `SetOffered`, nothing changes. In effect from v0.6.0 |
| 2026-12-11 | **Amendment I3: `With`** (§3.1, §3.2). `Key` and `DynamicWrap` return `*Translatable`, which implements `TKer` and adds `With(args ...any) Ter`; the package function `With(t Ter, args ...any) Ter` covers any other `Ter`. The result renders the key with the recorded arguments when it renders, ignores arguments given to its `T`, and has no `K`, so a flash renders it to text instead of keeping only its key. Replaces `i18n.Static(L10nX.T(ctx, n))`, which rendered too early. Proposed by epistemer; placement, name, return type and argument rule decided by epistemer on 2026-12-11 (four combination modes considered; one `With` chosen, the others on the roadmap's Later list). Every neozp module compiles unchanged; outside them, a variable inferred from `Key` can no longer be reassigned another `TKer`. In effect from v0.7.0 |
| 2026-12-26 | **Clarified: a plain percent sign isn't a verb** (§5.2). `Set` refused "50% Rabatt" for "50% off", because `fmt` reads `% o` as a verb. The rule said "when the code's text has verbs" and didn't say what counts as one in a text that's shown without `args`. No new exported API; `T` is unchanged. Decided by Claude; overturnable. In effect from v0.7.1 |
| 2026-12-26 | **Amendment I4: plural texts and translation files** (§3.5, §5.4, §8, [ADR 0004](adr/0004-plurals-and-files.md)). `Plural` declares a text with a form for each of the language's plural categories, and its `T` takes the count as a parameter of its own. `SetForms` and `FormsOf` edit them, and `Entry.Stale` marks a translation whose source text changed. `Export`, `Preview` and `Import` move a locale's texts through plain data, which the packages `po` and `xliff` write and read. An edit made in the app after the export wins over the file, unless its key is named. The scope and the order (plural forms, PO, XLIFF) are epistemer's; the API was proposed by Claude and locked by epistemer as written on 2026-12-26. The plural texts and `Entry.Stale` are in effect from v0.8.0 (§3.5, §5.4, §8); `Export`, `Preview`, `Import` and `po` from v0.9.0 (§8.6, §8.7); `xliff` from v0.10.0 (§8.8). Clarified by Claude while building, from the design's review ([issue 27](https://github.com/epistemer/i18n/issues/27)): what stands for `Other` in a language without it, what `Stale` compares, one misfit form taking the others with it, and `T` without a translator |
| 2026-12-27 | **`Unit.Hidden`** (§8.6). An exported text that was hidden on purpose says so, which I4 promised a translator and `Unit` had no field for. Proposed by Claude, approved by epistemer on 2026-12-27. In effect from v0.9.0, with `Export` |
| 2027-01-02 | **Clarified: a numbered override of an older text** (§5.2). The rule allowed an index to leave an argument out, and didn't say what an index means once the code's text has another list of arguments. The store knows the text an override was saved for, so it's asked. No new exported API; `Entry.Misfit`, `Load`'s warning and `T` know it. Also §8.2 and §8.6: a hidden source text counts as the code's, and `Change.Stale` is what the store says ([issue 31](https://github.com/epistemer/i18n/issues/31)). Decided by Claude; overturnable, proposed for epistemer to see before the release |
