---
name: i18n
description: How to use i18n (github.com/epistemer/i18n), the neozp framework's translation and white-labeling library. Use it when declaring translation keys (i18n.Key) or texts that depend on a count (i18n.Plural), rendering text with T(ctx) in templ templates, handlers or background jobs, wiring the locale middleware or cfgx's i18nschema, building an admin page that edits translations or manages locales (Set, SetForms, Reset, Search, CreateLocale, Prune), exchanging translations as PO or XLIFF files (Export, Preview, Import, packages po and xliff), or testing code that renders translated text (i18ntest).
---

# Using i18n

Written for **i18n v0.10.0**, which adds the package `xliff` (interface §8.8).
v0.9.0 added translation files: `Export`, `Preview`, `Import` and the package
`po` (§8.6, §8.7). v0.8.0 added plural texts (`Plural`, `SetForms`,
`FormsOf`, `ErrForms`; interface §3.5, §5.4, amendment I4) and `Entry.Stale`.
v0.7.1 fixes translating a text with a plain percent sign. v0.7.0 added `With`, a label with its
arguments recorded (interface §3.2, amendment I3). v0.6.0 added `SetOffered`,
`Offered` and `ErrDefaultLocale` (§6.4). v0.5.0 makes `ErrUnknownLocale` public itself
(interface §8.5, amendment I2): an app that finds a locale missing returns it. v0.4.0 makes the `Translator`'s
errors public (interface §8.5): with errors v0.2.0 they show to people with
a kind. v0.3.1 only renamed the internal
protobuf file to `i18n_records.proto`, so i18n can share a program with
another library's `records.proto`; v0.3.0 renders label arguments in the
request's locale (interface §5.2); v0.2.0 added the `labels` generator
(§3.4). Require at least v0.3.1 alongside any library that ships a
`records.proto`. Look at the version in the app's go.mod; if it's
newer, read the repo's CHANGELOG.md for changes since then. The source is
`https://github.com/epistemer/i18n`. docs/interface.md is the full contract, and
[reference.md](reference.md) lists every identifier.

Release tags this skill is written for: `v0.5.0`, `v0.6.0`, `v0.7.0`, `v0.7.1`, `v0.8.0`, `v0.9.0`, `v0.10.0`, `i18nschema/v0.1.0`.

This file covers the model, the workflow, the rules and the gotchas.

## The model in five lines

1. A key is declared once in Go, with its default text in the **source
   language** (English): `var L10nTitle = i18n.Key("page.home.title", "Welcome")`.
2. The store (bbolt) holds only what **people wrote**: an override per key
   and locale. Text nobody edited always shows the code's current text.
3. **The database wins.** An override always beats the code, the source
   language included. That's the white-labeling mechanism: a deployment
   rewrites `branding.title`, and no deploy undoes it.
4. `T` resolves in order: the locale's override → its base language's (`ar`
   for `ar-EG`) → the source language's → the code's text → the key's name
   (only for a name no release ever registered).
5. `T` reads bbolt on every call (about 1.4 µs). Edits show at once, and
   there's no cache to invalidate.

## The shape of an app

```go
// Declared next to their use, at package level.
var (
	L10nTitle = i18n.Key("page.orders.title", "Orders")
	L10nCount = i18n.Key("page.orders.count", "Showing %d orders")
)

// Startup (with cfgx: s is the command's *settings.Serve)
var English = i18n.Locale{Code: "en", NativeName: "English", FlagCode: "us"}
tr := i18n.New(s.Store().DB(), English, s, i18n.WithLogger(logger))
if err := tr.Load(); err != nil { return err } // after all packages are initialized, before serving

// HTTP
handler = tr.Middleware()(mux)                          // net/http
e.Use(echo.WrapMiddleware(tr.Middleware()))            // echo
dash.Use(echo.WrapMiddleware(tr.Middleware(i18n.IgnoreAcceptLanguage())))

// Rendering (templ, handlers): the context carries the translator and locale
{ L10nTitle.T(ctx) }
L10nCount.T(ctx, n)
```

The cfgx side: `var I18n = i18nschema.Group()` in the schema, `Uses(I18n)` on
the command, and an `App.Store(...)` key, because `i18n.default_locale` is
Mutable. `i18nschema` is its own module:
`go get github.com/epistemer/i18n/i18nschema`. The generated settings type
satisfies `i18n.Config`; add `var _ i18n.Config = (*settings.Serve)(nil)` to
catch a mismatch at compile time. See the cfgx skill for the schema side, and
`https://github.com/epistemer/i18n/blob/main/examples/basic` for a complete app.

## The workflow for a new text

1. Declare the key at package level, in the package that renders it, with
   the English text. Generated texts (tables, enums, routes, cfgx settings)
   get theirs from i18n's `labels` generator, below.
2. Render it with `.T(ctx)`, or `.T(ctx, args...)` when the text has verbs.
3. Nothing else. The next `Load` adds the key to the catalog. Every locale
   shows the English until someone translates it in the admin page.

Don't write translations from code. Translations are typed by people into the
running deployment. The only exception is seeding a locale the moment you
create it (below).

## Naming keys

Dotted, lowercase namespaces, stable forever:

| Kind | Pattern | Example |
|---|---|---|
| Page text | `page.<page>.<name>` | `page.orders.title` |
| Shared components | `component.<component>.<name>` | `component.pagination.next` |
| Table and column labels (generated) | `table.<table>[.<Field>]` | `table.shop_order.Order_CreatedAt` |
| Enum values (generated) | `enum.<type>.<value>` | `enum.order_status.paid` |
| Routes (generated, with meta) | `route.<key>` | `route.orders.index` |
| Settings labels (cfgx's `App.Labels`, through genx) | `settings.<path>`, enum values `settings.<key path>.<value>` | `settings.server.port` |
| Model field labels | `model.<type>.fields.<field>` | `model.points.fields.value` |
| Branding (white-label) | `branding.<name>` | `branding.title` |
| Emails, notifications | `emails.<flow>.<part>`, `push.<flow>.<part>` | `emails.order_shipped.subject` |

**A key is permanent once anything stores it** (a stored record that holds its
name, say). Renaming a key creates a new key. The old one becomes an orphan,
and its translations stay behind under the old name.

## Rules

- **`Key` only in package-level variable initializers.** `Load` freezes the
  registry, and a later `Key` panics with the key's name. Never call `Key`
  inside a function, an `init()`, or a test body.
- **Same key, same text.** Registering a key twice with different text or
  meta fails `Load`, which lists every conflict at once.
- **Formatting happens only when args are passed.** `L10nX.T(ctx)` returns
  the text as is, so `50%` is safe. With args, the text goes through
  `fmt.Sprintf`. A plain percent sign, as in "50% off", can be translated
  freely (v0.7.1; before it, `Set` refused with `ErrFormat`).
- **A label as an argument renders in the same locale** (v0.3.0). Any `Ter`
  among the args (a key, a `Static*`, a public errors value) is rendered with
  the same context before formatting: `L10nHello.T(ctx, settings.L10nServer)`
  translates both. Use `%s` or `%v` for it; `Ter` wins over `error` and
  `Stringer`. It renders outside `T`'s read transaction, so a label argument
  is safe. Before v0.3.0 it printed a struct dump: pass `.T(ctx)` yourself.
- **Verbs must fit.** `Set` rejects a translation whose verbs differ from the
  code's text (`ErrFormat`). A translation may reorder or omit arguments only
  with explicit indexes (`%[2]s … %[1]d`). Write a literal `%` as `%%` when the
  text has verbs. If the code's verbs change later, `T` skips overrides that
  no longer fit (`Entry.Misfit` flags them) rather than printing
  `%!(EXTRA …)`. Newer than v0.10.0: an override with an index that was saved for
  a text with another number of arguments doesn't fit either, since its numbers
  may name others by now. So **to add an argument, put it last** in the call and
  number the code's text: from `"Your code is %s"` to
  `"%[2]s: your code is %[1]s"`. Where two arguments of one verb change places, give
  the text a new key: nothing can tell.
- **A text that depends on a count is a `Plural`** (v0.8.0), never two keys and
  an `if n == 1`: other languages have up to six forms.
  `var L10nBooks = i18n.Plural("cart.books", i18n.Forms{One: "One book", Other: "%d books"})`,
  then `L10nBooks.T(ctx, n)`, or `L10nBooks.With(n)` for a component.
  - Give the forms the source language uses, English `One` and `Other`. `Load`
    lists every form that's missing, isn't the language's, or has other verbs.
  - The count is the first argument (`%[1]d`), other arguments follow it. A
    form for one number only may leave the count out, and nothing else. A
    literal `%` is `%%` in every form.
  - It's a `*Counted`, not a `Ter`: a component gets it through `With(n)`.
  - `T(ctx, "cart.books", n)` and `Dynamic` work by name; without a whole number
    first they give the `Other` form unformatted.
  - Changing a `Key` to a `Plural` keeps its translations: each shows for every
    count until someone saves forms. The verbs have to stay the same.
  - A text that reads well for any number ("Orders: %d") can stay a `Key`.
- **`Ter` is the UI's label type.** Components take an `i18n.Ter`, not a
  string. Wrap data that isn't translated with `i18n.Static(s)`,
  `StaticInt(n)`, `StaticDate(t)` and the like. Use `StaticStringer` for
  `decimal.Decimal`.
- **A key that needs arguments, given to a component:** record them with
  `With` (v0.7.0): `Success(L10nReviewed.With(n))`. The text is looked up and
  formatted when the component renders, in the visitor's locale, and
  arguments given to the result's `T` are ignored. For any other `Ter`, such
  as an enum's label, `i18n.With(t, n)` does the same. Never
  `Success(i18n.Static(L10nReviewed.T(ctx, n)))`, which renders too early.
  Before v0.7.0, wrap the render in an `i18n.Tfunc`.
  The result has no `K()`, so a flash renders it to text instead of keeping
  a key without its arguments. For an error with arguments, use the errors
  package's `Def1`–`Def3` `With`.
- **Keys known only at runtime** (stored in data): `i18n.Dynamic(name)` or
  `i18n.DynamicWrap(name)`. The key must still be registered with `Key`
  somewhere, or it's neither editable nor protected from `Prune`. Text that
  people create as data (a category's name) is not a translation key.

## Locales

- The **source** locale is the language of the code's texts. It's passed to
  `New`, its code never changes, and it can't be deleted.
- The **default** locale is what visitors get when nothing else matches. It
  comes from config (`I18nDefaultLocale()`); `""` means the source. It's per
  deployment, and it's Mutable through cfgx.
- **Offered** (v0.6.0): a locale can exist without visitors getting it.
  `tr.SetOffered(code, false)` holds it back while staff translate it, and
  `tr.SetOffered(code, true)` gives it to visitors on the next request. A new
  locale is offered, so call it right after `CreateLocale`.
  - For visitors it's missing: the middleware, `Match` and
    `ParseAcceptLanguage` pass it over, and `Cookie` and `SetCookie` give
    `ErrUnknownLocale`. Don't write your own `Accept-Language` negotiation or
    keep your own list.
  - For staff it's a locale like any other: `Locales`, `Locale`, `Codes(ctx)`,
    `Set`, `Reset` and `Search` see it. To show a page in it, use
    `i18n.WithContext(ctx, tr, l)` with the `l` from `tr.Locale(code)`.
  - Texts resolve as always: an offered `fr-CA` falls back to an `fr` that
    isn't offered.
  - The default locale is always offered. `SetOffered(code, false)` for it is
    `ErrDefaultLocale` (`conflict`), and a locale that becomes the default
    counts as offered while it is.
- Codes are BCP 47, canonicalized on the way in (`AR-eg` → `ar-EG`).
- The middleware's order: the locale cookie (`i18n-language`), then
  `Accept-Language` unless `IgnoreAcceptLanguage()`, then the default. Use
  `IgnoreAcceptLanguage` where the deployment's choice must beat the browser,
  typically a dashboard.
- A locale picker lists `i18n.FromContext(ctx).Offered()`, the default first
  (v0.6.0; `i18n.Codes(ctx)` before it, which lists every locale,
  offered or not). `FromContext` is nil without a translator.
- The picker is a POST form (a GET never changes state, neozp D9; ui's
  `layout.LocaleMenu` is one), whose handler calls `tr.SetCookie(w, code)`
  (`ErrUnknownLocale` for a code that isn't an offered locale), and
  `tr.ClearCookie(w)` to go back to the browser's choice. The cookie isn't `Secure` and is readable by scripts: on HTTPS,
  take `c, err := tr.Cookie(code)`, set `c.Secure = true` (and `Domain` if
  needed), then `http.SetCookie(w, c)`, and clear it with the same
  attributes.
- `i18n.Code(ctx)` returns the request's `Locale` value. Use `.RTL` for
  `<html dir>` and `.Code` for `<html lang>`. `i18n.Codes(ctx)` lists every
  locale, for pages staff translate on.

## Generated labels (genx)

A package that generates code doesn't write `i18n.Key` calls: it writes a
`labels/v1` file, and i18n's trivial generator `labels` (`genx.meta.yaml`
and `labels.go.tmpl` in i18n's root package) writes
`zz_<package>_i18n.go` from every such file. Switch it on in the app's
`genx.yaml`:

```yaml
use:
  - github.com/epistemer/i18n: [labels]
```

- Per label: a package-level `var` when the label has one, `_ = i18n.Key(...)`
  when it has neither var nor path, and an entry in `l10n` with `L10n(path)`
  when it has a path. Labels keep their files' order; files for one package
  merge in path order. A package with no labels gets no file.
- It refuses one key with two texts across the app, a var or path twice in
  a package, and one directory with two package names, naming the producers.
- Tests of the generator live in i18n's nested module `labels/`
  (`genxtest.Render`). See the genx skill for the manifest and commands.

## Outside a request

Background jobs, emails and push notifications have no middleware. Attach
the recipient's locale yourself:

```go
ctx = i18n.WithContext(ctx, tr, tr.Match(customer.Locale))
subject := L10nAcceptedSubject.T(ctx)
```

`Match` tries the exact code, then its base language, then the default, among
offered locales. Use `ParseAcceptLanguage` only for a real header value. With no translator in the
context, `T` returns the code's text, which is what tests and early startup
see.

## An admin page (editing)

| Need | Call |
|---|---|
| List or search keys of a locale | `tr.Search(code, i18n.Query{Contains: q, Offset: o, Limit: n})` |
| Global search over routes | `Query{Prefix: "route.", Match: func(e i18n.Entry) bool { /* decode e.Meta */ }}` |
| Save an edit | `tr.Set(code, key, text)` (`ErrInvalidCode`, `ErrUnknownKey`, `ErrFormat`, `ErrUnknownLocale`) |
| Save an edit of a plural text (`Entry.Plural`, v0.8.0) | `tr.SetForms(code, key, forms)`: every form of `i18n.FormsOf(code)` and no other (`ErrForms` names them; `Set`'s errors too). `Set` on a plural key is `ErrForms` |
| Fields for its forms | one per `i18n.FormsOf(code)`: label it with `f.Examples` ("3, 4, 5, 103"), fill it with `entry.Forms.Get(f.Form)`, collect with `forms.Set(f.Form, text)` |
| Find translations to look at again (v0.8.0) | `Query{Match: func(e i18n.Entry) bool { return e.Stale \|\| e.Misfit }}`; saving a stale one again, changed or not, clears it |
| Show its error | `errors.T(ctx, err)` and `errors.KindOf(err).Status()` (github.com/epistemer/errors v0.2.0): e.g. 404 "there's no locale with the code xx", 400 "the translation's placeholders must match the original's: %d" |
| Undo an edit | `shown, err := tr.Reset(code, key)` returns the text that now shows |
| Manage locales | `CreateLocale`, `UpdateLocale`, `DeleteLocale` (deleting drops its edits) |
| Hold a language back from visitors until it's translated (v0.6.0) | `SetOffered(code, false)`, later `SetOffered(code, true)` (`ErrUnknownLocale`, `ErrDefaultLocale`); compare `Locales()` with `Offered()` to show which are held back |
| Clean up removed keys | `tr.Orphans()` previews; `tr.Prune()` deletes them and their edits |

`Entry` gives the key, the text shown, the source text, whether this locale
has its own edit (`Override`), what the edit was based on (`Base`), whether it
no longer fits (`Misfit`), whether the source text changed since (`Stale`), and
the key's `Meta`. For a plural text, `Text`, `Source` and `Base` hold `Other` (or
the last form the language has), and `Forms`, `SourceForms` and `BaseForms` all
of them; a plain text is in `Other` there. Authorization and the page
itself are the app's job.

## Files for translators (v0.9.0)

```go
import "github.com/epistemer/i18n/po"

f, err := tr.Export("sl", i18n.Query{Match: i18n.Untranslated}) // or NeedsReview, or everything
err = po.Write(w, f)                                             // text/x-gettext-translation, sl.po

f, err := po.Read(file, maxBytes)          // from a setting; 0 is 16 MiB
changes, err := tr.Preview("sl", f)        // writes nothing: show it first
changes, err = tr.Import("sl", f, keys...) // keys: the conflicts where the file should win
```

- Show `changes.Of(i18n.ChangeConflict)` with `Old` (someone's edit since the
  export) beside `New` (the file's) and let the person choose; pass only the keys
  they chose. Never pass every conflict unasked.
- `Import` returns what it did, which can differ from the preview when someone
  edited in between: show that, not the preview.
- `ChangeRefused` has the reason in `Err`, public: `errors.T(ctx, c.Err)`.
  `ChangeUnfinished` is an entry still marked fuzzy, or `initial` in XLIFF.
- `xliff.Write` and `xliff.Read` (v0.10.0) are the same two calls for XLIFF 2.0
  (`application/xliff+xml`, sl.xlf), which agencies ask for. Offer PO to someone
  who translates in Poedit. In an XLIFF file a verb is a placeholder the
  translator can move; `Read` writes the `%[2]d` that needs. In a text with verbs
  each percent sign is one too, and a typed one makes the entry unfinished.
- An empty translation means "not translated": an import never deletes a text or
  hides one. Do that with `Reset` and `Set`.
- `Read` and `Preview` fail for the whole file with `ErrFileSize`,
  `ErrFileSyntax` (with the line), `ErrFileLocale` or `ErrFilePlurals`. Put them
  on the upload field.
- Every upload needs a new export: what an import saves counts as an edit.
- Don't seed translations from a file in the repository at startup. A file goes
  through a person's preview.
- Another format is a package that turns `i18n.Translations` into it and back,
  with `i18n.FileError(line, detail)` for a file it can't read.

**Seeding a locale:** write translations only when `CreateLocale` succeeds,
never on every boot:

```go
switch err := tr.CreateLocale(french); {
case err == nil:
	_ = tr.Set("fr", "page.home.title", "Bienvenue") // first creation only
case !errors.Is(err, i18n.ErrLocaleExists):
	return err
}
```

Calling `Set` at every startup overwrites what people edited. That's the
one bug this library exists to prevent.

## Tests

```go
tr := i18ntest.New(t, i18n.Locale{Code: "en", NativeName: "English"}) // temp store, loaded
_ = tr.CreateLocale(i18n.Locale{Code: "fr"})
_ = tr.Set("fr", "page.home.title", "Bienvenue")
ctx := i18ntest.Context(t, tr, "fr") // derived from t.Context()
```

- Keys used by tests are declared at package level, in test files too.
- `i18ntest.New` calls `Load`, which freezes the process's registry. After
  that, nothing in the test binary may call `Key`.
- For HTTP, wrap the handler in `tr.Middleware()` and use `httptest`.

## Gotchas

- **`Load` before serving, after all imports are initialized.** Without it,
  `Search` and `Orphans` see a stale catalog. Translations still render.
- **bbolt allows one process per file.** The translator shares cfgx's store
  file, so a second process (a CLI while `serve` runs) can't open it.
- **A rollback loses nothing.** Keys gone from the code become orphans and
  keep their edits until `Prune`. Don't `Prune` as routine; prune after a
  removal is final.
- **An unknown key renders as its own name,** unformatted. A typo in a
  `Dynamic` name shows the raw key on the page.
- **`ClearCookie` matches only the default cookie.** If the app set `Domain`
  or `Secure` on the cookie from `tr.Cookie(code)`, clear it with the same
  attributes.
- **The `Translator`'s errors are public** (v0.4.0, interface §8.5). Every
  error it returns implements `TKer` and `Kind() string`, with a key under
  `errors.i18n.` (permanent, editable like any key) and one detail: the
  code, the key, or `ErrFormat`'s verbs. Show them with
  github.com/epistemer/errors: `errors.T(ctx, err)` for the message,
  `errors.KindOf(err)` for the status (`not_found` for an unknown locale or
  key, `invalid` for a bad code or a misfit, `conflict` for an existing or
  the source locale, and for holding back the default). Before errors v0.2.0, `KindOf` gives 500. Don't map
  them by hand. `Error()` is unchanged, and `errors.Is(err, i18n.ErrX)`
  works as before. A bare `i18n.ErrX` that you return yourself isn't
  public, with one exception (v0.5.0, I2): **`i18n.ErrUnknownLocale` is public
  itself** (key `errors.i18n.no_locale`, "that language isn't available", kind
  `not_found`, no argument). When `tr.Locale(code)` reports false, return it
  (or wrap it with `%w`): `errors.T` shows it in the person's language and an
  API writer maps it to 404. Don't declare your own error for it. The other
  bare variables stay `Unknown`.
- **Other errors aren't translated by this library.** That's
  github.com/epistemer/errors (its own skill). An error passed as an
  argument renders here only if it's itself a `Ter`. A wrapped one
  (`fmt.Errorf("…: %w", ErrX)`) isn't, so fmt prints its `Error()`,
  internals included. Show errors with `errors.T(ctx, err)`, or put one in
  a message through an `errors.Key1[error]` declaration.

## Working with Gemini (agy)

agy reads workspace skills from `.agents/skills/`, so this file has an
identical copy at `.agents/skills/i18n/SKILL.md`, and the repository's
`GEMINI.md` tells Gemini to read it. When you brief Gemini on i18n code, name
that path and ask it to read the file first; don't paste the file into the
brief.

## Keeping this skill current

This file lives in i18n's repository at `.claude/skills/i18n/SKILL.md`
(https://github.com/epistemer/i18n), with an identical copy for agy at
`.agents/skills/i18n/SKILL.md`. When the exported API changes, update this file
and [reference.md](reference.md) in the same pull request and copy both over
the `.agents` copies. When you
prepare a release, bump the "Written for" line and add the new tag to the
line "Release tags this skill is written for:". CI (neozp's
`tools/agents/check`) fails when the copies differ, when the API changed but
this file didn't, and when a release or a pushed tag isn't on that line. Apps vendor
it with neozp's `tools/skills/sync`.
