package i18n

import (
	"fmt"
	"log/slog"
	"testing"

	"github.com/epistemer/i18n/internal/verbs"
)

// A numbered translation says which argument goes where by the list that the
// text had when it was saved. Where the text has another list by now, the number
// may name another argument, which no count and no verb tells.
func TestNumberedTranslationOfAnOlderText(t *testing.T) {
	plain := []any{"Toy Shop", "1234", "ten"}
	for name, c := range map[string]struct {
		was, now, text string
		misfit         bool
	}{
		"an argument came before":        {"Your code is %s", "%s: your code is %s", "Koda: %[1]s", true},
		"and a second one":               {"Code %s, link %s", "%s: code %s, link %s", "%[2]s / %[1]s", true},
		"one of them left out":           {"Code %s, link %s", "%s: code %s, link %s", "Link: %[2]s", true},
		"an argument went":               {"%s: your code is %s", "Your code is %s", "Koda: %[1]s", true},
		"the text numbers them itself":   {"Your code is %s", "%[2]s: your code is %[1]s", "Koda: %[1]s", false},
		"it numbered them itself":        {"Code %[2]s of %[1]s", "%s: your code is %s", "Koda: %[2]s", false},
		"other words":                    {"%s has the code %s", "%s: your code is %s", "Koda: %[2]s", false},
		"the same text":                  {"%s: your code is %s", "%s: your code is %s", "Koda: %[2]s", false},
		"nothing numbered, as before":    {"Your code is %s", "%s: your code is %s", "Koda: %s", true},
		"nothing numbered and it fits":   {"Your code is %s", "The code is %s", "Koda: %s", false},
		"an index that is no directive":  {"Code %s", "The code %s", "[1] Koda: %s", false},
		"a text that had nothing before": {"Your code", "Your code is %s", "Koda: %[1]s", true},
	} {
		t.Run(name, func(t *testing.T) {
			db := testDB(t)
			old := newT(t, db, release("code", c.was))
			mustLoad(t, old)
			addLocale(t, old, "sl")
			mustSet(t, old, "sl", "code", c.text)
			if e := entryOf(t, old, "sl", "code"); e.Misfit {
				t.Fatalf("when it was saved: %+v", e)
			}

			var log logRecorder
			now := newT(t, db, release("code", c.now), WithLogger(slog.New(&log)))
			mustLoad(t, now)
			e := entryOf(t, now, "sl", "code")
			if e.Misfit != c.misfit || e.Text != c.text || !e.Override {
				t.Errorf("entry = %+v, want misfit %v", e, c.misfit)
			}
			if n := log.count("no longer fits"); (n == 1) != c.misfit {
				t.Errorf("%d warnings", n)
			}
			args := plain[:len(verbs.Parse(c.now).Uses)]
			want := fmt.Sprintf(c.now, args...)
			if !c.misfit {
				want = fmt.Sprintf(c.text, args...)
			}
			if got := T(in(now, "sl"), "code", args...); got != want {
				t.Errorf("T = %q, want %q", got, want)
			}
			if !c.misfit {
				return
			}
			// A person who saves it again says that it's right for the text of today.
			if fitsText(verbs.Parse(c.now), c.text) {
				mustSet(t, now, "sl", "code", c.text)
				if got := T(in(now, "sl"), "code", args...); got != fmt.Sprintf(c.text, args...) || entryOf(t, now, "sl", "code").Misfit {
					t.Errorf("saved again: T = %q", got)
				}
			}
		})
	}
}

// What is skipped for one locale is no fallback of another, and no source text.
func TestNumberedTranslationOfAnOlderText_Fallbacks(t *testing.T) {
	db := testDB(t)
	old := newT(t, db, release("code", "Your code is %s"))
	mustLoad(t, old)
	for _, code := range []string{"ar", "ar-EG"} {
		addLocale(t, old, code)
	}
	mustSet(t, old, "ar", "code", "ar %[1]s")
	now := newT(t, db, release("code", "%s: your code is %s"))
	mustLoad(t, now)
	if got, want := T(in(now, "ar-EG"), "code", "Toy Shop", "1234"), "Toy Shop: your code is 1234"; got != want {
		t.Errorf("T = %q, want %q", got, want)
	}
	if e := entryOf(t, now, "ar-EG", "code"); e.Text != "%s: your code is %s" {
		t.Errorf("entry = %+v", e)
	}

	// A region's text is based on its language's, which may leave an argument out
	// on purpose, and then says nothing of how many there were.
	mustSet(t, now, "ar", "code", "ar %[2]s")
	mustSet(t, now, "ar-EG", "code", "eg %[2]s")
	if got, want := T(in(now, "ar-EG"), "code", "Toy Shop", "1234"), "eg 1234"; got != want {
		t.Errorf("T = %q, want %q", got, want)
	}

	// The deployment's own text in the source locale is one too.
	db = testDB(t)
	old = newT(t, db, release("code", "Your code is %s"))
	mustLoad(t, old)
	mustSet(t, old, "en", "code", "Code: %[1]s")
	now = newT(t, db, release("code", "%s: your code is %s"))
	mustLoad(t, now)
	addLocale(t, now, "sl")
	if e := entryOf(t, now, "sl", "code"); e.Source != "%s: your code is %s" {
		t.Errorf("entry = %+v", e)
	}
	if got, want := T(in(now, "en"), "code", "Toy Shop", "1234"), "Toy Shop: your code is 1234"; got != want {
		t.Errorf("T = %q, want %q", got, want)
	}
}

// A store from before the source texts were kept can't be asked, and stays as it
// was.
func TestNumberedTranslation_NothingKnown(t *testing.T) {
	tr := newT(t, testDB(t), release("code", "%s: your code is %s"))
	mustLoad(t, tr)
	addLocale(t, tr, "sl")
	putOverride(t, tr, "sl", "code", "Koda: %[2]s")
	if got := T(in(tr, "sl"), "code", "Toy Shop", "1234"); got != "Koda: 1234" {
		t.Errorf("T = %q", got)
	}
}

// The count is the first argument of a plural text, and numbers name the others.
func TestNumberedTranslationOfAnOlderText_Plural(t *testing.T) {
	db := testDB(t)
	books := func(one, other string) *registry {
		r := newRegistry()
		r.addPlural("books", Forms{One: one, Other: other}, nil)
		return r
	}
	old := newT(t, db, books("%d book by %s", "%d books by %s"))
	mustLoad(t, old)
	addLocale(t, old, "de")
	mustSetForms(t, old, "de", "books", Forms{One: "%[2]s: %[1]d Buch", Other: "%[2]s: %[1]d B."})
	now := newT(t, db, books("%d book of %s by %s", "%d books of %s by %s"))
	mustLoad(t, now)
	if got, want := T(in(now, "de"), "books", 3, "Toy Shop", "Ann"), "3 books of Toy Shop by Ann"; got != want {
		t.Errorf("T = %q, want %q", got, want)
	}
	if e := entryOf(t, now, "de", "books"); !e.Misfit || !e.Stale {
		t.Errorf("entry = %+v", e)
	}
}
