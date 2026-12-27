# i18n v0.10.0 reference

What v0.6.0 and later added is marked so.

`go doc github.com/epistemer/i18n <Name>` has the authoritative text. Package
`i18n` unless noted.

## Keys and labels

| Identifier | Signature | Notes |
|---|---|---|
| `Key` | `func Key(key, text string, meta ...byte) *Translatable` | Package-level only; panics after `Load`. Returned a `TKer` before v0.7.0 |
| `Plural` (v0.8.0) | `func Plural(key string, text Forms, meta ...byte) *Counted` | A text that depends on a count. `Key`'s rules; `Load` checks the forms against the source language |
| `*Counted` (v0.8.0) | `K() string`; `T(ctx context.Context, n int, args ...any) string`; `With(n int, args ...any) Ter` | Not a `Ter`. `n` is the text's first argument; a negative one uses its absolute value's form. `With` of a nil one is nil |
| `Forms` (v0.8.0) | `struct{ Zero, One, Two, Few, Many, Other string }`; `Get(Form) string`; `(*Forms).Set(Form, string)` | An unknown form reads as `""` and isn't set |
| `Form` (v0.8.0) | `string`: `FormZero`, `FormOne`, `FormTwo`, `FormFew`, `FormMany`, `FormOther` | CLDR's names: `"zero"` to `"other"` |
| `FormsOf` (v0.8.0) | `func FormsOf(code string) []FormUse` | `FormUse{Form Form; Examples []int; Single bool}`, in CLDR's order. `Other` alone for a language CLDR doesn't list |
| `Ter` | `interface{ T(ctx context.Context, args ...any) string }` | The UI's label type |
| `Ker` | `interface{ K() string }` | |
| `TKer` | `interface{ Ter; Ker }` | What `Key` and `DynamicWrap` return |
| `*Translatable` (v0.7.0) | implements `TKer`; `With(args ...any) Ter` | A key with its arguments recorded, for a component that takes a `Ter`. The result ignores arguments given to its `T` and has no `K`; `With` of a nil one is nil |
| `With` (v0.7.0) | `func With(t Ter, args ...any) Ter` | The same for any `Ter`; nil for a nil one |
| `Tfunc` | `func(ctx context.Context, args ...any) string` | Adapts a function to `Ter` |
| `T` | `func T(ctx context.Context, key string, args ...any) string` | A key by name. Any `Ter` among `args` renders in the same context first (v0.3.0) |
| `Dynamic` | `func Dynamic(key string) Ter` | Looks the key up at render time |
| `DynamicWrap` | `func DynamicWrap(name string) *Translatable` | A handle for a runtime name |

## Static adapters (never translated)

`Static(string)`, `StaticOptional(*string)` (nil renders `NoneString`),
`StaticInt(int)`, `StaticInt32`, `StaticInt64`,
`StaticFloat64(f float64, fmt byte, prec, bitSize int)`, `StaticBool`,
`StaticDate(time.Time)` (`2006-01-02`), `StaticStringer(fmt.Stringer)` (nil
renders `NoneString`), `StaticOptionalInt(*int, none string)`,
`StaticOptionalInt32`, `StaticOptionalInt64`,
`StaticOptionalFloat64(f *float64, fmt byte, prec, bitSize int, none string)`.
`var NoneString = " - "` is read at render time, so set it at startup.

## Setup

| Identifier | Signature | Notes |
|---|---|---|
| `New` | `func New(db *bbolt.DB, source Locale, cfg Config, opts ...Option) *Translator` | `db` must be open; never closed by the library. `cfg` may be nil |
| `(*Translator).Load` | `func (t *Translator) Load() error` | Freezes the registry, syncs the catalog, marks orphans, logs misfits and a missing default |
| `Config` | `interface{ I18nDefaultLocale() string }` | Satisfied by cfgx settings that use `i18nschema.Group()` |
| `WithLogger` | `func WithLogger(l *slog.Logger) Option` | Default `slog.Default()` |
| `WithBucket` | `func WithBucket(name string) Option` | Top-level bbolt bucket; default `"i18n"` |
| `WithCookie` | `func WithCookie(name string) Option` | Locale cookie; default `"i18n-language"` |
| `i18nschema.Group` | `func Group() *dsl.GroupDef` | Separate module. Key `i18n.default_locale`, Mutable; getter `I18nDefaultLocale()` |

## Context

| Identifier | Signature | Notes |
|---|---|---|
| `WithContext` | `func WithContext(ctx context.Context, t *Translator, l Locale) context.Context` | |
| `FromContext` | `func FromContext(ctx context.Context) *Translator` | nil if none |
| `Code` | `func Code(ctx context.Context) Locale` | `Locale{}` without a translator |
| `Codes` | `func Codes(ctx context.Context) []Locale` | Every locale, sorted, offered or not; nil without a translator |

## Locales

```go
type Locale struct {
	Code       string // canonical BCP 47
	NativeName string
	FlagCode   string // optional, for UIs
	RTL        bool
}
```

| Method | Signature | Errors |
|---|---|---|
| `Source` | `() Locale` | |
| `Default` | `() Locale` | Falls back to the source |
| `Match` | `(code string) Locale` | Exact, base language, default; among offered locales (v0.6.0) |
| `Locales` | `() []Locale` | Sorted; the source is always present |
| `Locale` | `(code string) (Locale, bool)` | |
| `CreateLocale` | `(l Locale) error` | `ErrInvalidCode`, `ErrLocaleExists` |
| `UpdateLocale` | `(l Locale) error` | `ErrInvalidCode`, `ErrUnknownLocale` |
| `DeleteLocale` | `(code string) error` | `ErrInvalidCode`, `ErrSourceLocale`, `ErrUnknownLocale` |
| `Offered` (v0.6.0) | `() []Locale` | What visitors are given: the default first, then sorted by code. For a picker |
| `SetOffered` (v0.6.0) | `(code string, on bool) error` | `ErrUnknownLocale` (an invalid code too), `ErrDefaultLocale` for the default with `false` |

## HTTP

| Method or function | Signature | Notes |
|---|---|---|
| `Middleware` | `(opts ...MiddlewareOption) func(http.Handler) http.Handler` | Cookie → `Accept-Language` → default; one read per request; sets `Vary: Accept-Language` when the header takes part |
| `IgnoreAcceptLanguage` | `func IgnoreAcceptLanguage() MiddlewareOption` | |
| `ParseAcceptLanguage` | `(header string) Locale` | For header values only |
| `Cookie` | `(code string) (*http.Cookie, error)` | One year, `Path=/`, `SameSite=Lax`, not `Secure`, readable by scripts (set `Secure`/`Domain` before writing it on HTTPS); `ErrUnknownLocale`, also for a locale that isn't offered (v0.6.0) |
| `SetCookie` | `(w http.ResponseWriter, code string) error` | |
| `ClearCookie` | `(w http.ResponseWriter)` | |

## Editing

| Method | Signature | Errors and notes |
|---|---|---|
| `Set` | `(code, key, text string) error` | `ErrInvalidCode`, `ErrUnknownKey`, `ErrFormat`, `ErrUnknownLocale`, and `ErrForms` for a plural key (v0.8.0). `""` is a valid override |
| `SetForms` (v0.8.0) | `(code, key string, text Forms) error` | `Set`'s errors. All the language's forms and no other, or none at all to show nothing. A plain key takes only `Other` |
| `Reset` | `(code, key string) (string, error)` | `ErrInvalidCode`, `ErrUnknownLocale`. Returns the text now shown (`Other`, or the last form, for a plural key, whose forms are all removed) |
| `Search` | `(code string, q Query) ([]Entry, error)` | `ErrInvalidCode`, `ErrUnknownLocale`. Sorted by key; registered keys only; one read transaction |
| `Orphans` | `() ([]string, error)` | Keys gone from the code |
| `Prune` | `() ([]string, error)` | Deletes the orphans and all their overrides |

```go
type Query struct {
	Prefix   string           // keys starting with this
	Contains string           // case-insensitive, in the key, or any form of Text or Source
	Match    func(Entry) bool // applied before Offset and Limit
	Offset   int
	Limit    int // 0 means no limit
}

type Entry struct {
	Key      string
	Text     string // what T shows in this locale, unformatted
	Source   string // what T shows in the source locale
	Override bool   // this locale has its own edit
	Base     string // the source text the edit was based on
	Misfit   bool   // the edit no longer fits the code's verbs
	Meta     []byte

	// v0.8.0
	Plural                        bool  // edit it with SetForms
	Forms, SourceForms, BaseForms Forms // of Text, Source and Base; a plain text is in Other
	Stale                         bool  // the source text changed since the edit was made
}
```

## Files (v0.9.0)

| Identifier | Signature | Errors and notes |
|---|---|---|
| `(*Translator).Export` | `(code string, q Query) (Translations, error)` | `ErrInvalidCode`, `ErrUnknownLocale`. For the source locale: the code's text beside the deployment's edits |
| `(*Translator).Preview` | `(code string, f Translations) (Changes, error)` | Those and `ErrFileLocale`. Writes nothing |
| `(*Translator).Import` | `(code string, f Translations, overwrite ...string) (Changes, error)` | The same. One transaction |
| `Untranslated`, `NeedsReview` | `func(e Entry) bool` | For `Query.Match`: no override; `Stale` or `Misfit` |
| `Changes.Of` | `(kind ChangeKind) Changes` | |
| `FileError` | `func FileError(line int, detail string) error` | An `ErrFileSyntax`, for a format of your own |
| `po.Write` | `func Write(w io.Writer, f i18n.Translations) error` | |
| `po.Read` | `func Read(r io.Reader, limit int64) (i18n.Translations, error)` | 0 is 16 MiB. `ErrFileSize`, `ErrFileSyntax`, `ErrFilePlurals` |
| `xliff.Write` (v0.10.0) | `func Write(w io.Writer, f i18n.Translations) error` | XLIFF 2.0 |
| `xliff.Read` (v0.10.0) | `func Read(r io.Reader, limit int64) (i18n.Translations, error)` | 2.0 and 2.1. `ErrFileSize`, `ErrFileSyntax` |

```go
type Translations struct {
	Source, Locale string
	Exported       time.Time // zero when a file doesn't say
	Units          []Unit
}
type Unit struct {
	Key       string
	Plural    bool
	Source    Forms // what the source locale shows; a plain text is in Other
	Previous  Forms // the source text a stale translation was made from
	Text      Forms // empty when there is none
	NeedsWork bool
	Hidden    bool // empty on purpose
}
type Change struct {
	Key      string
	Plural   bool
	Kind     ChangeKind // ChangeAdded, ChangeEdited, ChangeConfirmed: saved; ChangeConflict, ChangeUnfinished, ChangeRefused: not
	Old, New Forms
	Stale    bool  // made from a source text that changed since the export
	Err      error // why it's refused; public
}
```

## Errors

`ErrInvalidCode`, `ErrUnknownLocale`, `ErrLocaleExists`, `ErrSourceLocale`,
`ErrUnknownKey`, `ErrFormat`, `ErrDefaultLocale` (v0.6.0), `ErrForms` (v0.8.0), and `ErrFileSize`, `ErrFileSyntax`, `ErrFileLocale` and
`ErrFilePlurals` (v0.9.0). Returned
errors wrap them with details, so compare with `errors.Is`.

Since v0.4.0 every returned error is public (interface §8.5). It
implements `TKer` (`T` renders its key with its detail; `K` is the key) and
`Kind() string`, which errors v0.2.0's `KindOf` reads. `Unwrap` returns the
variable. The variables themselves aren't public, except `ErrUnknownLocale`
(v0.5.0, amendment I2): an app that finds a locale missing returns it bare,
and it shows as `errors.i18n.no_locale`, "that language isn't available",
kind `not_found`, with no argument.

| Variable | Key | Code text | Kind |
|---|---|---|---|
| `ErrInvalidCode` | `errors.i18n.invalid_code` | `"%s" isn't a valid locale code` | `invalid` |
| `ErrUnknownLocale` | `errors.i18n.unknown_locale` | `there's no locale with the code %s` | `not_found` |
| `ErrLocaleExists` | `errors.i18n.locale_exists` | `the locale %s already exists` | `conflict` |
| `ErrSourceLocale` | `errors.i18n.source_locale` | `%s is the source locale, so it can't be deleted` | `conflict` |
| `ErrDefaultLocale` (v0.6.0) | `errors.i18n.default_locale` | `%s is the default locale, so visitors are always given it` | `conflict` |
| `ErrUnknownKey` | `errors.i18n.unknown_key` | `there's no text with the key %s` | `not_found` |
| `ErrFormat` | `errors.i18n.format` | `the translation's placeholders must match the original's: %s` (the code text's verbs) | `invalid` |
| `ErrForms` (v0.8.0) | `errors.i18n.forms` | `this text needs these plural forms: %s` | `invalid` |
| `ErrFileSize` (v0.9.0) | `errors.i18n.file_size` | `the file is larger than %s` | `invalid` |
| `ErrFileSyntax` (v0.9.0) | `errors.i18n.file_syntax` | `the file can't be read at line %d` | `invalid` |
| `ErrFileLocale` (v0.9.0) | `errors.i18n.file_locale` | `the file is for the language %s` | `invalid` |
| `ErrFilePlurals` (v0.9.0) | `errors.i18n.file_plurals` | `the file's plural forms don't match the language %s` | `invalid` |

## Tests (`i18ntest`)

| Function | Signature |
|---|---|
| `New` | `func New(tb testing.TB, source i18n.Locale, opts ...i18n.Option) *i18n.Translator` |
| `Context` | `func Context(tb testing.TB, t *i18n.Translator, code string) context.Context` |
