# Roadmap

The order of work up to v0.1.0, then v0.2.0, then what is proposed next, then
the ideas parked for after v1. The contract is the locked
[interface](interface.md); how it's built is in
[implementation.md](implementation.md). Progress is logged in
[status.md](status.md).

`v1.0.0` is epistemer's call. It waits until Confab uses i18n's whole
surface with no open bug or contradiction finding against it
([neozp D2](https://github.com/epistemer/neozp/blob/main/docs/decisions.md)).

## v0.1.0

Each item lands as a PR with green CI and a review by the other model family.
A milestone is done when every item meets its done-when.

### M0. Foundations

- [x] **M0.1** Module `github.com/epistemer/i18n` (Go 1.26), package docs, the
  layout of implementation §1 with empty packages.
  *Done when:* `go build ./...` and `go vet ./...` pass.
- [x] **M0.2** CI like cfgx's: gofmt, vet, staticcheck, `go test -race` on
  Linux, macOS and Windows with Go 1.26 and 1.27, and a check that generated
  code is current.
  *Done when:* CI runs green on a PR.
- [x] **M0.3** ADR 0001: protobuf generation (`protoc` plus a pinned
  `protoc-gen-go` tool), `records.proto` and its generated code.
  *Done when:* `go generate ./...` reproduces the committed code.

### M1. The read path

- [x] **M1.1** `format.go`: signatures and fit, with `FuzzFit` (implementation §5).
  *Done when:* table tests cover every rule in interface §5.2, including
  reused arguments and all three index slots, and the fuzzer runs 10 minutes
  clean.
- [x] **M1.2** `locale.go`: `Locale`, canonical codes, base language,
  Accept-Language parsing (implementation §8).
  *Done when:* table tests cover case, scripts, regions, singletons, invalid
  codes, whitespace, `q=0` and `*` in headers.
- [x] **M1.3** `ter.go`: `Ter`, `Ker`, `TKer`, `Tfunc`, the `Static*`
  adapters, `NoneString`.
  *Done when:* each adapter has a test, including nil pointers.
- [x] **M1.4** `registry.go`, `key.go`: `Key`, freezing, registry problems,
  `Dynamic`, `DynamicWrap` (implementation §3).
  *Done when:* child-process tests show that `Key` after `Load` panics with the
  key's name, conflicting duplicates fail `Load` all at once, and identical
  duplicates pass.
- [x] **M1.5** `store.go`, `translator.go`: layout, records, version check,
  `New`, options, `Load` (implementation §2, §6).
  *Done when:* tests show `Load` writes nothing on an unchanged store, marks
  and unmarks orphans, refuses a newer version, and stores the source record
  only once. Overrides are written straight into the buckets, since `Set`
  comes in M2.
- [x] **M1.6** `resolve.go`: `resolveTx`, the resolution order, failure
  behaviour and context helpers (implementation §4).
  *Done when:* table tests cover every step of interface §5.1 using
  hand-written buckets; `-race` passes with concurrent `T` and `Load`; the
  benchmark is within the §4 budget.

### M2. Locales and editing

- [x] **M2.1** Locale management: `Locales`, `Locale`, `CreateLocale`,
  `UpdateLocale`, `DeleteLocale`, `Match`, and `Codes(ctx)`, which needs
  `Locales`. (`Source` and `Default` landed in M1, because resolution needs
  them.)
  *Done when:* tests cover canonical codes on every entry point, the source
  locale's protections, and deleting the configured default.
- [x] **M2.2** `Set` and `Reset`, with base records and the fit check.
  *Done when:* the four zp regression tests pass (implementation §10),
  `-race` passes with concurrent `T`, `Set` and `Reset`, and a misfit `Set` is
  rejected with `ErrFormat`.
- [x] **M2.3** `Search`, `Orphans`, `Prune`, and `Entry.Misfit`.
  *Done when:* the orphan lifecycle test passes; a route-style `Prefix` plus
  `Match` query returns only matching keys; `Search` over 1,850 keys is
  benchmarked.

### M3. HTTP

- [x] **M3.1** `Middleware` with `IgnoreAcceptLanguage`, `Vary`, and one read
  transaction per request.
  *Done when:* `httptest` cases cover cookie, header, default and the
  ignore option, and `Vary` is set exactly when implementation §9 says.
- [x] **M3.2** `Cookie`, `SetCookie`, `ClearCookie`.
  *Done when:* tests check every cookie attribute, and that an unknown locale
  returns `ErrUnknownLocale`.

### M4. Integration

- [x] **M4.1** `i18nschema`: the fragment, with a test that generates a cfgx
  app from it and checks the getter name.
  *Done when:* the generated app's settings type satisfies `i18n.Config`.
- [x] **M4.2** `i18ntest`: `New` and `Context`.
  *Done when:* i18ntest's own test and the example's handler test use it.
  (The e2e test runs on cfgx's real store instead, on purpose.)
- [x] **M4.3** `examples/basic`: a net/http app on cfgx, plus the e2e test
  (implementation §10).
  *Done when:* the e2e test passes in CI on all three operating systems.

### M5. Release

- [x] **M5.1** Godoc examples, and a README with a quickstart run step by step.
  *Done when:* the examples run as tests, and the quickstart's output is pasted
  from a real run.
- [x] **M5.2** API review of every exported identifier against the interface.
  *Done when:* a written review lists each identifier and how it was checked,
  and its findings are fixed or filed.
- [x] **M5.3** CHANGELOG and the `v0.1.0` tag.
  *Done when:* `go get github.com/epistemer/i18n@v0.1.0` works through the
  module proxy.

### Working with agents

Claude owns the cross-cutting core: M1.4–M1.6, M2.2, M2.3, M3.1, and the
reviews of Gemini's work. Gemini, through agy, takes leaf items with a crisp
done-when: M0.2, M0.3, M1.1–M1.3, M2.1, M3.2, M4.1–M4.3, M5.1. Each delegated
item runs in its own git worktree outside the repository, for example
`../i18n-worktrees/`.

Model choice follows the global rules: Argon (High) for the pre-merge review
of each milestone, Argon (Medium) or Flash (High) for well-specified code,
Flash (Medium) for mechanical work. When a model is cooling down, the strongest
available one runs instead, and the status log says which.

## v0.2.0

### M6. The labels generator

[ADR 0003](adr/0003-labels-generator.md): i18n ships a `labels` generator as
data, and generators such as cfgx write `labels/v1` files for it. The items
wait on the neozp generation driver, genx
([roadmap](https://github.com/epistemer/genx/blob/main/docs/roadmap.md)): M6.1
and M6.2 on its frozen metafile format (driver M1.6) and its test helper
(driver M7.3), M6.3 on its release candidate (driver M8.1) and on cfgx's
roadmap item M11.1, and
M6.4 on its `v0.1.0`.

- [x] **M6.1** The `labels` generator: the metafile and the template, placed
  where the driver's discovery spike says, with tests in a nested module (as
  ADR 0002 does for cfgx) so the core never requires the driver.
  *Done when:* rendering the labels of cfgx's zp example gives the same
  declarations as the file cfgx's `App.I18n()` wrote (the fixture is copied
  from cfgx at commit `5a1759c`), and golden tests cover two label files for
  one package, several packages, a label with neither `var` nor `path`, a
  package where no label has a path, and text that needs quoting.
- [x] **M6.2** The checks: one key has one text across the app; in a
  package, no two labels share a `var` or a `path`.
  *Done when:* each check has a test whose message names the key or
  identifier and the producers involved.
- [x] **M6.3** `examples/basic` generates through the driver: cfgx's
  `App.Labels()` writes the settings labels, this generator writes the Go,
  and CI checks that both are current.
  *Done when:* the example's test fails on a stale labels file, and the e2e
  test shows a translated settings label.
- [x] **M6.4** Interface §2 and §11 rewritten, with a section on the
  generator; README; CHANGELOG; the `v0.2.0` tag.
  *Done when:* `go get github.com/epistemer/i18n@v0.2.0` works through the
  module proxy, and the driver finds the generator from that version in an
  app that only requires i18n.

## Proposed

### M7. Plural texts and translation files (proposed)

Amendment I4 ([interface §14](interface.md#14-proposed-amendment-i4-plural-texts-and-translation-files),
[ADR 0004](adr/0004-plurals-and-files.md)). epistemer set the order on
2026-12-26: plural forms, then PO, then XLIFF. Not a priority. Nothing starts
before the amendment is locked. Each item is a release of its own.

- [ ] **M7.1** Plural texts: `Plural`, `Forms`, `Counted`, `SetForms`,
  `FormsOf`, `Entry.Stale`, and the generated CLDR table.
  *Done when:* CLDR's own sample numbers pass for every language; a key that
  goes from `Key` to `Plural` and back, or through a rollback, loses no
  translation; and `Load` lists every wrong form at once.
- [ ] **M7.2** PO: `Export`, `Preview`, `Import` and the package `po`.
  *Done when:* an exported file passes `msgfmt -c`, comes back through Poedit
  and translate-toolkit with nothing to save, and tests cover each kind of
  change, an edit between preview and import, and a file whose plural rule was
  rewritten.
- [ ] **M7.3** XLIFF: the package `xliff`.
  *Done when:* an exported file validates against the 2.0 core schema, comes
  back the same way with nothing to save, a reordered placeholder imports with
  explicit indexes, and the reader is fuzzed.

## Later

### "Needs review" for translations whose source changed

- **Why:** when a key's English text changes, translations made from the old
  text go stale without anyone noticing.
- **Proposed in M7.1 and M7.2:** `Entry.Stale` marks them, an export can pick
  them, and saving the same text again confirms one.
- **Open:** whether every source change should mark them (a typo fix
  shouldn't send every locale back).

### Locale-aware numbers and dates

- **Why:** zp's `StaticDate` always prints `2006-01-02`, and numbers always use
  Western digits and separators, whatever the locale. Month and day names
  already exist as keys (`component.form.months.*`, `component.form.days.*`).
- **Sketch:** formatting helpers that read the locale from the context, for
  example through `golang.org/x/text/number`. The locale record would also hold
  its numbering system and date patterns.

### Translation files in the repository

- **Why:** translations exist only in the production database. A new
  deployment starts in English, and a lost database loses every translation.
- **Sketch:** committed per-locale files, applied at startup. They may only fill
  values nobody has edited, so the database still wins. The per-value record v1
  keeps makes that check possible.

### Import and export

Plural forms, PO and XLIFF 2.0 are [M7](#m7-plural-texts-and-translation-files-proposed).
What they leave out:

- **XLIFF 1.2:** when a translator's tool reads nothing newer.
- **XLIFF 2.2's plural module:** when its schema accepts its own attributes
  and more than one tool edits them ([ADR 0004](adr/0004-plurals-and-files.md)).
- **CSV or JSON:** when someone needs one. Neither has an agreed layout, and
  `Translations` lets an app write its own.

### Errors

**Done in v0.4.0** (interface §8.5, amendment I1): the `Translator`'s errors
are public, and github.com/epistemer/errors shows them with their kinds.
**Done in v0.5.0** (amendment I2, neozp D13, Confab's F35): `ErrUnknownLocale`
is public itself, so an app that finds a locale missing returns it.

- **Why:** this waited on the errors redesign. In zp, `errors.T` needs an exact
  `err.Error()` match, so a wrapped error shows "unknown error occurred". The
  API also returns the English `err.Error()` whatever language the client asks
  for.
- **Sketch:** errors that carry their own key (implement `Ter`), found by
  walking the wrap chain. The API would return the translated message plus the
  stable key.

### Language matching

- **Why:** v1 matches tags exactly (ignoring case), then by base language
  (`ar-EG` → `ar`). Nothing goes past one level, as in `ar-EG → ar → en`, and
  related tags such as `zh-TW` and `zh-Hant` aren't treated as matches.
- **Sketch:** `golang.org/x/text/language`'s matcher, plus per-locale fallback
  chains.

### Named placeholders

- **Why:** `%s` and `%[2]d` don't tell a translator what goes there.
- **Sketch:** placeholders like `{amount}` filled from named arguments, and a
  save that fails when a translation's placeholders differ from the source's.

### Fewer read transactions

- **Why:** measured with bbolt v1.5.0 on 4 cores: a lookup in its own read
  transaction takes about 1.3 µs, and the transaction is about 0.9 µs of that.
  Read transactions also serialize on bbolt's meta lock, so extra cores barely
  add throughput (about 10% more going from 1 to 4). None of this matters at zp's
  scale, where a page with 200 labels spends about 0.3 ms in lookups.
- **Sketch:** one read transaction per request, opened on first use and closed
  when the request ends. Worth it only if lookups ever show up in a profile.

### More than one app instance

- **Why:** bbolt allows one process per file, so translations live in one
  instance's file.
- **Sketch:** a shared store, or replication of edits, if the framework ever
  runs replicas.

### Renaming keys

- **Why:** keys are permanent because stored data refers to them. zp's
  journals store `acounting.gl.*` keys, typo included.
- **Sketch:** a migration that moves a key's translations and edit records to a
  new key. The app runs it alongside its own data migration.

### More ways to combine a label's arguments

- **Why:** v0.7.0's `With` (amendment I3) ignores arguments passed to the
  result's `T`. That's what every `Ter` that holds its arguments does, and no
  caller passes more today. epistemer suggested three other modes on
  2026-12-11: append, prepend, and default (the recorded arguments used only
  when `T` gets none).
- **Sketch:** methods next to `With`, such as `WithAppended`,
  `WithPrepended` and `WithDefault`, plus package functions. Avoid
  "Override", which already means a person's stored edit (D1). Adding them
  breaks nothing.
- **Trigger:** a caller that passes arguments to a bound label.
