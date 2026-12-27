package i18n

import (
	"errors"
	"log/slog"
	"testing"
)

// percentTexts are texts with a percent sign that fmt would read as a
// directive, each with a translation that has none like it. An app shows them
// without arguments, where a % is just a character (interface §5.2).
var percentTexts = []struct{ name, text, translation string }{
	{"a verb after a space", "50% off", "50% Rabatt"},
	{"another verb after a space", "5% discount", "Rabatt: 5%"},
	{"punctuation", "Save 10%!", "Jetzt 10% sparen!"},
	{"a bracket", "All of it (100%)", "Alles (100%)."},
	{"two of them", "10%, then 20% off", "Erst 10%, dann 20% Rabatt"},
	{"a hyphen", "A 50%-discount", "Ein Rabatt von 50%"},
	{"a sign before the number", "Now %50 cheaper", "Jetzt 50% billiger"},
	{"a dash after it", "50% \u2014 today", "Heute 50%"},
	{"another alphabet after it", "50%\u00e9", "Heute 50%"},
	{"at the end", "Up to 100%", "Bis zu 100%"},
}

func TestRegression_PercentInPlainText(t *testing.T) {
	for _, tt := range percentTexts {
		t.Run(tt.name, func(t *testing.T) {
			var log logRecorder
			tr := newT(t, testDB(t), release("k", tt.text), WithLogger(slog.New(&log)))
			mustLoad(t, tr)
			addLocale(t, tr, "de")
			addLocale(t, tr, "de-AT")

			if err := tr.Set("de", "k", tt.translation); err != nil {
				t.Fatalf("Set(%q) for %q: %v", tt.translation, tt.text, err)
			}
			if got := T(in(tr, "de"), "k"); got != tt.translation {
				t.Errorf("T without args = %q, want %q", got, tt.translation)
			}
			es, err := tr.Search("de", Query{})
			if err != nil || len(es) != 1 {
				t.Fatalf("Search = %v, %v", es, err)
			}
			if e := es[0]; e.Misfit || e.Text != tt.translation {
				t.Errorf("entry: Misfit %v, Text %q; want false, %q", e.Misfit, e.Text, tt.translation)
			}
			// A regional locale shows, and is based on, its language's text.
			if es, _ = tr.Search("de-AT", Query{}); es[0].Text != tt.translation {
				t.Errorf("de-AT shows %q, want %q", es[0].Text, tt.translation)
			}
			if err := tr.Set("de-AT", "k", "x"); err != nil {
				t.Fatal(err)
			}
			if es, _ = tr.Search("de-AT", Query{}); es[0].Base != tt.translation {
				t.Errorf("de-AT is based on %q, want %q", es[0].Base, tt.translation)
			}
			mustLoad(t, tr)
			if n := log.count("no longer fits"); n != 0 {
				t.Errorf("Load warned %d times that a translation doesn't fit", n)
			}
		})
	}
}

// A white-label edit of the source text is checked like a translation.
func TestPercentInPlainText_Source(t *testing.T) {
	tr := newT(t, testDB(t), release("k", "50% off"))
	mustLoad(t, tr)
	if err := tr.Set("en", "k", "Half price"); err != nil {
		t.Fatal(err)
	}
	addLocale(t, tr, "de")
	es, err := tr.Search("de", Query{})
	if err != nil || es[0].Source != "Half price" || es[0].Text != "Half price" {
		t.Errorf("Search = %+v, %v", es, err)
	}
}

// Texts that can only be formats are still guarded, also when one of their
// percent signs could be plain.
func TestPercentInFormat(t *testing.T) {
	for _, tt := range []struct{ text, override string }{
		{"%d items", "items"},
		{"%s: 50%% off", "%d: 50%% off"},
		{"%5d", "x"},
		{"%-8s|", "|"},
		{"%+d", "x"},
		{"%.2f%%", "2%"},
		{"%[1]d", "%[1]s"},
		{"%*d", "%d"},
		{"%d of % d", "%d"},
	} {
		tr := newT(t, testDB(t), release("k", tt.text))
		mustLoad(t, tr)
		addLocale(t, tr, "de")
		if err := tr.Set("de", "k", tt.override); !errors.Is(err, ErrFormat) {
			t.Errorf("Set(%q) for %q = %v, want ErrFormat", tt.override, tt.text, err)
		}
	}
}

// Whatever a text looks like, T with arguments never shows one of fmt's
// errors because of a translation.
func TestPercentInPlainText_WithArgs(t *testing.T) {
	tr := newT(t, testDB(t), release("hex", "% x"))
	mustLoad(t, tr)
	addLocale(t, tr, "de")
	if err := tr.Set("de", "hex", "50% Rabatt"); err != nil {
		t.Fatal(err)
	}
	if got := T(in(tr, "de"), "hex", "ab"); got != "61 62" {
		t.Errorf("with args = %q, want the code's text formatted", got)
	}
	if err := tr.Set("de", "hex", "(% x)"); err != nil {
		t.Fatal(err)
	}
	if got := T(in(tr, "de"), "hex", "ab"); got != "(61 62)" {
		t.Errorf("with args = %q, want the translation formatted", got)
	}
}
