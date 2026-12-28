package xliff

import (
	"bytes"
	"errors"
	"fmt"
	"math/rand/v2"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/epistemer/i18n"
	"github.com/epistemer/i18n/i18ntest"
	"github.com/epistemer/i18n/internal/plural"
	"github.com/epistemer/i18n/internal/testtext"
	"github.com/epistemer/i18n/internal/verbs"
	"github.com/epistemer/i18n/po"
)

var (
	_ = i18n.Key("xliff.title", "Orders")
	_ = i18n.Key("xliff.delivered", "Delivered to %s on %s")
	_ = i18n.Key("xliff.lines", "First\nsecond \"quoted\" <b>&amp;</b>\n\tthird")
	_ = i18n.Key("xliff.off", "50% off")
	_ = i18n.Key("xliff.share", "%d%% of %-5s")
	_ = i18n.Plural("xliff.books", i18n.Forms{One: "One book", Other: "%d books"})
	_ = i18n.Plural("xliff.bought", i18n.Forms{One: "%[2]s bought one", Other: "%[2]s bought %[1]d"})
)

var exported = time.Date(2026, 12, 26, 4, 0, 0, 0, time.UTC)

func write(tb testing.TB, f i18n.Translations) string {
	tb.Helper()
	var b bytes.Buffer
	if err := Write(&b, f); err != nil {
		tb.Fatal(err)
	}
	return b.String()
}

func read(tb testing.TB, s string) i18n.Translations {
	tb.Helper()
	f, err := Read(strings.NewReader(s), 0)
	if err != nil {
		tb.Fatalf("Read: %v\n%s", err, s)
	}
	return f
}

var slovenian = i18n.Translations{Source: "en", Locale: "sl", Exported: exported, Units: []i18n.Unit{
	{Key: "page.cart.books", Plural: true, Source: i18n.Forms{One: "One book", Other: "%d books"},
		Text: i18n.Forms{One: "%d knjiga", Two: "%d knjigi", Few: "%d knjige", Other: "%d knjig"}},
	{Key: "page.order.delivered", Source: i18n.Forms{Other: "Delivered to %s on %s"}, Previous: i18n.Forms{Other: "Delivered to %s"},
		Text: i18n.Forms{Other: "%[2]s: %[1]s"}, NeedsWork: true},
	{Key: "page.order.title", Source: i18n.Forms{Other: "Order & <%d>"}},
	{Key: "page.promo", Source: i18n.Forms{Other: "50% off"}, Hidden: true},
}}

func TestWrite(t *testing.T) {
	got := write(t, slovenian)
	for _, want := range []string{
		`<?xml version="1.0" encoding="UTF-8"?>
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
          <source><ph id="1" equiv="%d" disp="%d"/> books</source>
          <target><ph id="1" equiv="%d" disp="%d"/> knjiga</target>
        </segment>
      </unit>
`, `
          <note id="n1">For the numbers 0, 5, 6, 100</note>
`, `
      </unit>
    </group>
    <unit id="u2" name="page.order.delivered">
      <notes>
        <note id="n1" category="i18n-previous">Delivered to %s</note>
      </notes>
      <segment state="initial" subState="i18n:stale">
        <source>Delivered to <ph id="1" equiv="%s" disp="%s"/> on <ph id="2" equiv="%s" disp="%s"/></source>
        <target><ph id="2" equiv="%[2]s" disp="%[2]s"/>: <ph id="1" equiv="%[1]s" disp="%[1]s"/></target>
      </segment>
    </unit>
    <unit id="u3" name="page.order.title">
      <segment>
        <source>Order &amp; &lt;<ph id="1" equiv="%d" disp="%d"/>&gt;</source>
      </segment>
    </unit>
    <unit id="u4" name="page.promo">
      <notes>
        <note id="n1">Hidden on purpose: this text shows nothing. A translation makes it show again.</note>
      </notes>
      <segment>
        <source>50% off</source>
      </segment>
    </unit>
  </file>
</xliff>
`} {
		if !strings.Contains(got, want) {
			t.Errorf("Write =\n%s\nwant in it\n%s", got, want)
		}
	}
	if err := Write(brokenWriter{}, slovenian); err == nil {
		t.Error("a write that fails gives no error")
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestRead_WhatWriteWrote(t *testing.T) {
	want := slovenian
	want.Units = slices.Clone(want.Units)
	want.Units[0].Source.One = "" // no Slovenian form is for 1 alone, so the file never shows it
	want.Units[3].Hidden = false  // a note for people
	if got := read(t, write(t, slovenian)); !reflect.DeepEqual(got, want) {
		t.Errorf("Read = %+v\nwant   %+v", got, want)
	}
}

func TestRoundTrip_Characters(t *testing.T) {
	texts := []string{
		"a", " a ", "\n", "a\n\nb\n", "\"'", "<b>&amp;</b>", "]]>", "\ta\rb\r\n", "\x01\x00\x1f", "\u00e9\u2026\U0001f600\ufffe",
		testtext.Arabic("some text"), "\u200f(1)", "50% off", "100%", "%%", "%", "%d%%", "%d 100%% %s", "%%%d", "%+.2f %x", "%*d", "%[2]s %[1]s", "%d %", "%[2]s %s", "%[1]s %[1]s %[1]s", "a\u0085b\u2028",
	}
	f := i18n.Translations{Source: "en", Locale: "ar", Exported: exported}
	for i, s := range texts {
		f.Units = append(f.Units, i18n.Unit{Key: fmt.Sprintf("k%d <\"&>\n\t%%d", i), Source: i18n.Forms{Other: s}, Text: i18n.Forms{Other: s}})
	}
	got := read(t, write(t, f))
	if len(got.Units) != len(f.Units) {
		t.Fatalf("%d units", len(got.Units))
	}
	for i := range f.Units {
		if got.Units[i] != f.Units[i] {
			t.Errorf("%q came back as %+v", texts[i], got.Units[i])
		}
	}
}

// Every pair of a source and a target language, with a text for each form that
// says which one it is.
func TestRoundTrip_EveryLanguage(t *testing.T) {
	full := func(code string, countInAll bool) i18n.Forms {
		var f i18n.Forms
		for _, x := range i18n.FormsOf(code) {
			f.Set(x.Form, string(x.Form)+" %d")
			if x.Single && !countInAll {
				f.Set(x.Form, string(x.Form))
			}
		}
		return f
	}
	// Languages with the same forms for the same numbers count once.
	var languages []string
	seen := map[string]bool{}
	for _, code := range plural.Codes() {
		if rule := fmt.Sprint(i18n.FormsOf(code)); !seen[rule] {
			seen[rule] = true
			languages = append(languages, code)
		}
	}
	if len(languages) < 25 {
		t.Errorf("only %d kinds of language", len(languages))
	}
	for _, source := range languages {
		for _, target := range languages {
			// A source form with the count in it is what the same form's translator sees.
			f := i18n.Translations{Source: source, Locale: target, Units: []i18n.Unit{{Key: "k", Plural: true, Source: full(source, true), Text: full(target, true)}}}
			got := read(t, write(t, f)).Units[0]
			if got.Text != f.Units[0].Text {
				t.Errorf("%s to %s: %+v", source, target, got)
			}
			sources := i18n.FormsOf(source)
			mainShown := false // whether some unit has the source's main form
			single := map[i18n.Form]bool{}
			for _, x := range i18n.FormsOf(target) {
				single[x.Form] = x.Single
				i := slices.IndexFunc(sources, func(y i18n.FormUse) bool { return x.Form == y.Form })
				mainShown = mainShown || i < 0 || i == len(sources)-1
			}
			for _, x := range sources {
				s, there := single[x.Form]
				unsure := x.Single && !s && !mainShown // the unit may show the main form
				if want := f.Units[0].Source.Get(x.Form); there && !unsure && got.Source.Get(x.Form) != want {
					t.Errorf("%s to %s: the source form %s came back as %q", source, target, x.Form, got.Source.Get(x.Form))
				}
			}

			f = i18n.Translations{Source: source, Locale: target, Units: []i18n.Unit{{Key: "k", Plural: true, Source: full(source, false), Text: full(target, false)}}}
			got = read(t, write(t, f)).Units[0]
			if got.Text != f.Units[0].Text || got.NeedsWork {
				t.Errorf("%s to %s: %+v", source, target, got)
			}
			// What it says of the source is right, and the import can compare it.
			for _, x := range []i18n.Form{i18n.FormZero, i18n.FormOne, i18n.FormTwo, i18n.FormFew, i18n.FormMany, i18n.FormOther} {
				if s := got.Source.Get(x); s != "" && s != f.Units[0].Source.Get(x) {
					t.Errorf("%s to %s: the source form %s came back as %q", source, target, x, s)
				}
			}
			// A form for several numbers has the count to translate.
			units := strings.Split(write(t, f), "<unit")[1:]
			for i, x := range i18n.FormsOf(target) {
				if !x.Single && !strings.Contains(units[i], "<source>") || !x.Single && !strings.Contains(units[i][:strings.Index(units[i], "</source>")], "<ph") {
					t.Errorf("%s to %s: the source for %s has no count: %s", source, target, x.Form, units[i])
				}
			}
		}
	}
}

func TestRoundTrip_PluralDetails(t *testing.T) {
	f := i18n.Translations{Source: "en", Locale: "de", Units: []i18n.Unit{
		{Key: "a percent sign", Plural: true, Source: i18n.Forms{One: "One, 5%% off", Other: "%d, 5%% off"}, Text: i18n.Forms{One: "5%% x", Other: "%d 5%% x"}},
		{Key: "from before it had forms", Plural: true, Source: i18n.Forms{One: "a", Other: "%d a"}, Previous: i18n.Forms{Other: "all"}, Text: i18n.Forms{Other: "b"}, NeedsWork: true},
		{Key: "forms that changed", Plural: true, Source: i18n.Forms{One: "a", Other: "%d a"}, Previous: i18n.Forms{One: "c", Other: "%d c"}, Text: i18n.Forms{One: "b", Other: "%d b"}, NeedsWork: true},
	}}
	got := read(t, write(t, f))
	want := slices.Clone(f.Units)
	want[1].Previous.One = "all" // what each form's translator is shown
	for i := range want {
		if got.Units[i] != want[i] {
			t.Errorf("%+v\nwant %+v", got.Units[i], want[i])
		}
	}
}

// "One book" leaves the count out, and a translator may want it.
func TestRead_CountTyped(t *testing.T) {
	f := i18n.Translations{Source: "en", Locale: "de", Units: []i18n.Unit{
		{Key: "a", Plural: true, Source: i18n.Forms{One: "One book", Other: "%d books"}, Text: i18n.Forms{One: "X", Other: "%d Y"}},
		{Key: "b", Plural: true, Source: i18n.Forms{One: "%[2]s bought one", Other: "%[2]s bought %[1]d"}, Text: i18n.Forms{One: "%[2]s: X", Other: "%[2]s: %[1]d"}},
	}}
	s := strings.NewReplacer(">X<", ">%d X<", ": X<", ": %d<").Replace(write(t, f))
	s = strings.Replace(s, `disp="%d"/> Y`, `disp="%d"/> %d Y`, 1)
	got := read(t, s)
	if other := got.Units[0]; other.Text.Other != "%d %%d Y" || !other.NeedsWork {
		t.Errorf("the count and one more: %+v", other)
	}
	if a, b := got.Units[0].Text.One, got.Units[1].Text.One; a != "%d X" || b != "%[2]s: %[1]d" {
		t.Errorf("read %q and %q", a, b)
	}
}

// Something like a verb where a placeholder is gone may be meant for it.
func TestRead_NeedsWork(t *testing.T) {
	unit := func(source, target string) i18n.Unit {
		return read(t, file(`<unit id="u"><segment><source>`+source+`</source><target>`+target+`</target></segment></unit>`)).Units[0]
	}
	for _, tt := range []struct {
		source, target string
		want           bool
	}{
		{ph1 + " owes " + ph2, ph1 + " %x", true},
		{ph1 + " owes " + ph2, ph1 + ph2 + " %x", true},
		{ph1 + " owes " + ph2, ph1 + " 100% off", false},
		{ph1 + " owes " + ph2, ph1, false},
		{`<ph id="1" equiv="%"/><ph id="2" equiv="d"/>` + ph1, "a", true}, // a verb in two placeholders
		{ph2 + ` of <ph id="3" equiv="%"/><ph id="4" equiv="d"/>`, `<ph id="3" equiv="%"/><ph id="4" equiv="d"/> of ` + ph2, true},
		{ph1 + " paid " + ph3, ph1 + " %[2].2f", true}, // the index stands before the precision
		{ph1 + " paid " + ph3, ph1 + ph3 + " %[0]d", true},
		{ph1 + " paid " + ph3, ph1 + ph3 + " 100%[1]", true},
		{ph1 + " owes " + `<ph id="2" equiv="%s"/>`, "%s %[1]s", true}, // is the first one meant twice?
		{ph1 + " owes " + ph2, ph1 + " 100%er", false},
		{ph1 + `<ph id="2" equiv="%s"/>`, "%[1]s: %s", true},
		{ph1 + `<ph id="2" equiv="%s"/>`, "%[2]s: %[1]s", false},
		{ph1 + `<ph id="2" equiv="%s"/>`, "%s, %s", false},
		{ph1 + `<ph id="2" equiv="%s"/>`, "%s", true}, // which of the two is left out?
		{ph1 + " owes " + ph2, ph1 + " %-d", true},
		{ph1 + " owes " + ph2, ph1 + " % d", true},
		{ph1 + " owes " + ph2, ph1 + " %D", true},
		{ph1 + " owes " + ph2, ph1 + " %-[2]d", true},
		{ph1 + " owes " + ph2, ph1 + ph2 + " %[2]D", true},
		{ph1 + " owes " + ph2, ph1 + " %[2d", true},
		{ph1 + " owes " + ph2, ph1 + " 5%[2].2f", true},
		{ph1 + " owes " + ph2, ph1 + " 5%[", true},
		{ph1 + " owes " + ph2, ph1 + " 5 %d", false},
		{ph1 + " owes " + ph2, ph1 + " 100%der", true}, // a verb, or a percent sign?
		{ph1 + " owes " + ph2, ph1 + " a %d", false},
		{ph1 + " owes " + ph2, "in % des " + ph1, false},
		{ph1 + " owes " + ph2, "%50 " + ph1, false},
		{ph1 + " owes " + ph2 + " (%x)", ph1 + ph2 + " (%x)", true},
		{ph1 + ` (<ph id="p1" equiv="%%x"/>)`, ph1 + ` (<ph id="p1" equiv="%%x"/>)`, false}, // Write's way
		{ph2 + ` of <ph id="5" equiv="%d"/>`, "%[02]d / %[01]d", true},
		{`<ph id="1" equiv="%*d"/> ` + ph2, "%02d, %*d", true},
		{`<ph id="1" equiv="%*d"/> ` + ph2, "%[2]*d, %d", true},
		{`<ph id="1" equiv="%*d"/> ` + ph2, `<ph id="1" equiv="%d"/>`, true},
		{ph1 + ph1, ph1, true}, // which of the two?
		{ph1 + " owes " + ph2, ph1 + " %xer", true},
		{ph1 + ` (%<mrk id="m">x</mrk>)`, ph1 + ` (%<mrk id="m">x</mrk>)`, true},
		{ph1 + " owes " + ph2, ph1 + " %1$d", true},
		{ph1 + " owes " + ph2, ph1 + " 5% 2$d", true},
		{ph1 + " owes " + ph2, ph1 + " 5% $", false},
		{ph1 + " owes " + ph2, ph1 + " %\u200ed", true},
		{ph1 + " owes " + ph2, ph1 + " 5%% off", true},
		{ph1 + " owes " + ph2, ph1 + " %" + strings.Repeat("0", 50) + "d", true},
		{ph1 + " owes " + ph2, ph1 + ` %<mrk id="m">-d</mrk>`, true},
		{ph1 + " owes " + ph2, ph1 + ` %<!-- x -->D`, true},
		{ph1 + " owes " + ph2, ph1 + ` <pc id="c">%</pc>d`, false},
		{ph1 + " owes " + ph2, ph1 + ph2 + `<ph id="x"/>`, true},
		{ph1 + " owes " + ph2, ph1 + `<ph id="2" equiv="%[1]d"/>`, true},
		{ph1 + " owes " + ph2, ph1 + `<ph id="2" equiv="%[2]d"/>`, false},
		{ph1 + " owes " + ph2, ph1 + `<ph id="2" equiv="%05d"/>`, false},
		// A percent sign, and not one.
		{"50% discount for " + ph1, ph1 + " (% d)", true},
		{"50% discount for " + ph1, "50% off " + ph1, false},
		{ph1 + ": 50%discount (" + ph2 + ")", ph1 + ": %d", false},
		{ph1 + ": " + ph3, ph1 + ": % .2fkg", true},
		{ph1 + ": " + ph3, ph1 + ": % 02dmin", true},
		{ph1 + ": " + ph3, ph1 + " Step 1 %.2f", true},
		{ph1 + ": " + ph3, ph1 + " Top 5 %02d", true},
		{ph1, ph1 + " 5 % o 6 %", false},
		{ph1, ph1 + " 5% x", false},
		{ph1, ph1 + " 5%-ige", false},
		{ph1, ph1 + " 5%x", true},
		{ph1, ph1 + " x%-ige", true},
		{ph1, ph1 + " in % x", true},
		{ph2 + "% of", ph2 + "%ige", false}, // the number is the verb
		{ph1 + "% of", ph1 + "%ige", true},
		{ph2, ph2 + `%<ph id="b" equiv="x"/>`, true}, // only together
		// What stands in a placeholder.
		{ph1, ph1 + ` <ph id="p1" equiv="%%d"/>`, false}, // it says that it's shown
		{ph1, ph1 + ` <ph id="p1" equiv="5%%d"/>`, true},
		{ph1, ph1 + ` <ph id="p1" equiv="%%%%d"/>`, true},
		{ph1 + `<ph id="b" equiv="[b]"/>`, ph1 + `<ph id="b" equiv="%d"/>`, true},
		{ph1 + `<ph id="b" equiv="[b]"/>`, ph1 + `<ph id="b" equiv="{b}"/>`, false},
		{ph1 + `<ph id="b" equiv="5%"/>`, ph1 + `<ph id="b" equiv="5%"/>`, true},
		{ph2 + ` owes <ph id="3" equiv="%d"/>`, ph2 + ` owes <ph id="3" equiv="%[1]02d"/>`, true},
		{ph1 + " owes " + ph2, ph1 + `<ph id="2" equiv="%x"/>`, true},
		{ph1 + " owes " + ph2, ph1 + ph2 + `<ph id="9" equiv="%d"/>`, true},
		{ph1 + " owes " + ph2, ph1 + ph2 + `<ph id="9" equiv="%[2]d"/>`, false},
		{ph1 + " owes " + ph2, ph1 + ph2 + `<ph id="9" equiv="%d" disp="%[2]d"/>`, false},
		{ph1 + " owes " + ph2, ph1 + `<ph id="2" equiv="%d%d"/>`, true},
		{ph1, ph1 + `<ph id="9" equiv="5%"/>`, true},
		{ph1, `<ph id="1" equiv="%%"/>`, true},
		{`<ph id="1" equiv="(%s)"/>`, `<ph id="1" equiv="%s"/>`, true},
		{ph1 + `<ph id="2" equiv="%*d"/>`, ph1 + `<ph id="2" equiv="%[1]*d"/>`, true},
		{ph1 + " owes " + ph2, ph1 + `<ph id="2" equiv="%5d" disp="%5[1]d"/>`, true},
		{ph1 + ": " + ph3, ph1 + " 1%.2fkg", true},
		// After an index, "%s" is the argument after it to fmt.
		{`<ph id="1" equiv="%[2]s"/> and <ph id="2" equiv="%s"/>`, "%[2]s: %s", true},
		{`<ph id="1" equiv="%[2]s"/> and <ph id="2" equiv="%s"/>`, `<ph id="1" equiv="%[2]s"/>: %s`, true},
		{`<ph id="1" equiv="%[2]s"/> and <ph id="2" equiv="%s"/>`, "%[2]s: %[3]s", false},
		{`<ph id="1" equiv="%[2]s"/> and <ph id="2" equiv="%s"/>`, "%s", true},
		{ph1 + " owes " + ph2, `<ph id="1" equiv="%[1]s"/>: %d`, true},
		{`<ph equiv="%s"/>`, `<ph equiv="%s"/>`, true}, // the standard demands an id
		{`<ph id="b" equiv="[b]"/>`, `<ph id="b"/><ph id="b"/>`, true},
		{`<ph id="b" equiv="[b]"/>`, `<ph id="b"/>`, false},
		{ph1 + " owes " + ph2, `<ph id="1"/><ph id="1"/>`, true},
		{`<ph id="1" equiv="50% off"/>`, `<ph id="1" equiv="50% off"/> 20%x`, false}, // no verb: the text doesn't go through fmt
	} {
		if u := unit(tt.source, tt.target); u.NeedsWork != tt.want {
			t.Errorf("%s: %+v", tt.target, u)
		}
	}
}

// A form for one number may leave the count out, so its source doesn't say that a
// verb was meant for it.
func TestRead_CountMistyped(t *testing.T) {
	for typed, want := range map[string]bool{"%s Buch": true, "%v Buch": true, "%[1]02d Buch": true, "%d Buch": false, "%[1]d Buch": false, "Ein Buch (50%off)": false, "%d Buch %x": true,
		`<ph id="t1" equiv="%d"/> Buch %x`: true, `<ph id="t1" equiv="%d"/> Buch %d`: true, "%d Buch %d": true, "5 %d Buch": false} {
		s := write(t, i18n.Translations{Source: "en", Locale: "de", Units: []i18n.Unit{
			{Key: "a", Plural: true, Source: i18n.Forms{One: "One book", Other: "%d books"}, Text: i18n.Forms{One: "X", Other: "%d Y"}}}})
		if u := read(t, strings.Replace(s, ">X<", ">"+typed+"<", 1)).Units[0]; u.NeedsWork != want {
			t.Errorf("%q: %+v", typed, u)
		}
	}
	s := write(t, i18n.Translations{Source: "en", Locale: "de", Units: []i18n.Unit{{Key: "a", Plural: true,
		Source: i18n.Forms{One: "%[2]s and %s", Other: "%[1]d: %[2]s and %[3]s"}, Text: i18n.Forms{One: "X", Other: "%[1]d: %[2]s, %[3]s"}}}})
	for typed, want := range map[string]bool{"%[1]d: %s": true, "%[1]d: %[2]s": false, "%d: %[2]s": true} {
		if u := read(t, strings.Replace(s, ">X<", ">"+typed+"<", 1)).Units[0]; u.NeedsWork != want {
			t.Errorf("%q where the source has indexes: %+v", typed, u)
		}
	}
	s = write(t, i18n.Translations{Source: "en", Locale: "de", Units: []i18n.Unit{{Key: "a", Plural: true,
		Source: i18n.Forms{One: "%[2]s: %[1]d", Other: "%[2]s: %[1]d"}, Text: i18n.Forms{One: "%[1]d X", Other: "%[2]s: %[1]d"}}}})
	for typed, want := range map[string]bool{"%d": true, "%s": true, "%[2]s": false} {
		if u := read(t, strings.Replace(s, " X<", " "+typed+"<", 1)).Units[0]; u.NeedsWork != want {
			t.Errorf("%q beside the count: %+v", typed, u)
		}
	}
	s = write(t, i18n.Translations{Source: "en", Locale: "de", Units: []i18n.Unit{{Key: "a", Plural: true,
		Source: i18n.Forms{One: "%d book", Other: "%d books"}, Text: i18n.Forms{One: "%d X", Other: "%d Y"}}}})
	if u := read(t, strings.Replace(s, " X<", " %x<", 1)).Units[0]; !u.NeedsWork {
		t.Errorf("another verb beside the count: %+v", u)
	}
}

// Whatever a translator types and moves: a text that fits and needs no work
// prints each argument where it was put, and shows nobody a verb.
func TestRead_TypedVerbs(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	args := []any{"Alice", "Bob", 7}
	of := []string{"%s", "%s", "%d"}
	type put struct{ text, prints string } // prints is "?" for any argument, and "" for none
	// Bad ones are what the source has nowhere, whether fmt can read them or not.
	const bad = "bad"
	puts := []put{{`<ph id="1" equiv="%s"/>`, "Alice"}, {`<ph id="2" equiv="%s"/>`, "Bob"}, {`<ph id="3" equiv="%d"/>`, "7"},
		{`<ph id="1"/>`, "Alice"}, {`<ph id="2"/>`, "Bob"}, {"%s", "?"}, {"%d", "?"}, {"%[1]s", "Alice"}, {"%[2]s", "Bob"}, {"%[3]d", "7"},
		{"word", ""}, {"100%", ""}, {"50% off", ""}}
	good := len(puts)
	for _, text := range strings.Fields("%5s %[2].2f %[0]d %[3]02d %x %[x]d %-d %+d %[03]d %[01]s %D %S %[3]D %[2d %[ %*d %[1]*d %.*f %-[3]d %w %T %\u00e9 %1$s %3$d %% %\u200fd %-5D") {
		puts = append(puts, put{text, bad})
	}
	for _, text := range []string{"% d", "% [3]d", "% .2fkg", "Step 1 %.2f", "5 %+d", "% -5sbar", `<ph id="9" equiv="x%%d"/>`, `<ph id="1" equiv="%[2]02s"/>`,
		`<ph id="1" equiv="%d"/>`, `<ph id="1" equiv="%[2]s"/>`, `<ph id="9"/>`, `<ph id="9" equiv="%s"/>`, `%<mrk id="m">D</mrk>`, `%<ph id="b" equiv="d"/>`} {
		puts = append(puts, put{text, bad})
	}
	accepted := 0
	for range 40_000 {
		n := 1 + r.IntN(3)
		var source, target []string
		var want []put
		for i := range n {
			source = append(source, fmt.Sprintf(`<ph id="%d" equiv="%s"/>`, i+1, of[i]))
		}
		for range 1 + r.IntN(4) {
			x := puts[r.IntN(good)]
			if r.IntN(8) == 0 {
				x = puts[good+r.IntN(len(puts)-good)]
			}
			if x.text == `<ph id="2"/>` && n == 1 { // no such placeholder
				continue
			}
			target, want = append(target, x.text), append(want, x)
		}
		if len(target) == 0 {
			continue
		}
		u := read(t, file(`<unit id="u"><segment><source>`+strings.Join(source, "|")+`</source><target>`+strings.Join(target, "|")+`</target></segment></unit>`)).Units[0]
		sig, fits := verbs.Parse(u.Text.Other), true
		for arg, letters := range sig.Uses {
			for letter := range letters {
				fits = fits && arg < n && string(letter) == of[arg][1:]
			}
		}
		if u.Text.Other == "" { // not translated, for the import
			continue
		}
		if !u.NeedsWork && slices.ContainsFunc(want, func(x put) bool { return x.prints == bad }) {
			t.Fatalf("%q for %q is %q, and needs no work", target, source, u.Text.Other)
		}
		if u.NeedsWork || sig.Broken || !fits || !sig.Reordered && sig.HasArgs() && len(sig.Uses) < n {
			continue
		}
		accepted++
		out := u.Text.Other
		if sig.HasArgs() {
			out = fmt.Sprintf(out, args[:n]...)
		} else {
			out = strings.ReplaceAll(out, "%%", "%")
		}
		printed, typed := map[string]int{}, []string{}
		for i, got := range strings.Split(out, "|") {
			got = strings.TrimSpace(got)
			switch want[i].prints {
			case "":
				continue
			case "?":
				typed = append(typed, got)
			default:
				if got != want[i].prints {
					t.Fatalf("%q for %q prints %q", target, source, out)
				}
			}
			printed[got]++
		}
		if len(printed) < n && slices.ContainsFunc(typed, func(got string) bool { return printed[got] > 1 }) {
			t.Fatalf("%q for %q prints %q, and needs no work", target, source, out)
		}
	}
	if accepted < 5_000 {
		t.Errorf("only %d targets were taken", accepted)
	}
}

// A text that shows people a verb comes back as it was, and needs no work.
func TestRoundTrip_ShownVerbs(t *testing.T) {
	for source, targets := range map[string][]string{
		"Write %%d for %s": {"%s: %%d", "%[1]s %%d %%s", "%%d"},
		"%d%% of %s":       {"%[1]d%%s", "%%s %[1]d", "%d%%%% %s", "%d %% d %s", "%%%d%s", "%%%dx %s", "%% %d%s", "%%%[2]s%[1]d", "%[2]s %[1]d%%ige"},
		"100%%sure, %s":    {"100%%sicher", "100%%sicher, %s", "%%[1]s", "%%1$s, %s"},
		"%*d %d":           {"%[3]d %*[2]d", "%[1]*[2]d %05[3]d", "%5[3]d"},
		"%s %d %*d":        {"%[1]s %[2]d %*[4]d", "%[2]d %*[4]d"},
	} {
		for _, target := range targets {
			want := i18n.Unit{Key: "k", Source: i18n.Forms{Other: source}, Text: i18n.Forms{Other: target}}
			s := write(t, i18n.Translations{Source: "en", Locale: "sl", Units: []i18n.Unit{want}})
			if got := read(t, s).Units[0]; got != want {
				t.Errorf("%q for %q came back as %+v\n%s", target, source, got, s)
			}
		}
	}
}

// A placeholder that stands for an argument once more keeps it when it moves.
func TestRead_ExtraPlaceholderMoves(t *testing.T) {
	text := "%[2]s is owed by %[1]s (ask %s)"
	s := write(t, i18n.Translations{Source: "en", Locale: "sl", Units: []i18n.Unit{{Key: "k", Source: i18n.Forms{Other: "%s owes %s"}, Text: i18n.Forms{Other: text}}}})
	if got := read(t, s).Units[0].Text.Other; got != text {
		t.Errorf("untouched: %q", got)
	}
	const extra = `<ph id="t1" equiv="%s" disp="%[2]s"/>`
	moved := strings.Replace(strings.Replace(s, extra, "", 1), "<target>", "<target>"+extra+": ", 1)
	got := read(t, moved).Units[0].Text.Other
	if out := fmt.Sprintf(got, "Alice", "Bob"); out != "Bob: Bob is owed by Alice (ask )" {
		t.Errorf("moved: %q prints %q", got, out)
	}
}

// A large text takes time by its size, not by its square.
func TestRead_LargeTexts(t *testing.T) {
	if testing.Short() {
		t.Skip("takes seconds")
	}
	var many strings.Builder
	for i := range 30_000 {
		fmt.Fprintf(&many, `<ph id="p%d" equiv="%%s"/>`, i)
	}
	const n = 500_000
	for name, target := range map[string]string{
		"percent signs": strings.Repeat("%", n), "verbs": strings.Repeat("%s", n/2), "other verbs": strings.Repeat("%d", n/2),
		"brackets": strings.Repeat("%[", n/2), "words": strings.Repeat("% .2fkg ", n/8), "%% typed": strings.Repeat("%%d", n/3), "unknown placeholders": strings.Repeat(`<ph id="x" equiv="%d"/>`, 100_000),
	} {
		t.Run(name, func(t *testing.T) {
			read(t, file(`<unit id="u"><segment><source>`+many.String()+`</source><target>`+target+`</target></segment></unit>`))
			read(t, file(`<unit id="u"><segment><source>`+target+`</source><target>`+many.String()+`</target></segment></unit>`))
		})
	}
	var some, indexes strings.Builder
	for i := range most / 4 {
		fmt.Fprintf(&some, `<ph id="p%d" equiv="%%s"/>`, i)
		fmt.Fprintf(&indexes, "%%[%d]s", i+1)
	}
	read(t, file(`<unit id="u"><segment><source>`+some.String()+`</source><target>`+indexes.String()+strings.Repeat("%s", 8*n)+`</target></segment></unit>`))
	read(t, file(`<unit id="u"><segment><source><ph id="1" equiv="`+strings.Repeat("%[", n/2)+`"/></source></segment></unit>`))

	long, ids := strings.Repeat("%d", n), strings.Repeat(`<ph id="a"/>`, n)
	for name, unit := range map[string][2]string{
		"one placeholder of many verbs":   {ph1, `<ph id="x" disp="` + long + `"/>`},
		"placeholders without verbs":      {strings.Repeat(`<ph id="a" equiv="x"/>`, n/2), strings.Repeat(`<ph id="b"/>`, n/2)},
		"one that stands for a long text": {`<ph id="a" equiv="` + long + `"/>`, ids},
		"one that stands for a long word": {`<ph id="a" equiv="` + strings.Repeat("x", n) + `"/>`, ids},
	} {
		t.Run(name, func(t *testing.T) {
			u := read(t, file(`<unit id="u"><segment><source>`+unit[0]+`</source><target>`+unit[1]+`</target></segment></unit>`)).Units[0]
			if len(u.Text.Other) > 10*n {
				t.Errorf("a text of %d bytes", len(u.Text.Other))
			}
		})
	}
}

// A large text takes memory by its size too.
func TestRead_Memory(t *testing.T) {
	const n = 500_000
	verbs := strings.Repeat("%s", n)
	for name, unit := range map[string][2]string{
		"verbs typed in the target": {ph1, verbs},
		"verbs typed in the source": {ph1 + verbs, "a"},
		"a placeholder of verbs":    {`<ph id="1" equiv="` + verbs + `"/>`, `<ph id="1"/>`},
		"what a placeholder shows":  {ph1, ph1 + `<ph id="2" equiv="%s" disp="` + verbs + `"/>`},
	} {
		s := file(`<unit id="u"><segment><source>` + unit[0] + `</source><target>` + unit[1] + `</target></segment></unit>`)
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		read(t, s)
		runtime.ReadMemStats(&after)
		if times := (after.TotalAlloc - before.TotalAlloc) / uint64(len(s)); times > 60 {
			t.Errorf("%s: %d times the file's size", name, times)
		} else {
			t.Logf("%s: %d times the file's size", name, times)
		}
	}
}

func TestWrite_SourceWithoutOther(t *testing.T) {
	f := i18n.Translations{Source: "RU", Locale: "de", Units: []i18n.Unit{{Key: "k", Plural: true, NeedsWork: true,
		Source: i18n.Forms{One: "%d a", Few: "%d b", Many: "%d c"}, Previous: i18n.Forms{Other: "before"}, Text: i18n.Forms{One: "x", Other: "%d y"}}}}
	got := read(t, write(t, f)).Units[0]
	if want := (i18n.Forms{One: "%d a", Many: "%d c"}); got.Source != want || got.Previous.Many != "before" {
		t.Errorf("read %+v", got)
	}
}

// An id stands once in a text, as XLIFF demands.
func TestWrite_IDs(t *testing.T) {
	got := write(t, i18n.Translations{Source: "en", Locale: "sl", Units: []i18n.Unit{{Key: "k", Source: i18n.Forms{Other: "%s"}, Text: i18n.Forms{Other: "%[1]s %[1]s %[1]s"}}}})
	signs := write(t, i18n.Translations{Source: "en", Locale: "sl", Units: []i18n.Unit{{Key: "k", Source: i18n.Forms{Other: "%s"}, Text: i18n.Forms{Other: "%%d %%s %s"}}}})
	// Not "%" alone: Poedit would put it in the place of each percent sign.
	if !strings.Contains(signs, `<ph id="p1" equiv="%%d" disp="%%d"`) || !strings.Contains(signs, `<ph id="p2" equiv="%%s" disp="%%s"`) {
		t.Errorf("texts that look like verbs: %s", signs)
	}
	for _, id := range []string{"1", "t1", "t2"} {
		if n := strings.Count(got[strings.Index(got, "<target>"):], `<ph id="`+id+`"`); n != 1 {
			t.Errorf("%d placeholders %s in the target: %s", n, id, got)
		}
	}
}

func file(units string) string {
	return `<?xml version="1.0"?><xliff xmlns="urn:oasis:names:tc:xliff:document:2.0" version="2.0" srcLang="en" trgLang="sl"><file id="f">` + units + `</file></xliff>`
}

const (
	ph1 = `<ph id="1" equiv="%s"/>`
	ph2 = `<ph id="2" equiv="%d"/>`
	ph3 = `<ph id="3" equiv="%5.2f"/>`
)

// Placeholders that a translator moves or leaves out keep their arguments.
func TestRead_Placeholders(t *testing.T) {
	for _, tt := range []struct{ name, source, target, want string }{
		{"as they were", ph1 + " owes " + ph2, ph1 + ": " + ph2, "%s: %d"},
		{"the other way round", ph1 + " owes " + ph2, ph2 + ": " + ph1, "%[2]d: %[1]s"},
		{"flags and all", ph1 + ph2 + ph3, ph3 + ph1 + ph2, "%5.2[3]f%[1]s%[2]d"},
		{"without the first", ph1 + " owes " + ph2, "x " + ph2, "x %[2]d"},
		{"without the last", ph1 + " owes " + ph2, "x " + ph1, "x %[1]s"},
		{"one of them twice", ph1 + " owes " + ph2, ph1 + ph2 + ph1, "%[1]s%[2]d%[1]s"},
		{"without any", ph1 + " owes " + ph2, "x", "x"},
		{"a tool that keeps only the ids", ph1 + " owes " + ph2, `<ph id="2"/>: <ph id="1"/>`, "%[2]d: %[1]s"},
		{"only the ids, in order", ph1 + " owes " + ph2, `<ph id="1"/>: <ph id="2"/>`, "%s: %d"},
		{"disp in place of equiv", `<ph id="1" disp="%s"/>`, `<ph id="1" disp="%s"/>!`, "%s!"},
		{"written as text", ph1 + " owes " + ph2, "%s: %d", "%s: %d"},
		{"written as text the other way round", ph1 + " owes " + ph2, "%d: %s", "%[2]d: %[1]s"},
		{"one of them written as text", ph1 + " owes " + ph2, ph2 + ": %s", "%[2]d: %[1]s"},
		{"written as text beside the placeholder", ph1 + " owes " + ph2, ph1 + ph2 + ": %s", "%s%d: %%s"}, // these need work: see below
		{"written with an index", ph1 + " owes " + ph2, ph1 + " %[2]d", "%s %[2]d"},
		{"written with a width", ph1 + " owes " + ph2, "%02d: " + ph1, "%%02d: %[1]s"},
		{"a width of the translator's", ph1 + " owes " + ph2, `<ph id="2" equiv="%5d"/>: ` + ph1, "%5[2]d: %[1]s"},
		{"typed again after a move", ph1 + " owes " + ph2, ph2 + " %s " + ph1 + " %s", "%[2]d %%s %[1]s %%s"},
		{"two alike, one with a width", ph1 + `<ph id="2" equiv="%s"/>`, "%5s, %s", "%%5s, %[1]s"},
		{"the second of two alike", ph1 + `<ph id="2" equiv="%s"/>`, "%[2]s", "%[2]s"},
		{"one more that shows no index", ph1, ph1 + `<ph id="9" equiv="%s" disp="%s"/>`, "%s%s"},                                              // refused
		{"one more without the first argument", `<ph id="1" equiv="%[2]d"/>`, `<ph id="1" equiv="%[2]d"/><ph id="9" equiv="%d"/>`, "%[2]d%d"}, // refused
		{"a word after a percent sign", ph2 + "% of", "100%er " + ph2, "100%%er %d"},
		{"two alike written as text", ph1 + `<ph id="2" equiv="%s"/>`, "%s, %s", "%s, %s"},
		{"another verb written as text", ph1 + " owes " + ph2, ph1 + " %x", "%[1]s %%x"},
		{"a percent sign", ph2 + "% of " + ph1, ph2 + " % " + ph1, "%d %% %s"},
		{"a percent sign without verbs", "50% off", "50% manj", "50% manj"},
		{"indexes from the start", `<ph id="1" equiv="%[2]s"/> <ph id="2" equiv="%[1]d"/>`, `<ph id="1" equiv="%[2]s"/>`, "%[2]s"},
		{"natural order for indexes", `<ph id="1" equiv="%[2]s"/> <ph id="2" equiv="%[1]d"/>`, `<ph id="2" equiv="%[1]d"/> <ph id="1" equiv="%[2]s"/>`, "%[1]d %[2]s"},
		{"a width from an argument", `<ph id="1" equiv="%s"/> <ph id="2" equiv="%*d"/>`, `<ph id="2" equiv="%*d"/> <ph id="1" equiv="%s"/>`, "%[2]*[3]d %[1]s"},
		{"one the source doesn't have", ph1, ph1 + `<ph id="9" equiv="%x"/>`, "%s%x"},
		{"two in one", `<ph id="1" equiv="%s%s"/>`, `<ph id="1" equiv="%s%s"/>`, "%s%s"},
		{"an index and what follows it", ph1 + ph2 + ph3, `<ph id="2" equiv="%[2]d"/><ph id="3" equiv="%5.2f"/>`, "%[2]d%5.2f"},
		{"a tool's own placeholder", `<ph id="1" equiv="[br]"/>` + ph2, ph2 + `<ph id="1" equiv="[br]"/>`, "%d[br]"},
		{"a tool's own beside two alike", `<ph id="b" equiv="[b]"/>` + ph1 + ` paid <ph id="2" equiv="%s"/>`, `<ph id="b"/><ph id="2" equiv="%s"/> from ` + ph1, "[b]%[2]s from %[1]s"},
		{"a tool's own percent sign", `<ph id="1" equiv="50% off"/>`, `<ph id="1" equiv="50% off"/>, 20%x`, "50% off, 20%x"},
		{"one with an index, and the other", ph1 + `<ph id="2" equiv="%s"/>`, "%[1]s: %s", "%[1]s: %s"},
		{"only a tool's own", `50% <ph id="b" equiv="[b]"/>`, `50% <ph id="b"/>`, "50% [b]"},
	} {
		f := read(t, file(`<unit id="u" name="k"><segment><source>`+tt.source+`</source><target>`+tt.target+`</target></segment></unit>`))
		if got := f.Units[0].Text.Other; got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}

// What tools do to a file, and the standard allows.
func TestRead_OtherToolsFiles(t *testing.T) {
	f := read(t, "\ufeff"+file(`
<notes><note category="i18n-exported"> 2026-12-26T06:00:00+02:00 </note><note>x</note></notes>
<skeleton href="https://example.com/x"/>
<!-- a comment --><?pi x?>
<x:meta xmlns:x="urn:x"><x:unit name="not one"><x:segment/></x:unit></x:meta>
<group id="g" name="folder"><unit id="u0" name="in a group"><segment><source>a</source><target>b</target></segment></unit></group>
<unit id="u1"><segment state="final"><source>no name</source><target>x</target></segment></unit>
<unit id="u2" name="segments"><notes><note category="i18n-previous">before</note></notes>
  <segment id="s1" state="reviewed"><source>One.</source><target>Ena.</target></segment>
  <ignorable><source> </source></ignorable>
  <segment id="s2"><source>Two.</source><target>Dva.</target></segment></unit>
<unit id="u3" name="another order"><segment><source>1</source><target order="3">a</target></segment><ignorable><source>-</source><target>+</target></ignorable><segment><source>2</source><target order="1">b</target></segment></unit>
<unit id="u4" name="half"><segment><source>One.</source><target>Ena.</target></segment><segment><source>Two.</source></segment></unit>
<unit id="u5" name="marked"><segment><source>a <pc id="1">b <mrk id="m" type="term">c</mrk></pc></source><target>x <pc id="1">y <mrk id="m">z</mrk></pc><sm id="q"/><cp hex="0007"/></target></segment></unit>
<unit id="u6" name="needs work"><segment state="initial"><source>a</source><target>b</target></segment></unit>
<unit id="u7" name="empty"><segment state="initial"><source>a</source><target></target></segment></unit>
<unit id="u8" name="cdata"><segment><source>a</source><target><![CDATA[<b> & 50%]]></target></segment></unit>
<unit id="u9" name="nothing"/>
<unit id="u11" name="a copied space"><segment><source>a</source></segment><ignorable><source> </source><target> </target></ignorable></unit>
<unit id="u12" name="far apart"><segment><source>1</source><target order="9223372036854775807">a</target></segment><segment><source>2</source><target order="-9223372036854775808">b</target></segment></unit>
<group id="g2" type="i18n:plural"><unit id="u13" type="i18n:other"><segment><source>a</source><target>b</target></segment></unit></group>
<unit id="u10" name="only the space"><segment><source>a</source></segment><ignorable><source> </source></ignorable></unit>
`))
	other := func(s string) i18n.Forms { return i18n.Forms{Other: s} }
	want := i18n.Translations{Source: "en", Locale: "sl", Exported: exported, Units: []i18n.Unit{
		{Key: "in a group", Source: other("a"), Text: other("b")},
		{Key: "u1", Source: other("no name"), Text: other("x")},
		{Key: "segments", Source: other("One. Two."), Previous: other("before"), Text: other("Ena. Dva.")},
		{Key: "another order", Source: other("1-2"), Text: other("b+a")},
		{Key: "half", Source: other("One.Two."), Text: other("Ena."), NeedsWork: true},
		{Key: "marked", Source: other("a b c"), Text: other("x y z\a")},
		{Key: "needs work", Source: other("a"), Text: other("b"), NeedsWork: true},
		{Key: "empty", Source: other("a")},
		{Key: "cdata", Source: other("a"), Text: other("<b> & 50%")},
		{Key: "nothing"},
		{Key: "a copied space", Source: other("a ")},
		{Key: "far apart", Source: other("12"), Text: other("ba")},
		{Key: "g2", Plural: true, Source: other("a"), Text: other("b")},
		{Key: "only the space", Source: other("a ")},
	}}
	if len(f.Units) != len(want.Units) || f.Exported != want.Exported {
		t.Fatalf("Read = %+v", f)
	}
	for i := range want.Units {
		if f.Units[i] != want.Units[i] {
			t.Errorf("%+v\nwant %+v", f.Units[i], want.Units[i])
		}
	}
}

func TestRead_Refuses(t *testing.T) {
	head := `<xliff xmlns="urn:oasis:names:tc:xliff:document:2.0" version="2.0" srcLang="en" trgLang="sl">`
	unit := `<unit id="u" name="k"><segment><source>a</source></segment></unit>`
	form := func(kind string) string {
		return `<unit id="u" type="` + kind + `"><segment><source>a</source></segment></unit>`
	}
	for name, tt := range map[string]struct{ file, why string }{
		"nothing":                {"", "no xliff element"},
		"text":                   {"msgid \"\"\n", "no xliff element"},
		"a page":                 {"<html></html>", "not an XLIFF 2.0 file"},
		"version 1.2":            {`<xliff xmlns="urn:oasis:names:tc:xliff:document:1.2" version="1.2"/>`, "not an XLIFF 2.0 file"},
		"version 2.2":            {`<xliff xmlns="urn:oasis:names:tc:xliff:document:2.2" version="2.2" srcLang="en" trgLang="sl"/>`, "not an XLIFF 2.0 file"},
		"no namespace":           {`<xliff version="2.0" srcLang="en" trgLang="sl"/>`, "not an XLIFF 2.0 file"},
		"no source language":     {strings.Replace(head, "srcLang", "x", 1) + "</xliff>", "srcLang"},
		"no language":            {strings.Replace(head, "trgLang", "x", 1) + "</xliff>", "trgLang"},
		"not a language":         {strings.Replace(head, `"sl"`, `"the Slovenian"`, 1) + "</xliff>", "trgLang"},
		"a DOCTYPE":              {`<!DOCTYPE xliff [<!ENTITY a "b">]>` + head + "</xliff>", "DOCTYPE"},
		"an entity":              {file(`<unit id="u"><segment><source>&a;</source></segment></unit>`), "entity"},
		"another encoding":       {`<?xml version="1.0" encoding="ISO-8859-2"?>` + head + "</xliff>", "encoding"},
		"too deep":               {file(strings.Repeat("<group>", 40) + strings.Repeat("</group>", 40)), "nested"},
		"too deep in a text":     {file(`<unit id="u"><segment><source>` + strings.Repeat("<pc>", 40) + strings.Repeat("</pc>", 40)), "nested"},
		"too deep in a stranger": {file(strings.Repeat("<x>", 40) + strings.Repeat("</x>", 40)), "nested"},
		"cut off":                {head + `<file id="f">` + unit, "EOF"},
		"cut off after a unit":   {file(unit)[:200], "EOF"},
		"mixed up":               {head + `<file id="f"></xliff></file>`, "closed by"},
		"broken after the end":   {file(unit) + "<", "EOF"},
		"one key twice":          {file(unit + unit), "a second unit"},
		"a form twice":           {file(`<group type="i18n:plural" name="k">` + form("i18n:one") + form("i18n:one") + `</group>`), "form of its own"},
		"no form":                {file(`<group type="i18n:plural" name="k">` + form("") + `</group>`), "form of its own"},
		"an unknown form":        {file(`<group type="i18n:plural" name="k">` + form("i18n:dozen") + `</group>`), "form of its own"},
		"a cp without a number":  {file(`<unit id="u"><segment><source><cp hex="x"/></source></segment></unit>`), "a cp"},
		"a cp too large":         {file(`<unit id="u"><segment><source><cp hex="FFFFFFFF"/></source></segment></unit>`), "a cp"},
		"half a character":       {file(`<unit id="u"><segment><source><cp hex="D800"/></source></segment></unit>`), "a cp"},
		"bytes that aren't text": {file("\n\n<unit id=\"\xff\"/>"), "line 3: not UTF-8"},
	} {
		t.Run(name, func(t *testing.T) {
			f, err := Read(strings.NewReader(tt.file), 0)
			if !errors.Is(err, i18n.ErrFileSyntax) || !strings.Contains(err.Error(), tt.why) {
				t.Errorf("Read = %+v, %v; want %q in the error", f, err, tt.why)
			}
		})
	}
	// The line is where the reader stopped.
	_, err := Read(strings.NewReader(head+"\n<file id=\"f\">\n"+unit+"\n"+unit+"\n</file></xliff>"), 0)
	if err == nil || !strings.Contains(err.Error(), "line 4: ") {
		t.Errorf("the second unit is in line 4: %v", err)
	}
}

func TestRead_Limit(t *testing.T) {
	s := file("")
	if _, err := Read(strings.NewReader(s), int64(len(s))); err != nil {
		t.Errorf("a file of exactly the limit: %v", err)
	}
	if _, err := Read(strings.NewReader(s), int64(len(s)-1)); !errors.Is(err, i18n.ErrFileSize) {
		t.Errorf("one byte too many: %v", err)
	}
}

// From the store to a file and back, and the same as through a PO file.
func TestExportImport(t *testing.T) {
	setup := func() *i18n.Translator {
		tr := i18ntest.New(t, i18n.Locale{Code: "en"})
		if err := tr.CreateLocale(i18n.Locale{Code: "ar"}); err != nil {
			t.Fatal(err)
		}
		return tr
	}
	export := func(tr *i18n.Translator) i18n.Translations {
		f, err := tr.Export("ar", i18n.Query{Prefix: "xliff."})
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	tr := setup()
	f := read(t, write(t, export(tr)))
	if cs, err := tr.Import("ar", f); err != nil || len(cs) != 0 {
		t.Errorf("a file nobody touched: %+v, %v", cs, err)
	}
	for i := range f.Units {
		u := &f.Units[i]
		if !u.Plural {
			u.Text.Other = testtext.Arabic(u.Source.Other)
			continue
		}
		for _, x := range i18n.FormsOf("ar") {
			from := u.Source.Get(x.Form)
			if from == "" {
				from = u.Source.Other
			}
			u.Text.Set(x.Form, testtext.Arabic(string(x.Form))+" "+from)
		}
	}
	cs, err := tr.Import("ar", read(t, write(t, f)))
	if err != nil || len(cs.Of(i18n.ChangeAdded)) != 7 || len(cs) != 7 {
		t.Fatalf("Import = %+v, %v", cs, err)
	}
	ctx := i18ntest.Context(t, tr, "ar")
	if got, want := i18n.T(ctx, "xliff.bought", 3, "Sara"), testtext.Arabic("few")+" Sara bought 3"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	// All of it again, untouched, with one text stale.
	if err := tr.Set("en", "xliff.title", "All orders"); err != nil {
		t.Fatal(err)
	}
	cs, err = tr.Preview("ar", read(t, write(t, export(tr))))
	if err != nil || len(cs) != 1 || cs[0].Kind != i18n.ChangeUnfinished {
		t.Errorf("exported again and untouched: %+v, %v", cs, err)
	}

	var b bytes.Buffer
	if err := po.Write(&b, f); err != nil {
		t.Fatal(err)
	}
	fromPO, err := po.Read(&b, 0)
	if err != nil {
		t.Fatal(err)
	}
	for i, u := range read(t, write(t, f)).Units {
		if u.Text != fromPO.Units[i].Text || u.Key != fromPO.Units[i].Key {
			t.Errorf("XLIFF has %+v, PO %+v", u, fromPO.Units[i])
		}
	}
}

// FuzzRead: no file makes Read panic or hang, and what it reads, Write writes
// so that it reads the same.
func FuzzRead(f *testing.F) {
	f.Add(write(f, slovenian))
	f.Add(file(`<unit id="u" name="k"><segment><source>` + ph1 + ph2 + `%</source><target>` + ph2 + `%<cp hex="1"/></target></segment></unit>`))
	f.Add(file(`<group type="i18n:plural" name="k"><unit id="a" type="i18n:one"><segment state="initial"><source>` + ph2 + `</source><target>x</target></segment></unit></group>`))
	f.Fuzz(func(t *testing.T, s string) {
		got, err := Read(strings.NewReader(s), 1<<20)
		if err != nil {
			return
		}
		again, err := Read(strings.NewReader(write(t, got)), 0)
		if err != nil {
			t.Fatalf("Write's own file: %v\n%s", err, write(t, got))
		}
		if len(again.Units) != len(got.Units) {
			t.Errorf("%d units, then %d", len(got.Units), len(again.Units))
		}
	})
}

// FuzzTranslation: a translation that fits its source comes back from a file
// printing the same, and unchanged.
func FuzzTranslation(f *testing.F) {
	for _, s := range [][2]string{{"%s owes %d", "%[2]d: %[1]s"}, {"%d%% off", "-%d%%"}, {"50% off", "50% Rabatt"}, {"%[2]*[1]d", "%[2]*[1]d"}, {"%s %s", "%[2]s"}, {"%v", "\x01%v\r\n"}} {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, source, target string) {
		if !utf8.ValidString(source) || !utf8.ValidString(target) || oddPercent(source) || oddPercent(target) {
			return
		}
		if sig := verbs.Parse(target); !sig.Reordered && target != "" {
			for arg := range verbs.Parse(source).Uses {
				if sig.Uses[arg] == nil {
					return // doesn't fit: it leaves an argument out without saying so
				}
			}
		}
		uses := verbs.Parse(source).Uses
		for arg, verbs := range verbs.Parse(target).Uses {
			for verb := range verbs {
				if !uses[arg][verb] {
					return // doesn't fit
				}
			}
		}
		tr := i18n.Translations{Source: "en", Locale: "sl", Units: []i18n.Unit{{Key: "k", Source: i18n.Forms{Other: source}, Text: i18n.Forms{Other: target}}}}
		if got := read(t, write(t, tr)).Units[0]; got != tr.Units[0] {
			t.Errorf("%q for %q came back as %+v\n%s", target, source, got, write(t, tr))
		}
	})
}

// oddPercent reports a percent sign that fmt can't read, or prints although
// it isn't written "%%", which comes back as "%%"; and a verb that is a control
// character, for which an attribute has no place.
func oddPercent(s string) bool {
	return slices.ContainsFunc(verbs.Split(s), func(p verbs.Part) bool {
		if p.Args != nil {
			return strings.ContainsFunc(p.Text, func(r rune) bool { return r < ' ' || r > 0xfffd && r < 0x10000 })
		}
		return strings.Contains(strings.ReplaceAll(p.Text, "%%", ""), "%")
	})
}
