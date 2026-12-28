# i18n

Translations for Go web apps where each deployment owns its text.

Keys are declared in code with their default text. People edit any text at
runtime, the source language included, and an edit always beats the code. So
the library is as much a white-labeling mechanism as a translation library.
Edits live in [bbolt](https://github.com/etcd-io/bbolt) and are read on every
lookup, so they show at once.

> **Status: v0.1.** It works and it's tested on Linux, macOS and Windows. The
> API may still change before v1.0.0.

- **One declaration per text.** `var Welcome = i18n.Key("home.welcome", "Welcome")`
  sits next to its use, and `Welcome.T(ctx)` renders it in the request's
  locale.
- **The database wins.** A person's edit is never overwritten by a code
  default, a sync or an upgrade. Text nobody edited follows the code, so a
  changed default shows everywhere at once.
- **Nothing is lost by deploying.** Keys that leave the code are hidden, not
  deleted. A rollback followed by a roll forward keeps every translation.
- **Safe formatting.** Text is formatted only when arguments are passed, so a
  translator's `50%` stays `50%`. A translation must use the same format verbs
  as the code's text, and a stale one is skipped instead of printing
  `%!(EXTRA …)`.
- **Fast enough to call hundreds of times a page.** A lookup takes about
  1.4 µs, straight from bbolt, with no cache to invalidate.

## Quickstart

You need Go 1.26 or later.

```sh
mkdir hello && cd hello
go mod init example.com/hello
go get github.com/epistemer/i18n@latest go.etcd.io/bbolt
```

Save this as `main.go`:

```go
package main

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/epistemer/i18n"
	bolt "go.etcd.io/bbolt"
)

// Keys are package-level variables with their default text.
var (
	Welcome = i18n.Key("home.welcome", "Welcome")
	Hello   = i18n.Key("home.hello", "Hello, %s!")
)

func main() {
	db, err := bolt.Open("app.db", 0o600, &bolt.Options{Timeout: time.Second})
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	tr := i18n.New(db, i18n.Locale{Code: "en", NativeName: "English"}, nil)
	if err := tr.Load(); err != nil {
		log.Fatal(err)
	}

	// Translations are usually typed by people in an admin page. This seeds
	// French once, when the locale is first created, so later edits survive
	// restarts.
	err = tr.CreateLocale(i18n.Locale{Code: "fr", NativeName: "Fran\u00e7ais"})
	switch {
	case err == nil:
		for key, text := range map[string]string{"home.welcome": "Bienvenue", "home.hello": "Bonjour, %s !"} {
			if err := tr.Set("fr", key, text); err != nil {
				log.Fatal(err)
			}
		}
	case !errors.Is(err, i18n.ErrLocaleExists):
		log.Fatal(err)
	}

	page := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, Welcome.T(r.Context()))
		fmt.Fprintln(w, Hello.T(r.Context(), "Sara"))
	})
	log.Fatal(http.ListenAndServe("localhost:8080", tr.Middleware()(page)))
}
```

```console
$ go run . &
$ curl localhost:8080
Welcome
Hello, Sara!
$ curl -H "Accept-Language: fr-CA,fr;q=0.9" localhost:8080
Bienvenue
Bonjour, Sara !
```

`fr-CA` matched the `fr` locale through its base language. The middleware
tries the locale cookie first (`SetCookie` writes it for a language picker, which is a POST form: a
GET never changes state, [neozp D9](https://github.com/epistemer/neozp/blob/main/docs/decisions.md);
ui's `layout.LocaleMenu` is one),
then `Accept-Language`, then the configured default. It gives visitors only
the languages that are offered to them (see [Editing](#editing)).

## How text is chosen

For a key in a locale, `T` shows the first of:

1. the locale's own edit;
2. the edit in its base language (`ar` for `ar-EG`);
3. the edit in the source language, which is where a deployment's white-label
   changes live;
4. the code's text;
5. for a key looked up by name (`i18n.T(ctx, "some.key")`) that no release
   ever registered, the name itself.

Text is formatted with `fmt` only when arguments are passed. An argument
that is itself a label (any `Ter`) is rendered in the same locale first, so
`L10nHello.T(ctx, L10nServer)` translates both; use `%s` or `%v` for it.

A text that depends on a count is declared with `Plural` and the forms English
needs. `T` takes the count, and each translation has the forms of its own
language: Arabic has six, Japanese one.

```go
var L10nBooks = i18n.Plural("page.cart.books", i18n.Forms{One: "One book", Other: "%d books"})

L10nBooks.T(ctx, 3)     // "3 books"
L10nBooks.With(len(bs)) // a label with its count, for a component
```

A component that takes a label can show a key that needs arguments:
`With` records them, and the text renders when the component renders.

```go
components.Reply(w, r).Success(L10nReviewed.With(n))
```

For any other label, such as one from `L10n(path)`, use
`i18n.With(label, args...)`.

## Editing

An admin page is built on a few calls:
- `Search(code, Query)` lists keys with their text, the source text, whether
  they were edited, and what an edit was based on.
- `Set` and `Reset` change one key. A plural one takes `SetForms`, and
  `FormsOf(code)` lists the forms to ask a translator for, with examples of the
  numbers each is for.
- `Entry.Stale` marks a translation whose source text has changed since.
- `CreateLocale`, `UpdateLocale` and `DeleteLocale` manage locales.
- `SetOffered(code, false)` holds a new language back while it's being
  translated: staff see and edit it, and visitors don't get it. A language
  picker lists `Offered()`.
- `Export`, `Preview` and `Import` move a locale's texts through a file, for a
  translator who works in Poedit or another tool (below).
- `Orphans` and `Prune` clean up keys the code no longer has.

Who may edit, and the page itself, are up to the app.

### Files for translators

```go
import "github.com/epistemer/i18n/po"

// Download: the texts nobody has translated yet.
f, err := tr.Export("sl", i18n.Query{Match: i18n.Untranslated})
err = po.Write(w, f)

// Upload: show what would change, then save it.
f, err := po.Read(r, maxBytes)
changes, err := tr.Preview("sl", f)
changes, err = tr.Import("sl", f)
```

A text that someone edited in the running app after the export keeps that edit:
it's listed as a conflict, and the import overwrites it only when it's told its
key. An entry that doesn't fit is refused with its reason, and the others are
saved.

A translation agency usually asks for XLIFF. The package `xliff` has the same two
functions, for XLIFF 2.0.

## With cfgx

Apps configured with [cfgx](https://github.com/epistemer/cfgx) declare the
library's one setting with `i18nschema.Group()`: the default locale, which can
change at runtime. `i18nschema` is its own module:

```sh
go get github.com/epistemer/i18n/i18nschema@latest
```

The app then shares cfgx's bbolt file, and passes its generated settings as
the config:

```go
var English = i18n.Locale{Code: "en", NativeName: "English"}

tr := i18n.New(s.Store().DB(), English, s) // s is the command's *settings.Serve
```

[examples/basic](examples/basic) is a complete app with an end-to-end test.

## Generated labels

Code generators don't write `i18n.Key` calls. They write their labels as
data, `labels/v1` files, and i18n's `labels` generator turns them into keys.
[genx](https://github.com/epistemer/genx) runs both; switch the generator on
in the app's `genx.yaml`:

```yaml
use:
  - github.com/epistemer/i18n: [labels]
```

For cfgx's settings, add `.Labels()` to the schema's `App` and name cfgx as
a producer: genx's README has the steps. Each package with labels gets
`zz_<package>_i18n.go`, which declares the variable each label names (cfgx
names them after its getters) and `L10n(path)` to find one by name:

```go
settings.L10nServerAddr.T(ctx) // "Listen address", or its translation
```

The generator stops the run when one key has two texts in the app, or a
package declares a name twice, and names the producers involved. Interface
§3.4 has the details.

## Testing

`i18ntest.New(t, source)` (import `github.com/epistemer/i18n/i18ntest`)
gives a loaded Translator on a temporary store, and
`i18ntest.Context(t, tr, "ar")` a context in that locale.

## Documentation

- [docs/interface.md](docs/interface.md): the full API contract.
- [docs/implementation.md](docs/implementation.md): how it's built.
- [docs/roadmap.md](docs/roadmap.md): what's next, including ideas left out
  of v1 (locale-aware formatting, more file formats).
- [CHANGELOG.md](CHANGELOG.md).

Part of the neozp framework, alongside cfgx. License: [MIT](LICENSE). The plural
rules are data from [Unicode's CLDR](https://cldr.unicode.org), under the
[Unicode License](internal/plural/cldr/LICENSE).
