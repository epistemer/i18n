package i18n

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	bolt "go.etcd.io/bbolt"
)

// clock is a Translator's clock that a test moves.
type clock struct{ at time.Time }

func (c *clock) option() Option {
	return func(o *options) { o.now = func() time.Time { return c.at } }
}
func (c *clock) tick() { c.at = c.at.Add(time.Minute) }

var start = time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)

// filesSetup has two plain keys and a plural one, English with no edits, and
// Slovenian and Arabic with nothing translated.
func filesSetup(t *testing.T) (*Translator, *clock) {
	t.Helper()
	c := &clock{at: start}
	r := release("a", "Apples", "n", "%d left")
	r.addPlural("p", bookForms, nil)
	tr := newT(t, testDB(t), r, c.option())
	mustLoad(t, tr)
	for _, code := range []string{"sl", "ar", "ar-EG"} {
		addLocale(t, tr, code)
	}
	return tr, c
}

func mustExport(t *testing.T, tr *Translator, code string, q Query) Translations {
	t.Helper()
	f, err := tr.Export(code, q)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// fill sets a unit's text, as a translator would.
func fill(f *Translations, key string, text Forms) {
	for i := range f.Units {
		if f.Units[i].Key == key {
			f.Units[i].Text, f.Units[i].NeedsWork = text, false
		}
	}
}

func unit(t *testing.T, f Translations, key string) Unit {
	t.Helper()
	for _, u := range f.Units {
		if u.Key == key {
			return u
		}
	}
	t.Fatalf("no unit %q in %+v", key, f)
	return Unit{}
}

// summary writes changes as "key:kind", with ! for one that's stale.
func summary(cs Changes) string {
	var s []string
	for _, c := range cs {
		x := c.Key + ":" + string(c.Kind)
		if c.Stale {
			x += "!"
		}
		s = append(s, x)
	}
	return strings.Join(s, " ")
}

// importBoth previews and imports, checks that the preview said what the
// import does and wrote nothing, and returns the changes.
func importBoth(t *testing.T, tr *Translator, code string, f Translations) Changes {
	t.Helper()
	before := dump(t, tr)
	previewed, err := tr.Preview(code, f)
	if err != nil {
		t.Fatal(err)
	}
	if dump(t, tr) != before {
		t.Error("Preview wrote to the store")
	}
	done, err := tr.Import(code, f)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(previewed) != fmt.Sprint(done) {
		t.Errorf("the preview said %v, the import did %v", previewed, done)
	}
	return done
}

func dump(t *testing.T, tr *Translator) string {
	t.Helper()
	var b strings.Builder
	_ = tr.db.View(func(tx *bolt.Tx) error {
		return tr.top(tx).ForEachBucket(func(name []byte) error {
			return tr.top(tx).Bucket(name).ForEach(func(k, v []byte) error {
				fmt.Fprintf(&b, "%s/%s=%x\n", name, k, v)
				return nil
			})
		})
	})
	return b.String()
}

func TestExport(t *testing.T) {
	tr, c := filesSetup(t)
	c.at = c.at.Add(700 * time.Millisecond)
	mustSet(t, tr, "en", "a", "Fruit")
	mustSet(t, tr, "sl", "a", "sl a")
	mustSetForms(t, tr, "sl", "p", named("sl"))
	c.tick()
	f := mustExport(t, tr, "SL", Query{})
	if f.Source != "en" || f.Locale != "sl" || !f.Exported.Equal(start.Add(time.Minute)) || f.Exported.Location() != time.UTC || len(f.Units) != 3 {
		t.Errorf("Export = %+v", f)
	}
	for _, want := range []Unit{
		{Key: "a", Source: Forms{Other: "Fruit"}, Text: Forms{Other: "sl a"}}, // the deployment's English
		{Key: "n", Source: Forms{Other: "%d left"}},
		{Key: "p", Plural: true, Source: bookForms, Text: named("sl")},
	} {
		if got := unit(t, f, want.Key); got != want {
			t.Errorf("unit = %+v, want %+v", got, want)
		}
	}
	keys := func(q Query) string {
		var s []string
		for _, u := range mustExport(t, tr, "sl", q).Units {
			s = append(s, u.Key)
		}
		return strings.Join(s, " ")
	}
	if got := keys(Query{Match: Untranslated}); got != "n" {
		t.Errorf("untranslated: %s", got)
	}
	if got := keys(Query{Match: NeedsReview}); got != "" {
		t.Errorf("to review: %s", got)
	}
	mustSet(t, tr, "en", "a", "Pears")
	if got := keys(Query{Match: NeedsReview}); got != "a" {
		t.Errorf("to review after the English changed: %s", got)
	}
	if got := keys(Query{Prefix: "p"}); got != "p" {
		t.Errorf("a prefix: %s", got)
	}
	if u := unit(t, mustExport(t, tr, "sl", Query{}), "a"); !u.NeedsWork || u.Previous != (Forms{Other: "Fruit"}) || u.Source != (Forms{Other: "Pears"}) {
		t.Errorf("a stale one: %+v", u)
	}
	for code, want := range map[string]error{"de": ErrUnknownLocale, "s l": ErrInvalidCode} {
		if _, err := tr.Export(code, Query{}); !errors.Is(err, want) {
			t.Errorf("Export(%q) = %v", code, err)
		}
	}
}

func TestExport_HiddenMisfitAndRegional(t *testing.T) {
	tr, c := filesSetup(t)
	mustSet(t, tr, "sl", "a", "")
	mustSetForms(t, tr, "sl", "p", Forms{})
	mustSet(t, tr, "sl", "n", "%d x")
	mustSet(t, tr, "ar", "a", "ar a")
	mustSet(t, tr, "ar-EG", "a", "eg a")
	c.tick()
	mustSet(t, tr, "ar", "a", "ar a 2")
	mustSet(t, tr, "en", "a", "Fruit") // stale by now, and still nothing to work on
	putOverride(t, tr, "sl", "n", "%s x")
	f := mustExport(t, tr, "sl", Query{})
	for _, key := range []string{"a", "p"} {
		if u := unit(t, f, key); !u.Hidden || u.NeedsWork || u.Text != (Forms{}) {
			t.Errorf("hidden: %+v", u)
		}
	}
	if u := unit(t, f, "n"); u.Hidden || !u.NeedsWork || u.Previous != (Forms{}) {
		t.Errorf("a misfit: %+v", u)
	}
	if u := unit(t, mustExport(t, tr, "ar-EG", Query{}), "a"); !u.NeedsWork || u.Previous != (Forms{}) || u.Source.Other != "Fruit" {
		t.Errorf("based on Arabic, which the file has no place for: %+v", u)
	}
	if got := summary(importBoth(t, tr, "sl", f)); got != "n:unfinished" {
		t.Errorf("coming back untouched: %s", got)
	}
}

// Exporting the source locale gives the code's text beside the deployment's
// edits, which carries a white-labeling to another deployment.
func TestExport_SourceLocaleMovesWhiteLabeling(t *testing.T) {
	tr, c := filesSetup(t)
	mustSet(t, tr, "en", "a", "Acme apples")
	mustSetForms(t, tr, "en", "p", Forms{One: "A volume", Other: "%d volumes"})
	c.tick()
	f := mustExport(t, tr, "en", Query{Match: func(e Entry) bool { return e.Override }})
	if u := unit(t, f, "a"); u.Source.Other != "Apples" || u.Text.Other != "Acme apples" {
		t.Errorf("unit = %+v", u)
	}
	other, _ := filesSetup(t)
	if got := summary(importBoth(t, other, "en", f)); got != "a:added p:added" {
		t.Errorf("changes = %s", got)
	}
	if e := entryOf(t, other, "en", "p"); e.Forms.One != "A volume" || e.Stale || e.BaseForms != bookForms {
		t.Errorf("entry = %+v", e)
	}
}

// Each kind of change, one after the other on the same key.
func TestImport_Kinds(t *testing.T) {
	tr, c := filesSetup(t)
	mustSet(t, tr, "sl", "a", "one")
	c.tick()
	f := mustExport(t, tr, "sl", Query{})
	c.tick()

	fill(&f, "a", Forms{Other: "two"})
	fill(&f, "n", Forms{Other: "%d x"})
	fill(&f, "p", named("sl"))
	cs := importBoth(t, tr, "sl", f)
	if got := summary(cs); got != "a:edited n:added p:added" {
		t.Fatalf("changes = %s", got)
	}
	if a := cs[0]; a.Old.Other != "one" || a.New.Other != "two" || a.Plural || a.Err != nil || !cs[2].Plural || cs[2].New != named("sl") {
		t.Errorf("changes = %+v", cs)
	}
	if got := T(in(tr, "sl"), "p", 3); got != "few 3" {
		t.Errorf("the plural text wasn't saved: %q", got)
	}
	if e := entryOf(t, tr, "sl", "p"); e.Stale || e.BaseForms != bookForms {
		t.Errorf("entry = %+v", e)
	}
	if len(cs.Of(ChangeAdded)) != 2 || len(cs.Of(ChangeEdited)) != 1 || len(cs.Of(ChangeRefused)) != 0 || len(cs) != 3 {
		t.Error("Of")
	}
	if got := summary(importBoth(t, tr, "sl", f)); got != "" {
		t.Errorf("the same file again: %s", got)
	}

	// Someone edits a text after the export: theirs stays.
	c.tick()
	f = mustExport(t, tr, "sl", Query{})
	c.tick()
	mustSet(t, tr, "sl", "a", "theirs")
	mustSetForms(t, tr, "sl", "p", Forms{})
	fill(&f, "a", Forms{Other: "the file's"})
	if got := summary(importBoth(t, tr, "sl", f)); got != "a:conflict p:conflict" {
		t.Errorf("changes = %s", got)
	}
	if got := T(in(tr, "sl"), "a"); got != "theirs" {
		t.Errorf("an edit was overwritten: %q", got)
	}
	// Named, the file's counts, and only for that key.
	cs, err := tr.Import("sl", f, "a", "n", "nothing")
	if got := summary(cs); err != nil || got != "a:edited p:conflict" {
		t.Errorf("changes = %s, %v", got, err)
	}
	if got := T(in(tr, "sl"), "a"); got != "the file's" {
		t.Errorf("after overwriting: %q", got)
	}

	// Refused, one by one, while the rest is saved.
	c.tick()
	f = mustExport(t, tr, "sl", Query{})
	c.tick()
	few := named("sl")
	few.Few = ""
	fill(&f, "a", Forms{Other: "last"})
	fill(&f, "n", Forms{Other: "%s"})
	fill(&f, "p", few)
	f.Units = append(f.Units, Unit{Key: "gone", Text: Forms{Other: "x"}}, Unit{Key: "a", Text: Forms{Other: "twice"}}, Unit{Key: "gone too"})
	cs = importBoth(t, tr, "sl", f)
	if got := summary(cs); got != "a:edited n:refused p:refused gone:refused" {
		t.Errorf("changes = %s", got)
	}
	for i, want := range []error{nil, ErrFormat, ErrForms, ErrUnknownKey} {
		if !errors.Is(cs[i].Err, want) {
			t.Errorf("%s: %v", cs[i].Key, cs[i].Err)
		}
		if want != nil {
			if _, ok := cs[i].Err.(interface {
				TKer
				Kind() string
			}); !ok {
				t.Errorf("%s: people can't see why: %T", cs[i].Key, cs[i].Err)
			}
		}
	}
	if got := T(in(tr, "sl"), "a"); got != "last" {
		t.Errorf("the good one wasn't saved: %q", got)
	}

	// Not finished: the file says so, and it doesn't matter what's in it.
	f = mustExport(t, tr, "sl", Query{})
	f.Units[0].Text, f.Units[0].NeedsWork = Forms{Other: "%d%d"}, true
	f.Units[1].NeedsWork = true
	f.Units[2].Text, f.Units[2].NeedsWork = Forms{}, true
	if got := summary(importBoth(t, tr, "sl", f)); got != "a:unfinished n:unfinished" {
		t.Errorf("changes = %s", got)
	}
}

func TestImport_BetweenPreviewAndImport(t *testing.T) {
	tr, c := filesSetup(t)
	mustSet(t, tr, "sl", "a", "one")
	c.tick()
	f := mustExport(t, tr, "sl", Query{})
	fill(&f, "a", Forms{Other: "two"})
	cs, err := tr.Preview("sl", f)
	if err != nil || summary(cs) != "a:edited" {
		t.Fatalf("Preview = %s, %v", summary(cs), err)
	}
	c.tick()
	mustSet(t, tr, "sl", "a", "just now")
	if cs, err = tr.Import("sl", f); err != nil || summary(cs) != "a:conflict" || cs[0].Old.Other != "just now" {
		t.Errorf("Import = %+v, %v", cs, err)
	}
	if got := T(in(tr, "sl"), "a"); got != "just now" {
		t.Errorf("the edit was overwritten unseen: %q", got)
	}
}

// Times are whole seconds, so an edit in the second of the export may have
// come after it.
func TestImport_Times(t *testing.T) {
	tr, c := filesSetup(t)
	mustSet(t, tr, "sl", "a", "one")
	f := mustExport(t, tr, "sl", Query{}) // the same second
	fill(&f, "a", Forms{Other: "two"})
	if got := summary(importBoth(t, tr, "sl", f)); got != "a:conflict" {
		t.Errorf("the same second: %s", got)
	}
	c.tick()
	f.Exported = time.Time{}
	f.Units = append(f.Units, Unit{Key: "n", Text: Forms{Other: "%d x"}})
	fill(&f, "n", Forms{Other: "%d x"})
	if got := summary(importBoth(t, tr, "sl", f)); got != "a:conflict n:added" {
		t.Errorf("no time in the file: %s", got)
	}
	fill(&f, "a", Forms{Other: "one"})
	if got := summary(importBoth(t, tr, "sl", f)); got != "" {
		t.Errorf("no time, and nothing different: %s", got)
	}
	// An override that nothing is known of is taken as edited since.
	f = mustExport(t, tr, "sl", Query{})
	putOverride(t, tr, "sl", "a", "by hand")
	_ = tr.db.Update(func(tx *bolt.Tx) error { return tr.top(tx).Bucket([]byte("b:sl")).Delete([]byte("a")) })
	fill(&f, "a", Forms{Other: "two"})
	if got := summary(importBoth(t, tr, "sl", f)); got != "a:conflict" {
		t.Errorf("no record of the edit: %s", got)
	}
}

// The source text changes while the file is out, or before it goes.
func TestImport_SourceChanged(t *testing.T) {
	tr, c := filesSetup(t)
	for _, k := range []string{"a", "n"} {
		mustSet(t, tr, "sl", k, map[string]string{"a": "old a", "n": "old %d"}[k])
	}
	c.tick()
	mustSet(t, tr, "en", "a", "Fruit") // before the export: the translator sees it
	c.tick()
	f := mustExport(t, tr, "sl", Query{})
	c.tick()
	mustSet(t, tr, "en", "n", "%d remaining") // after it
	fill(&f, "a", Forms{Other: "old a"})      // looked at, and still right
	fill(&f, "n", Forms{Other: "new %d"})
	fill(&f, "p", named("sl"))
	mustSetForms(t, tr, "en", "p", Forms{One: "A volume", Other: "%d books"})
	if got := summary(importBoth(t, tr, "sl", f)); got != "a:confirmed n:edited! p:added!" {
		t.Errorf("changes = %s", got)
	}
	if e := entryOf(t, tr, "sl", "a"); e.Stale || e.Base != "Fruit" {
		t.Errorf("confirmed: %+v", e)
	}
	if e := entryOf(t, tr, "sl", "n"); !e.Stale || e.Base != "%d left" || e.Text != "new %d" {
		t.Errorf("made from the older English: %+v", e)
	}
	if e := entryOf(t, tr, "sl", "p"); !e.Stale || e.BaseForms != bookForms {
		t.Errorf("one form of the English changed: %+v", e)
	}
	// The untouched text of a file that's out of date confirms nothing.
	if got := summary(importBoth(t, tr, "sl", f)); got != "" {
		t.Errorf("the same file again: %s", got)
	}
	if !entryOf(t, tr, "sl", "n").Stale {
		t.Error("an old file cleared the mark")
	}
	// A format that has room for two forms of the source text, or for none.
	c.tick()
	f = mustExport(t, tr, "sl", Query{})
	for i := range f.Units {
		f.Units[i].Source = Forms{}
	}
	fill(&f, "n", Forms{Other: "newer %d"})
	if got := summary(importBoth(t, tr, "sl", f)); got != "n:edited p:unfinished" {
		t.Errorf("without a source: %s", got)
	}
}

// Nobody can translate a text that shows nothing, so the file has the code's.
func TestImport_HiddenSource(t *testing.T) {
	tr, c := filesSetup(t)
	mustSet(t, tr, "en", "a", "")
	mustSetForms(t, tr, "en", "p", Forms{})
	c.tick()
	f := mustExport(t, tr, "sl", Query{})
	if a, p := unit(t, f, "a"), unit(t, f, "p"); a.Source.Other != "Apples" || p.Source != bookForms {
		t.Errorf("exported: %+v, %+v", a, p)
	}
	fill(&f, "a", Forms{Other: "x"})
	fill(&f, "p", named("sl"))
	c.tick()
	if cs, err := tr.Preview("sl", f); err != nil || summary(cs) != "a:added p:added" {
		t.Errorf("still hidden: %s, %v", summary(cs), err)
	}
	// Shown again: with other words, or with the code's own.
	mustSet(t, tr, "en", "a", "Pears")
	if _, err := tr.Reset("en", "p"); err != nil {
		t.Fatal(err)
	}
	if got := summary(importBoth(t, tr, "sl", f)); got != "a:added! p:added" {
		t.Errorf("shown again: %s", got)
	}
	if a, p := entryOf(t, tr, "sl", "a"), entryOf(t, tr, "sl", "p"); !a.Stale || a.Base != "Apples" || p.Stale {
		t.Errorf("entries: %+v, %+v", a, p)
	}
}

// A source text that the deployment hides is as the code has it, for who
// translates it: hiding it and showing it again is no new text.
func TestStale_HiddenSource(t *testing.T) {
	tr, c := filesSetup(t)
	mustSet(t, tr, "sl", "a", "sl a")
	mustSetForms(t, tr, "sl", "p", named("sl"))
	c.tick()
	f := mustExport(t, tr, "sl", Query{})
	c.tick()
	mustSet(t, tr, "en", "a", "")
	mustSetForms(t, tr, "en", "p", Forms{})
	for _, key := range []string{"a", "p"} {
		if e := entryOf(t, tr, "sl", key); e.Stale || e.Base == "" {
			t.Errorf("the source is hidden: %+v", e)
		}
	}
	if got := summary(importBoth(t, tr, "sl", f)); got != "" {
		t.Errorf("an untouched file: %s", got)
	}

	// Translated while it's hidden.
	mustSet(t, tr, "ar", "a", "ar a")
	f = mustExport(t, tr, "sl", Query{})
	fill(&f, "a", Forms{Other: "sl b"})
	c.tick()
	if got := summary(importBoth(t, tr, "sl", f)); got != "a:edited" {
		t.Errorf("changes = %s", got)
	}
	for _, key := range []string{"a", "p"} {
		if _, err := tr.Reset("en", key); err != nil {
			t.Fatal(err)
		}
	}
	for code, key := range map[string]string{"sl": "a", "ar": "a"} {
		if e := entryOf(t, tr, code, key); e.Stale || e.Base != "Apples" {
			t.Errorf("shown again, %s: %+v", code, e)
		}
	}
	mustSet(t, tr, "en", "a", "Pears")
	if !entryOf(t, tr, "sl", "a").Stale {
		t.Error("other words are a new text")
	}

	// A record from before this has nothing where the source was hidden.
	err := tr.db.Update(func(tx *bolt.Tx) error {
		return tr.saveTx(tr.top(tx), "ar", tr.reg.m["a"], Forms{Other: "ar a"}, Forms{})
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tr.Reset("en", "a"); err != nil {
		t.Fatal(err)
	}
	if entryOf(t, tr, "ar", "a").Stale {
		t.Error("an older record: stale")
	}
}

// What an import says of a translation is what the store says of it after.
func TestImport_RegionalStaleAsInTheStore(t *testing.T) {
	// The language's text was edited to the source's own.
	tr, c := filesSetup(t)
	mustSet(t, tr, "ar", "a", "ar 1")
	c.tick()
	f := mustExport(t, tr, "ar-EG", Query{})
	fill(&f, "a", Forms{Other: "eg"})
	c.tick()
	mustSet(t, tr, "ar", "a", "Apples")
	if got := summary(importBoth(t, tr, "ar-EG", f)); got != "a:added" || entryOf(t, tr, "ar-EG", "a").Stale {
		t.Errorf("changes = %s, entry = %+v", got, entryOf(t, tr, "ar-EG", "a"))
	}

	// It doesn't fit, so the region never showed it, and the file has no time.
	tr, c = filesSetup(t)
	mustSet(t, tr, "ar", "n", "ar %d")
	putOverride(t, tr, "ar", "n", "ar %s")
	c.tick()
	f = mustExport(t, tr, "ar-EG", Query{})
	f.Exported = time.Time{}
	fill(&f, "n", Forms{Other: "eg %d"})
	if got := summary(importBoth(t, tr, "ar-EG", f)); got != "n:added" || entryOf(t, tr, "ar-EG", "n").Stale {
		t.Errorf("changes = %s, entry = %+v", got, entryOf(t, tr, "ar-EG", "n"))
	}
}

// A regional locale is based on its language's text, which no file has.
func TestImport_Regional(t *testing.T) {
	tr, c := filesSetup(t)
	mustSet(t, tr, "ar", "a", "ar 1")
	mustSet(t, tr, "ar-EG", "a", "eg")
	c.tick()
	f := mustExport(t, tr, "ar-EG", Query{})
	fill(&f, "n", Forms{Other: "eg %d"})
	c.tick()
	if got := summary(importBoth(t, tr, "ar-EG", f)); got != "n:added" {
		t.Errorf("nothing changed: %s", got)
	}
	mustSet(t, tr, "ar", "a", "ar 2") // after the export
	if got := summary(importBoth(t, tr, "ar-EG", f)); got != "" {
		t.Errorf("an untouched text confirms nothing: %s", got)
	}
	fill(&f, "a", Forms{Other: "eg 2"})
	if got := summary(importBoth(t, tr, "ar-EG", f)); got != "a:edited!" {
		t.Errorf("changes = %s", got)
	}
	if !entryOf(t, tr, "ar-EG", "a").Stale {
		t.Error("nobody has seen the new Arabic")
	}
	c.tick()
	f = mustExport(t, tr, "ar-EG", Query{})
	fill(&f, "a", Forms{Other: "eg 2"}) // marked as finished
	c.tick()
	if got := summary(importBoth(t, tr, "ar-EG", f)); got != "a:confirmed" || entryOf(t, tr, "ar-EG", "a").Stale {
		t.Errorf("changes = %s", got)
	}
}

// Without the export's time, an edit of the language's text may be newer.
func TestImport_RegionalWithoutTime(t *testing.T) {
	tr, c := filesSetup(t)
	mustSet(t, tr, "ar", "a", "ar 1")
	mustSet(t, tr, "ar-EG", "a", "eg")
	c.tick()
	mustSet(t, tr, "ar", "a", "ar 2")
	f := mustExport(t, tr, "ar-EG", Query{})
	f.Exported = time.Time{}
	fill(&f, "a", Forms{Other: "eg"})
	fill(&f, "n", Forms{Other: "eg %d"}) // no Arabic text: nothing to be newer
	c.tick()
	mustSet(t, tr, "ar", "a", "ar 3")
	if got := summary(importBoth(t, tr, "ar-EG", f)); got != "n:added" || !entryOf(t, tr, "ar-EG", "a").Stale {
		t.Errorf("changes = %s", got)
	}
}

// A time that hasn't come yet says nothing about which edit is newer.
func TestImport_ExportedLater(t *testing.T) {
	tr, c := filesSetup(t)
	f := mustExport(t, tr, "sl", Query{})
	f.Exported = f.Exported.Add(24 * time.Hour)
	c.tick()
	mustSet(t, tr, "sl", "a", "someone's")
	c.tick()
	fill(&f, "a", Forms{Other: "the file's"})
	if got := summary(importBoth(t, tr, "sl", f)); got != "a:conflict" {
		t.Errorf("changes = %s", got)
	}
}

// Where one form is all a language has, a text fits whichever kind its key is.
// It was made for the other kind, so it's to be looked at again.
func TestImport_KeyChangedKindOneForm(t *testing.T) {
	tr, c := filesSetup(t)
	addLocale(t, tr, "ja")
	f := mustExport(t, tr, "ja", Query{})
	fill(&f, "n", Forms{Other: "%d x"})
	fill(&f, "p", Forms{Other: "%d y"})
	r := release("p", "%d books", "a", "Apples")
	r.addPlural("n", Forms{One: "The last one", Other: "%d left"}, nil)
	c.tick()
	tr = newT(t, tr.db, r, c.option())
	mustLoad(t, tr)
	cs := importBoth(t, tr, "ja", f)
	if got := summary(cs); got != "n:added! p:added" {
		t.Errorf("changes = %s", got)
	}
	for _, x := range cs { // what the change says is what's stored
		if e := entryOf(t, tr, "ja", x.Key); e.Stale != x.Stale {
			t.Errorf("%s: %+v", x.Key, e)
		}
	}
}

// A key can change its kind while its file is out.
func TestImport_KeyChangedKind(t *testing.T) {
	tr, c := filesSetup(t)
	f := mustExport(t, tr, "sl", Query{})
	fill(&f, "n", Forms{Other: "%d x"})
	fill(&f, "p", named("sl"))
	r := release("p", "%d books", "a", "Apples")
	r.addPlural("n", Forms{One: "%d left", Other: "%d left"}, nil)
	c.tick()
	tr = newT(t, tr.db, r, c.option())
	mustLoad(t, tr)
	cs := importBoth(t, tr, "sl", f)
	if got := summary(cs); got != "n:refused p:refused" || !errors.Is(cs[0].Err, ErrForms) || !errors.Is(cs[1].Err, ErrForms) || !cs[0].Plural || cs[1].Plural {
		t.Errorf("changes = %+v", cs)
	}
}

func TestImport_WrongFile(t *testing.T) {
	tr, _ := filesSetup(t)
	f := mustExport(t, tr, "sl", Query{})
	fill(&f, "a", Forms{Other: "x"})
	before := dump(t, tr)
	for _, tt := range []struct {
		code, locale string
		want         error
	}{
		{"ar", "sl", ErrFileLocale}, {"sl", "sl-SI", ErrFileLocale}, {"sl", "not a code", ErrFileLocale},
		{"s l", "sl", ErrInvalidCode}, {"de", "de", ErrUnknownLocale},
	} {
		f.Locale = tt.locale
		_, err1 := tr.Preview(tt.code, f)
		_, err2 := tr.Import(tt.code, f)
		if !errors.Is(err1, tt.want) || !errors.Is(err2, tt.want) {
			t.Errorf("%s into %s: %v, %v; want %v", tt.locale, tt.code, err1, err2, tt.want)
		}
	}
	if dump(t, tr) != before {
		t.Error("a file for another language changed something")
	}
	for _, locale := range []string{"SL", ""} {
		f.Locale = locale
		if cs, err := tr.Preview("sl", f); err != nil || summary(cs) != "a:added" {
			t.Errorf("locale %q: %s, %v", locale, summary(cs), err)
		}
	}
}

func TestFileErrors(t *testing.T) {
	err := FileError(12, "no msgstr")
	if !errors.Is(err, ErrFileSyntax) || err.Error() != "i18n: translation file can't be read: line 12: no msgstr" {
		t.Errorf("FileError = %v", err)
	}
	if got := err.(Ter).T(t.Context()); got != "the file can't be read at line 12" {
		t.Errorf("people see %q", got)
	}
	for n, want := range map[int64]string{16 << 20: "16 MiB", 1 << 30: "1 GiB", 1536: "1536 bytes", 5 << 10: "5 KiB", 10: "10 bytes"} {
		if got := byteSize(n); got != want {
			t.Errorf("byteSize(%d) = %q", n, got)
		}
	}
}
