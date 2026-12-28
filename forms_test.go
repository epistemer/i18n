package i18n

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/epistemer/i18n/internal/plural"
	"github.com/epistemer/i18n/internal/storepb"
	"github.com/epistemer/i18n/internal/testtext"
	"github.com/epistemer/i18n/internal/verbs"
	bolt "go.etcd.io/bbolt"
	"google.golang.org/protobuf/proto"
)

var bookForms = Forms{One: "One book", Other: "%d books"}

// named returns forms for a locale that say which one they are: "few %d", and
// without the count for a single number.
func named(code string) Forms {
	var f Forms
	for _, u := range FormsOf(code) {
		text := string(u.Form) + " %d"
		if u.Single {
			text = string(u.Form)
		}
		f.Set(u.Form, text)
	}
	return f
}

// booksSetup returns a Translator with one plural key and an Arabic locale.
func booksSetup(tb testing.TB, opts ...Option) (*Translator, *Counted) {
	tb.Helper()
	r := newRegistry()
	k := r.addPlural("books", bookForms, nil)
	tr := newT(tb, testDB(tb), r, opts...)
	mustLoad(tb, tr)
	addLocale(tb, tr, "ar")
	return tr, k
}

func mustSetForms(tb testing.TB, tr *Translator, code, key string, f Forms) {
	tb.Helper()
	if err := tr.SetForms(code, key, f); err != nil {
		tb.Fatal(err)
	}
}

func mustSet(tb testing.TB, tr *Translator, code, key, text string) {
	tb.Helper()
	if err := tr.Set(code, key, text); err != nil {
		tb.Fatal(err)
	}
}

func entryOf(tb testing.TB, tr *Translator, code, key string) Entry {
	tb.Helper()
	es, err := tr.Search(code, Query{Prefix: key})
	if err != nil || len(es) == 0 || es[0].Key != key {
		tb.Fatalf("Search(%q) for %q = %+v, %v", code, key, es, err)
	}
	return es[0]
}

func TestForms_GetSet(t *testing.T) {
	var f Forms
	for _, x := range allForms {
		f.Set(x, "text for "+string(x))
	}
	f.Set("dozen", "x")
	want := Forms{"text for zero", "text for one", "text for two", "text for few", "text for many", "text for other"}
	if f != want {
		t.Errorf("Forms = %+v", f)
	}
	for _, x := range allForms {
		if got := f.Get(x); got != "text for "+string(x) {
			t.Errorf("Get(%s) = %q", x, got)
		}
	}
	if f.Get("dozen") != "" {
		t.Error("an unknown form has a text")
	}
	if formsOf(f.record()) != f {
		t.Error("the stored record loses a form")
	}
}

func TestFormsOf(t *testing.T) {
	names := func(code string) string {
		var s []string
		for _, u := range FormsOf(code) {
			s = append(s, string(u.Form))
		}
		return strings.Join(s, " ")
	}
	for code, want := range map[string]string{
		"en": "one other", "ar": "zero one two few many other", "AR-eg": "zero one two few many other",
		"sl": "one two few other", "ru": "one few many", "ja": "other", "fr": "one other",
		"x-acme": "other", "not a code": "other",
	} {
		if got := names(code); got != want {
			t.Errorf("FormsOf(%q) = %s, want %s", code, got, want)
		}
	}
	few := FormsOf("ar")[3]
	if fmt.Sprint(few.Examples) != "[3 4 5 103]" || few.Single || !FormsOf("ar")[2].Single {
		t.Errorf("Arabic: %+v", FormsOf("ar"))
	}
	few.Examples[0] = 99
	if FormsOf("ar")[3].Examples[0] != 3 {
		t.Error("a caller can change the package's table")
	}
}

// Every language CLDR lists, through the exported API: a translation with a
// text for each form shows the right one for each number.
func TestPlural_EveryLanguage(t *testing.T) {
	tr, k := booksSetup(t)
	tr.db.NoSync = true
	for _, code := range plural.Codes() {
		if code == "ar" || code == "en" {
			continue
		}
		if err := tr.CreateLocale(Locale{Code: code}); err != nil {
			t.Fatal(err)
		}
	}
	for _, code := range plural.Codes() {
		if code == "en" {
			continue
		}
		mustSetForms(t, tr, code, "books", named(code))
		for _, u := range FormsOf(code) {
			for _, n := range u.Examples {
				want := fmt.Sprintf("%s %d", u.Form, n)
				if u.Single {
					want = string(u.Form)
				}
				if got := k.T(in(tr, code), n); got != want {
					t.Errorf("%s: T(%d) = %q, want %q", code, n, got, want)
				}
			}
		}
	}
}

func TestPlural_T(t *testing.T) {
	tr, k := booksSetup(t)
	ar, en := in(tr, "ar"), in(tr, "en")
	for n, want := range map[int]string{0: "0 books", 1: "One book", 2: "2 books", -1: "One book", -7: "-7 books", math.MinInt: fmt.Sprintf("%d books", math.MinInt)} {
		if got := k.T(en, n); got != want {
			t.Errorf("English %d: %q, want %q", n, got, want)
		}
		// Untranslated: the English text, and English has no form for two.
		if got := k.T(ar, n); got != want {
			t.Errorf("untranslated %d: %q, want %q", n, got, want)
		}
	}
	mustSetForms(t, tr, "ar", "books", named("ar"))
	for n, want := range map[int]string{0: "zero", 1: "one", 2: "two", -2: "two", 3: "few 3", 11: "many 11", 100: "other 100", 103: "few 103"} {
		if got := k.T(ar, n); got != want {
			t.Errorf("Arabic %d: %q, want %q", n, got, want)
		}
	}
	if got := k.T(in(tr, "ar-EG"), 3); got != "few 3" {
		t.Errorf("a regional locale: %q", got)
	}
	if k.K() != "books" {
		t.Errorf("K() = %q", k.K())
	}
	// Only a Translator in the context: its default locale.
	if got := k.T(context.WithValue(t.Context(), ctxKey{}, &ctxVal{t: tr}), 2); got != "2 books" {
		t.Errorf("default locale: %q", got)
	}
}

// The count is the first argument, wherever the text puts it, and a form for
// one number can leave it out and keep the others.
func TestPlural_MoreArguments(t *testing.T) {
	r := newRegistry()
	k := r.addPlural("k", Forms{One: "%[2]s bought one book, 100%% paper", Other: "%[2]s bought %[1]d books"}, nil)
	z := r.addPlural("z", Forms{One: "100%% of one", Other: "100%% of %d"}, nil)
	tr := newT(t, testDB(t), r)
	mustLoad(t, tr)
	en := in(tr, "en")
	for want, got := range map[string]string{
		"Sara bought one book, 100% paper": k.T(en, 1, "Sara"),
		"Sara bought 3 books":              k.T(en, 3, Static("Sara")),
		"100% of one":                      z.T(en, 1),
		"100% of 5":                        z.T(en, 5),
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	addLocale(t, tr, "ja")
	for text, fits := range map[string]bool{
		"%d: %s":           true,
		"%[2]s %[1]d":      true,
		"%[1]d":            true, // leaving one out on purpose, with an index
		"%d":               false,
		"%[2]s":            false, // several numbers, and nobody sees which
		"%s: %d":           false,
		"%d %s %d":         false,
		"%[1]d %[2]s %[3]": false,
	} {
		if err := tr.SetForms("ja", "k", Forms{Other: text}); (err == nil) != fits || (err != nil && !errors.Is(err, ErrFormat)) {
			t.Errorf("SetForms(%q) = %v, fits: %v", text, err, fits)
		}
	}
}

func TestCounted_With(t *testing.T) {
	tr, k := booksSetup(t)
	mustSetForms(t, tr, "ar", "books", named("ar"))
	label := k.With(3)
	if got := label.T(in(tr, "ar"), 1, "ignored"); got != "few 3" {
		t.Errorf("With(3) = %q", got)
	}
	if got := label.T(in(tr, "en")); got != "3 books" {
		t.Errorf("With(3) in English = %q", got)
	}
	if _, ok := label.(Ker); ok {
		t.Error("a label with its count isn't the key")
	}
	if label == k.With(3) {
		t.Error("two labels are equal") // and comparing them doesn't panic
	}
	if (*Counted)(nil).With(1) != nil {
		t.Error("With of nil isn't nil")
	}
	if _, ok := any(k).(Ter); ok {
		t.Error("a Counted must not be a Ter: a component could show it without its count")
	}
	args := []any{"Sara"}
	r := newRegistry()
	l := r.addPlural("k", Forms{Other: "%d %s"}, nil).With(2, args...)
	args[0] = "changed"
	if got := l.T(t.Context()); got != "2 Sara" {
		t.Errorf("With keeps the caller's slice: %q", got)
	}
}

func TestPlural_ByName(t *testing.T) {
	type small int8
	tr, _ := booksSetup(t)
	mustSetForms(t, tr, "ar", "books", named("ar"))
	ar := in(tr, "ar")
	for _, tt := range []struct {
		args []any
		want string
	}{
		{[]any{3}, "few 3"}, {[]any{int64(-3)}, "few -3"}, {[]any{uint8(2)}, "two"}, {[]any{small(11)}, "many 11"},
		{[]any{uint64(math.MaxUint64)}, "many 18446744073709551615"},
		{nil, "other %d"}, {[]any{"3"}, "other %d"}, {[]any{3.0}, "other %d"}, {[]any{nil}, "other %d"},
	} {
		if got := T(ar, "books", tt.args...); got != tt.want {
			t.Errorf("T(%v) = %q, want %q", tt.args, got, tt.want)
		}
		if got := Dynamic("books").T(ar, tt.args...); got != tt.want {
			t.Errorf("Dynamic(%v) = %q, want %q", tt.args, got, tt.want)
		}
		if got := DynamicWrap("books").With(tt.args...).T(ar); got != tt.want {
			t.Errorf("DynamicWrap(%v) = %q, want %q", tt.args, got, tt.want)
		}
	}
	addLocale(t, tr, "ru") // no whole number is Other
	mustSetForms(t, tr, "ru", "books", named("ru"))
	if got := T(in(tr, "ru"), "books"); got != "many %d" {
		t.Errorf("without a count in Russian: %q", got)
	}
}

func TestPlural_WithoutTranslator(t *testing.T) {
	r := newRegistry()
	en := r.addPlural("en", bookForms, nil)
	ru := r.addPlural("ru", Forms{One: "one %d", Few: "few %d", Many: "many %d"}, nil)
	ja := r.addPlural("ja", Forms{Other: "%d"}, nil)
	for want, got := range map[string]string{
		"One book": en.T(t.Context(), 1), "2 books": en.T(t.Context(), 2),
		"one 1": ru.T(t.Context(), 1), "many 3": ru.T(t.Context(), 3), "1": ja.T(t.Context(), 1),
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

// A store that was never loaded, and one that can't be read, show the code's
// forms by the source language's rules.
func TestPlural_StoreMissing(t *testing.T) {
	r := newRegistry()
	k := r.addPlural("k", Forms{One: "one %d", Few: "few %d", Many: "many %d"}, nil)
	db := testDB(t)
	var log logRecorder
	tr := New(db, Locale{Code: "ru"}, nil, withRegistry(r), WithLogger(slog.New(&log)))
	for range 2 {
		for want, got := range map[string]string{"few 3": k.T(in(tr, "en"), 3), "one 21": T(in(tr, "ar"), "k", 21), "many %d": T(in(tr, "ar"), "k")} {
			if got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		}
		db.Close()
	}
	if log.count("reading the store failed") != 1 {
		t.Error("the closed database wasn't read")
	}
}

func TestSetForms_Checks(t *testing.T) {
	tr, _ := booksSetup(t)
	addLocale(t, tr, "ru")
	full := named("ar")
	with := func(x Form, text string) Forms { f := full; f.Set(x, text); return f }
	for _, tt := range []struct {
		name string
		code string
		text Forms
		want error
		arg  string // what the message names
	}{
		{"all six", "ar", full, nil, ""},
		{"nothing, on purpose", "ar", Forms{}, nil, ""},
		{"a count in a single form", "ar", with(FormTwo, "%d"), nil, ""},
		{"one is missing", "ar", with(FormFew, ""), ErrForms, "zero, one, two, few, many, other"},
		{"only Other", "ar", Forms{Other: "%d"}, ErrForms, "zero, one, two, few, many, other"},
		{"one too many", "en", Forms{One: "x", Two: "x", Other: "%d"}, ErrForms, "one, other"},
		{"no Other in Russian", "ru", Forms{One: "%d", Few: "%d", Many: "%d", Other: "%d"}, ErrForms, "one, few, many"},
		{"Russian One is 21 too", "ru", Forms{One: "one", Few: "%d", Many: "%d"}, ErrFormat, "%d"},
		{"a form without the count", "ar", with(FormFew, "few"), ErrFormat, "%d"},
		{"another verb", "ar", with(FormMany, "%s"), ErrFormat, "%d"},
		{"another argument", "ar", with(FormMany, "%d %d"), ErrFormat, "%d"},
		{"a broken format", "ar", with(FormOne, "100%"), ErrFormat, "%d"},
		{"a bare percent sign", "ar", with(FormOne, "50% off"), ErrFormat, "%d"},
		{"no such locale", "de", Forms{One: "x", Other: "%d"}, ErrUnknownLocale, "de"},
		{"no locale code", "d e", Forms{}, ErrInvalidCode, "d e"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := tr.SetForms(tt.code, "books", tt.text)
			if !errors.Is(err, tt.want) || (tt.want == nil && err != nil) {
				t.Fatalf("SetForms = %v, want %v", err, tt.want)
			}
			if tt.want == nil {
				return
			}
			pub, ok := err.(*pubError)
			if !ok || pub.arg != tt.arg || !strings.Contains(pub.T(t.Context()), tt.arg) {
				t.Errorf("the error people see: %#v, want it to name %q", err, tt.arg)
			}
		})
	}
	if err := tr.SetForms("ar", "nope", Forms{}); !errors.Is(err, ErrUnknownKey) {
		t.Errorf("unknown key: %v", err)
	}
}

// An editor that doesn't know plurals can't replace six forms with one, and
// one that does can use SetForms for every key.
func TestSetAndSetForms_OtherKind(t *testing.T) {
	r := release("plain", "Orders: %d")
	r.addPlural("books", bookForms, nil)
	tr := newT(t, testDB(t), r)
	mustLoad(t, tr)
	addLocale(t, tr, "ar")
	mustSetForms(t, tr, "ar", "books", named("ar"))
	err := tr.Set("ar", "books", "%d")
	if !errors.Is(err, ErrForms) {
		t.Fatalf("Set on a plural key = %v", err)
	}
	if want := `i18n: text doesn't have the plural forms of its language: key "books" needs zero, one, two, few, many, other`; err.Error() != want {
		t.Errorf("Error() = %q", err)
	}
	if got := entryOf(t, tr, "ar", "books").Forms; got != named("ar") {
		t.Errorf("the forms changed: %+v", got)
	}
	mustSetForms(t, tr, "ar", "plain", Forms{Other: "%d!"})
	if got := T(in(tr, "ar"), "plain", 3); got != "3!" {
		t.Errorf("SetForms on a plain key: %q", got)
	}
	if err := tr.SetForms("ar", "plain", Forms{One: "x", Other: "%d"}); !errors.Is(err, ErrForms) || err.(*pubError).arg != "other" {
		t.Errorf("two forms for a plain key: %v", err)
	}
	if err := tr.SetForms("ar", "plain", Forms{Other: "%s"}); !errors.Is(err, ErrFormat) {
		t.Errorf("a misfit for a plain key: %v", err)
	}
	mustSetForms(t, tr, "ar", "plain", Forms{})
	if got := T(in(tr, "ar"), "plain", 3); got != "" {
		t.Errorf("a plain key hidden with SetForms: %q", got)
	}
}

func TestPlural_Hidden(t *testing.T) {
	tr, k := booksSetup(t)
	mustSetForms(t, tr, "ar", "books", Forms{})
	for _, n := range []int{0, 1, 3} {
		if got := k.T(in(tr, "ar"), n); got != "" {
			t.Errorf("hidden, for %d: %q", n, got)
		}
	}
	e := entryOf(t, tr, "ar", "books")
	if !e.Override || e.Misfit || e.Stale || e.Text != "" || e.Forms != (Forms{}) {
		t.Errorf("entry = %+v", e)
	}
	mustLoad(t, tr)
	if text, err := tr.Reset("ar", "books"); err != nil || text != "%d books" {
		t.Errorf("Reset = %q, %v", text, err)
	}
}

func TestPlural_Entry(t *testing.T) {
	tr, _ := booksSetup(t)
	e := entryOf(t, tr, "ar", "books")
	if !e.Plural || e.Override || e.Stale || e.Text != "%d books" || e.Forms != bookForms || e.Source != "%d books" || e.SourceForms != bookForms || e.BaseForms != (Forms{}) {
		t.Errorf("untranslated: %+v", e)
	}
	mustSetForms(t, tr, "ar", "books", named("ar"))
	e = entryOf(t, tr, "ar", "books")
	if !e.Override || e.Misfit || e.Stale || e.Text != "other %d" || e.Forms != named("ar") || e.BaseForms != bookForms || e.Base != "%d books" {
		t.Errorf("translated: %+v", e)
	}
	// Found by any form, of the translation or the source.
	for _, q := range []string{"FEW", "one book", "BOOKS"} {
		if es, _ := tr.Search("ar", Query{Contains: q}); len(es) != 1 {
			t.Errorf("Contains %q finds %d", q, len(es))
		}
	}
	addLocale(t, tr, "ru")
	mustSetForms(t, tr, "ru", "books", named("ru"))
	if e = entryOf(t, tr, "ru", "books"); e.Text != "many %d" {
		t.Errorf("Russian, which has no Other: %+v", e)
	}
	// A plain text's forms are in Other.
	r := release("a", "A")
	tr = newT(t, testDB(t), r)
	mustLoad(t, tr)
	mustSet(t, tr, "en", "a", "B")
	if e = entryOf(t, tr, "en", "a"); e.Plural || e.Forms != (Forms{Other: "B"}) || e.SourceForms != e.Forms || e.BaseForms != (Forms{Other: "A"}) {
		t.Errorf("plain: %+v", e)
	}
}

// When a release changes the code's verbs and one form no longer fits, none of
// them shows: a page never mixes two languages by count.
func TestPlural_MisfitTakesAllForms(t *testing.T) {
	var log logRecorder
	tr, _ := booksSetup(t)
	f := named("ar")
	f.One = "%[1]d"
	mustSetForms(t, tr, "ar", "books", f)
	putOverride(t, tr, "ar", "books", "%s") // from when it was a plain key; it's not what shows

	r := newRegistry()
	k := r.addPlural("books", Forms{One: "%[2]s: one", Other: "%d for %s"}, nil)
	tr2 := newT(t, tr.db, r, WithLogger(slog.New(&log)))
	mustLoad(t, tr2)
	if n := log.count("no longer fits"); n != 1 {
		t.Errorf("Load warned %d times, want once for the key", n)
	}
	for n, want := range map[int]string{1: "Sara: one", 2: "2 for Sara", 3: "3 for Sara"} { // 1 and 3 alone would fit or not
		if got := k.T(in(tr2, "ar"), n, "Sara"); got != want {
			t.Errorf("T(%d) = %q, want %q", n, got, want)
		}
	}
	if e := entryOf(t, tr2, "ar", "books"); !e.Misfit || !e.Stale || !e.Override {
		t.Errorf("entry = %+v", e)
	}
	// A misfit isn't what a regional locale is based on either.
	addLocale(t, tr2, "ar-EG")
	if e := entryOf(t, tr2, "ar-EG", "books"); e.Text != "%d for %s" {
		t.Errorf("ar-EG shows %q", e.Text)
	}
}

// A translation saved before CLDR gave its language another form shows Other
// for it, and one saved for a form that's gone shows the rest.
func TestPlural_FormsChangedInCLDR(t *testing.T) {
	tr, k := booksSetup(t)
	put := func(f Forms) {
		t.Helper()
		v, _ := marshal(f.record())
		if err := tr.db.Update(func(tx *bolt.Tx) error {
			b, err := tr.top(tx).CreateBucketIfNotExists([]byte("p:ar"))
			if err != nil {
				return err
			}
			return b.Put([]byte("books"), v)
		}); err != nil {
			t.Fatal(err)
		}
	}
	put(Forms{One: "one", Other: "other %d"})
	for n, want := range map[int]string{1: "one", 3: "other 3", 100: "other 100"} {
		if got := k.T(in(tr, "ar"), n); got != want {
			t.Errorf("T(%d) = %q, want %q", n, got, want)
		}
	}
	addLocale(t, tr, "ja")
	v, _ := marshal((&Forms{Few: "%d few"}).record())
	_ = tr.db.Update(func(tx *bolt.Tx) error {
		b, _ := tr.top(tx).CreateBucketIfNotExists([]byte("p:ja"))
		return b.Put([]byte("books"), v)
	})
	if got := k.T(in(tr, "ja"), 3); got != "3 few" {
		t.Errorf("only a form that's gone: %q", got)
	}
}

// The roadmap's bar: a key that goes from Key to Plural and back, or through a
// rollback, loses no translation.
func TestPlural_KeyToPluralAndBack(t *testing.T) {
	db := testDB(t)
	at := time.Unix(1000, 0)
	now := func(o *options) { o.now = func() time.Time { return at } }
	open := func(r *registry) *Translator {
		tr := newT(t, db, r, now)
		mustLoad(t, tr)
		return tr
	}
	plain := func() *registry { return release("books", "%d books") }
	counted := func() *registry { r := newRegistry(); r.addPlural("books", bookForms, nil); return r }

	tr := open(plain())
	addLocale(t, tr, "ar")
	mustSet(t, tr, "ar", "books", "Books: %d")

	// Plural now: the old text shows for every number until someone saves forms.
	tr = open(counted())
	for _, n := range []int{0, 1, 2, 3, 100} {
		if got := T(in(tr, "ar"), "books", n); got != fmt.Sprintf("Books: %d", n) {
			t.Errorf("before the forms are saved, T(%d) = %q", n, got)
		}
	}
	e := entryOf(t, tr, "ar", "books")
	if !e.Override || !e.Stale || e.Misfit || e.Text != "Books: %d" || e.Forms.Few != "Books: %d" || e.BaseForms != (Forms{Other: "%d books"}) {
		t.Errorf("the old text's entry: %+v", e)
	}
	mustSetForms(t, tr, "ar", "books", e.Forms) // what an editor's page is filled with can be saved
	at = time.Unix(2000, 0)
	mustSetForms(t, tr, "ar", "books", named("ar"))
	if e = entryOf(t, tr, "ar", "books"); e.Stale || e.Text != "other %d" {
		t.Errorf("with its forms: %+v", e)
	}

	// Back, or an older release: the old text, with what it was based on.
	tr = open(plain())
	if got := T(in(tr, "ar"), "books", 3); got != "Books: 3" {
		t.Errorf("rolled back: %q", got)
	}
	if e = entryOf(t, tr, "ar", "books"); e.Plural || e.Stale || e.Base != "%d books" {
		t.Errorf("rolled back: %+v", e)
	}
	mustSet(t, tr, "ar", "books", "Volumes: %d")

	// And forward again: the forms are still there.
	tr = open(counted())
	if got := T(in(tr, "ar"), "books", 3); got != "few 3" {
		t.Errorf("rolled forward: %q", got)
	}
	if e = entryOf(t, tr, "ar", "books"); e.Stale || e.BaseForms != bookForms {
		t.Errorf("rolled forward: %+v", e)
	}
	var rec storepb.Base
	_ = db.View(func(tx *bolt.Tx) error {
		return proto.Unmarshal(tr.top(tx).Bucket([]byte("b:ar")).Get([]byte("books")), &rec)
	})
	if rec.GetText() != "%d books" || rec.GetSetUnix() != 2000 || rec.GetFormsSetUnix() != 2000 {
		t.Errorf("the base record: %v", &rec)
	}

	// Reset removes both.
	if text, err := tr.Reset("ar", "books"); err != nil || text != "%d books" {
		t.Errorf("Reset = %q, %v", text, err)
	}
	if got := T(in(open(plain()), "ar"), "books", 3); got != "3 books" {
		t.Errorf("after Reset, rolled back: %q", got)
	}
}

// An old single text that has no place for the count can't show for a number.
func TestPlural_OldTextWithoutCount(t *testing.T) {
	db := testDB(t)
	tr := newT(t, db, release("books", "Books"))
	mustLoad(t, tr)
	addLocale(t, tr, "ar")
	mustSet(t, tr, "ar", "books", "Volumes")
	r := newRegistry()
	k := r.addPlural("books", bookForms, nil)
	tr = newT(t, db, r)
	mustLoad(t, tr)
	if got := k.T(in(tr, "ar"), 1); got != "One book" {
		t.Errorf("T(1) = %q", got)
	}
	if e := entryOf(t, tr, "ar", "books"); !e.Misfit {
		t.Errorf("entry = %+v", e)
	}
}

// A single text from before its source text was recorded stays without one
// when the key's forms get theirs.
func TestPlural_BaseOfTheFormsOnly(t *testing.T) {
	tr, _ := booksSetup(t)
	putOverride(t, tr, "ar", "books", "Volumes: %d")
	mustSetForms(t, tr, "ar", "books", named("ar"))
	tr = newT(t, tr.db, release("books", "%d books"))
	mustLoad(t, tr)
	if e := entryOf(t, tr, "ar", "books"); e.Text != "Volumes: %d" || e.Base != "" || e.Stale {
		t.Errorf("entry = %+v", e)
	}
}

// Reset says what T shows: T skips forms that don't fit.
func TestPlural_ResetSkipsMisfit(t *testing.T) {
	tr, k := booksSetup(t)
	putOverride(t, tr, "en", "books", "%s")
	mustSetForms(t, tr, "ar", "books", named("ar"))
	text, err := tr.Reset("ar", "books")
	if err != nil || text != "%d books" || k.T(in(tr, "ar"), 3) != "3 books" {
		t.Errorf("Reset = %q, %v", text, err)
	}
}

// What a release before Plural leaves behind, or never saw.
func TestPlural_OlderRelease(t *testing.T) {
	tr, k := booksSetup(t)
	mustSetForms(t, tr, "ar", "books", named("ar"))

	// Its DeleteLocale knows no p: bucket; a new Arabic starts empty.
	if err := tr.db.Update(func(tx *bolt.Tx) error {
		top := tr.top(tx)
		return errors.Join(top.Bucket(bktLocales).Delete([]byte("ar")), top.DeleteBucket([]byte("t:ar")), top.DeleteBucket([]byte("b:ar")))
	}); err != nil {
		t.Fatal(err)
	}
	if err := tr.CreateLocale(Locale{Code: "ar"}); err != nil {
		t.Fatal(err)
	}
	if got := k.T(in(tr, "ar"), 3); got != "3 books" {
		t.Errorf("a new locale shows an old one's text: %q", got)
	}

	// Its Set writes a base record without the forms' part.
	mustSetForms(t, tr, "ar", "books", named("ar"))
	if err := tr.db.Update(func(tx *bolt.Tx) error {
		rec, _ := marshal(&storepb.Base{Text: "x", SetUnix: 1})
		return tr.top(tx).Bucket([]byte("b:ar")).Put([]byte("books"), rec)
	}); err != nil {
		t.Fatal(err)
	}
	if e := entryOf(t, tr, "ar", "books"); e.Stale || e.Base != "" || e.Forms != named("ar") {
		t.Errorf("nothing says what the forms were based on: %+v", e)
	}
	// The catalog's text is what it shows for a key it doesn't have.
	if ce := catalogOf(t, tr, "books"); ce.GetText() != "%d books" {
		t.Errorf("catalog text = %q", ce.GetText())
	}
}

func TestPlural_LocaleAndOrphanCleanup(t *testing.T) {
	tr, k := booksSetup(t)
	mustSetForms(t, tr, "ar", "books", named("ar"))
	inStore := func() bool {
		var found bool
		_ = tr.db.View(func(tx *bolt.Tx) error {
			found = get(sub(tr.top(tx), []byte("p:ar")), []byte("books")) != nil
			return nil
		})
		return found
	}
	if !inStore() {
		t.Fatal("the forms aren't where this test looks")
	}

	// The key leaves the code: an orphan, still shown by name with its forms.
	old := newT(t, tr.db, release("other", "x"))
	mustLoad(t, old)
	if got := T(in(old, "ar"), "books", 3); got != "few 3" {
		t.Errorf("orphan = %q", got)
	}
	if got := T(in(old, "en"), "books", 1); got != "One book" {
		t.Errorf("orphan, in English = %q", got)
	}
	if removed, err := old.Prune(); err != nil || len(removed) != 1 || inStore() {
		t.Errorf("Prune = %v, %v; still stored: %v", removed, err, inStore())
	}

	mustLoad(t, tr)
	mustSetForms(t, tr, "ar", "books", named("ar"))
	if err := tr.DeleteLocale("ar"); err != nil || inStore() {
		t.Errorf("DeleteLocale: %v; still stored: %v", err, inStore())
	}
	if err := tr.CreateLocale(Locale{Code: "ar"}); err != nil {
		t.Fatal(err)
	}
	if got := k.T(in(tr, "ar"), 3); got != "3 books" {
		t.Errorf("a new locale shows a deleted one's text: %q", got)
	}
	if err := tr.DeleteLocale("ar"); err != nil {
		t.Errorf("deleting a locale without plural texts: %v", err)
	}
}

func TestLoad_ListsEveryWrongForm(t *testing.T) {
	r := release("same", "x")
	r.addPlural("a.fine", bookForms, nil)
	r.addPlural("b.missing", Forms{One: "%d book"}, nil)
	r.addPlural("c.extra", Forms{One: "x", Two: "x", Few: "x", Other: "%d"}, nil)
	r.addPlural("d.empty", Forms{}, nil)
	r.addPlural("e.count", Forms{One: "one", Other: "many"}, nil)
	r.addPlural("f.verb", Forms{One: "%x", Other: "%d"}, nil)
	r.addPlural("g.string", Forms{One: "x", Other: "%s"}, nil)
	r.addPlural("g.width", Forms{One: "x", Other: "%*d"}, nil)
	r.addPlural("g.type", Forms{One: "x", Other: "%d (%[1]T)"}, nil)
	r.addPlural("h.broken", Forms{One: "x", Other: "%d 100%"}, nil)
	r.addPlural("i.argument", Forms{One: "one", Other: "%d of %s"}, nil)
	r.addPlural("same", bookForms, nil)
	r.addPlural("j.twice", bookForms, nil)
	r.addPlural("j.twice", Forms{One: "x", Other: "%d"}, nil)
	r.addPlural("j.twice", bookForms, []byte{1})
	r.addPlural("", bookForms, nil)
	tr := newT(t, testDB(t), r)
	err := tr.Load()
	if err == nil {
		t.Fatal("Load accepts them")
	}
	wants := []string{
		`the source language "en" uses the plural forms one, other`,
		`plural key "b.missing": the form other is missing`,
		`plural key "c.extra": the language has no form two`,
		`plural key "c.extra": the language has no form few`,
		`plural key "d.empty": the form one is missing`,
		`plural key "d.empty": the form other is missing`,
		`plural key "e.count": the form other, "many", must show the count`,
		`plural key "f.verb": the form one, "%x", uses other verbs`,
		`plural key "g.string": "%s" shows the count, its first argument, with %s`,
		`plural key "g.width": "%*d" shows the count, its first argument, with %*`,
		`plural key "g.type": "%d (%[1]T)" shows the count, its first argument, with %T`,
		`plural key "h.broken": fmt can't format "%d 100%"`,
		`plural key "i.argument": the form one, "one", leaves out an argument`,
		`key "same" registered twice, with Key and with Plural`,
		`key "j.twice" registered twice, with different forms`,
		`key "j.twice" registered twice, with different meta`,
		`empty key with text "%d books"`,
	}
	for _, want := range wants {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error lacks %s", want)
		}
	}
	if n := strings.Count(err.Error(), "\n") + 1; n != len(wants) {
		t.Errorf("%d lines, want %d:\n%v", n, len(wants), err)
	}
	if strings.Contains(err.Error(), "a.fine") {
		t.Error("a right one is reported")
	}
	if catalogOf(t, tr, "a.fine") != nil {
		t.Error("Load wrote to the store")
	}
}

func TestPlural_AfterLoadPanics(t *testing.T) {
	r := newRegistry()
	mustLoad(t, newT(t, testDB(t), r))
	defer func() {
		if msg, _ := recover().(string); !strings.Contains(msg, `Plural("late") called after Load`) {
			t.Errorf("panic = %q", msg)
		}
	}()
	r.addPlural("late", bookForms, nil)
}

func TestPlural_LoadWritesOnce(t *testing.T) {
	tr, _ := booksSetup(t)
	mustLoad(t, tr)
	if n := tr.loadWrites.Load(); n != 0 {
		t.Errorf("a second Load wrote %d records", n)
	}
	r := newRegistry()
	r.addPlural("books", Forms{One: "A book", Other: "%d books"}, nil)
	tr = newT(t, tr.db, r)
	mustLoad(t, tr)
	if n := tr.loadWrites.Load(); n != 1 {
		t.Errorf("a changed form: %d records written, want 1", n)
	}
}

// Stale compares with what Set would record now, so the edits a locale really
// is based on count, and no others.
func TestStale(t *testing.T) {
	db := testDB(t)
	tr := newT(t, db, release("k", "Old"))
	mustLoad(t, tr)
	for _, code := range []string{"fr", "ar", "ar-EG"} {
		addLocale(t, tr, code)
		mustSet(t, tr, code, "k", code)
	}
	mustSet(t, tr, "en", "k", "White label")
	stale := func(want string) {
		t.Helper()
		var got []string
		for _, code := range []string{"ar", "ar-EG", "en", "fr"} {
			if entryOf(t, tr, code, "k").Stale {
				got = append(got, code)
			}
		}
		if s := strings.Join(got, " "); s != want {
			t.Errorf("stale: %q, want %q", s, want)
		}
	}
	// The visitors' English changed under the translations. ar-EG is based on
	// the Arabic text, which didn't.
	stale("ar fr")
	mustSet(t, tr, "fr", "k", "fr") // the same text again
	stale("ar")
	mustSet(t, tr, "ar", "k", "ar 2")
	stale("ar-EG")

	// A release changes the code's text. The white-label edit was made from it,
	// and it's what the translations are based on.
	tr = newT(t, db, release("k", "New"))
	mustLoad(t, tr)
	stale("ar-EG en")
	if e := entryOf(t, tr, "en", "k"); e.Base != "Old" || e.Text != "White label" {
		t.Errorf("entry = %+v", e)
	}
	if got := T(in(tr, "en"), "k"); got != "White label" {
		t.Errorf("a stale text still shows: %q", got)
	}
	if _, err := tr.Reset("en", "k"); err != nil {
		t.Fatal(err)
	}
	stale("ar ar-EG fr")
}

func TestStale_Forms(t *testing.T) {
	tr, _ := booksSetup(t)
	mustSetForms(t, tr, "ar", "books", named("ar"))
	mustSetForms(t, tr, "en", "books", Forms{One: "A single book", Other: "%d books"})
	if e := entryOf(t, tr, "ar", "books"); !e.Stale || e.Base != e.Source || e.BaseForms.One != "One book" || e.SourceForms.One != "A single book" {
		t.Errorf("only One changed: %+v", e)
	}
	mustSetForms(t, tr, "ar", "books", named("ar"))
	if entryOf(t, tr, "ar", "books").Stale {
		t.Error("still stale after saving it again")
	}
}

func TestPlural_TranslatedLetters(t *testing.T) {
	tr, k := booksSetup(t)
	f := named("ar")
	for _, x := range allForms {
		f.Set(x, testtext.Arabic(f.Get(x)))
	}
	mustSetForms(t, tr, "ar", "books", f)
	if got, want := k.T(in(tr, "ar"), 3), testtext.Arabic("few")+" 3"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// FuzzFitForms checks the plural rule against fmt: whatever Load accepts as a
// source text and SetForms as a translation, every number formats cleanly, and
// a form that several numbers share shows which one it is.
func FuzzFitForms(f *testing.F) {
	f.Add("One book", "%d books", "one", "few %d")
	f.Add("%[2]s: one", "%[2]s: %[1]d", "%[2]s", "%d %s")
	f.Add("%d%%", "%d%% of %s", "100%%", "%[1]d")
	f.Add("%*d", "%*d", "", "%[1]d")
	f.Fuzz(func(t *testing.T, srcOne, srcOther, one, few string) {
		if strings.Contains(srcOne+srcOther+one+few, "%!") {
			return
		}
		e := newEntry("k", Forms{One: srcOne, Other: srcOther}, true, nil)
		en, ar := plural.For("en"), plural.For("ar")
		if len(formProblems(e, en)) > 0 {
			return
		}
		args := []any{7}
		for i := 1; i <= 9; i++ {
			verbs := e.sig.Uses[i]
			if verbs == nil {
				break
			}
			a, ok := argFor(verbs)
			if !ok {
				return
			}
			args = append(args, a)
		}
		if len(e.sig.Uses) != len(args) || strings.Contains(fmt.Sprintf(srcOther, args...), "%!") {
			return // an argument nobody uses, or the code's own text misuses one
		}
		tr := Forms{Zero: srcOther, One: one, Two: srcOther, Few: few, Many: srcOther, Other: srcOther}
		for _, x := range []struct {
			forms Forms
			rules *plural.Rules
		}{{e.forms, en}, {tr, ar}} {
			if !fitsForms(e.sig, x.forms, x.rules) {
				continue
			}
			for _, u := range x.rules.Uses {
				args[0] = u.Examples[0]
				text := x.forms.pick(allForms[u.Form])
				out := formatCounted(text, args)
				if strings.Contains(out, "%!") && !strings.Contains(fmt.Sprintf(srcOther, args...), "%!") {
					t.Errorf("%q fits %q, but %v gives %q", text, srcOther, args, out)
				}
				if len(u.Examples) > 1 {
					args[0] = u.Examples[1]
					if formatCounted(text, args) == out {
						t.Errorf("%q is for %v and doesn't show which", text, u.Examples)
					}
				}
			}
		}
	})
}

func BenchmarkCounted(b *testing.B) {
	tr, k := booksSetup(b)
	b.Run("code text", func(b *testing.B) {
		ctx := in(tr, "en")
		b.ReportAllocs()
		for b.Loop() {
			k.T(ctx, 3)
		}
	})
	mustSetForms(b, tr, "ar", "books", named("ar"))
	b.Run("six forms", func(b *testing.B) {
		ctx := in(tr, "ar")
		b.ReportAllocs()
		for b.Loop() {
			k.T(ctx, 3)
		}
	})
}

// The language a text is written in picks its form, not the visitor's: also
// for a deployment's own English.
func TestPlural_SourceEditForOtherVisitors(t *testing.T) {
	tr, k := booksSetup(t)
	mustSetForms(t, tr, "en", "books", Forms{One: "A volume", Other: "%d volumes"})
	for n, want := range map[int]string{0: "0 volumes", 1: "A volume", 2: "2 volumes", 3: "3 volumes"} {
		if got := k.T(in(tr, "ar"), n); got != want {
			t.Errorf("T(%d) = %q, want %q", n, got, want)
		}
	}
}

// An edit in the source locale is based on the code's text, also when the
// source is regional and its base language has a text of its own.
func TestStale_RegionalSource(t *testing.T) {
	tr := New(testDB(t), Locale{Code: "en-GB"}, nil, withRegistry(release("k", "Colour")))
	mustLoad(t, tr)
	addLocale(t, tr, "en")
	mustSet(t, tr, "en", "k", "Color")
	mustSet(t, tr, "en-GB", "k", "Paint")
	if e := entryOf(t, tr, "en-GB", "k"); e.Base != "Colour" || e.Stale {
		t.Errorf("entry = %+v", e)
	}
}

// Forms left from when a key was a plural one don't make Load warn twice.
func TestLoad_WarnsOncePerKey(t *testing.T) {
	tr, _ := booksSetup(t)
	mustSetForms(t, tr, "ar", "books", named("ar"))
	putOverride(t, tr, "ar", "books", "%s")
	var log logRecorder
	mustLoad(t, newT(t, tr.db, release("books", "%d"), WithLogger(slog.New(&log))))
	if n := log.count("no longer fits"); n != 1 {
		t.Errorf("a plain key again: %d warnings, want 1", n)
	}
	log.msgs = nil
	r := newRegistry()
	r.addPlural("books", bookForms, nil)
	mustLoad(t, newT(t, tr.db, r, WithLogger(slog.New(&log))))
	if n := log.count("no longer fits"); n != 0 {
		t.Errorf("the forms fit, and the old text behind them doesn't count: %d warnings", n)
	}
}

// One text in two forms is checked by the stricter one, in whatever order a
// language has them.
func TestMisfitOf_SameTextTwice(t *testing.T) {
	sig := verbs.Parse("%d books")
	f := Forms{One: "a book", Two: "a book", Other: "%d"}
	for _, singleOne := range []bool{true, false} {
		rules := &plural.Rules{Uses: []plural.Use{{Form: plural.One, Single: singleOne}, {Form: plural.Two, Single: !singleOne}, {Form: plural.Other}}}
		if misfitOf(sig, f, rules) != "a book" {
			t.Errorf("One is single: %v, and a form that several numbers share leaves the count out", singleOne)
		}
	}
}
