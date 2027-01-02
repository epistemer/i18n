package po

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/epistemer/i18n"
	"github.com/epistemer/i18n/i18ntest"
	"github.com/epistemer/i18n/internal/plural"
	"github.com/epistemer/i18n/internal/testtext"
)

var (
	_ = i18n.Key("po.title", "Orders")
	_ = i18n.Key("po.delivered", "Delivered to %s on %s")
	_ = i18n.Key("po.lines", "First\nsecond \"quoted\"\n\tthird\\")
	_ = i18n.Key("po.off", "50% off")
	_ = i18n.Plural("po.books", i18n.Forms{One: "One book", Other: "%d books"})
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
	{Key: "page.cart.books", Plural: true, Source: i18n.Forms{One: "%d book", Other: "%d books"},
		Text: i18n.Forms{One: "%d knjiga", Two: "%d knjigi", Few: "%d knjige", Other: "%d knjig"}},
	{Key: "page.order.delivered", Source: i18n.Forms{Other: "Delivered to %s on %s"}, Previous: i18n.Forms{Other: "Delivered to %s"},
		Text: i18n.Forms{Other: "Dostavljeno: %s"}, NeedsWork: true},
	{Key: "page.order.title", Source: i18n.Forms{Other: "Order %d"}},
	{Key: "page.promo", Source: i18n.Forms{Other: "50% off\ntoday"}, Hidden: true},
}}

// The file of interface §8.7, and the rest of what Write can put in one.
func TestWrite(t *testing.T) {
	const want = `msgid ""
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

#, go-format
msgctxt "page.order.title"
msgid "Order %d"
msgstr ""

#. Hidden on purpose: this text shows nothing. A translation makes it show again.
msgctxt "page.promo"
msgid ""
"50% off\n"
"today"
msgstr ""
`
	if got := write(t, slovenian); got != want {
		t.Errorf("Write =\n%s\nwant\n%s", got, want)
	}
}

func TestWrite_Error(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	r.Close()
	w.Close()
	if err := Write(w, slovenian); err == nil {
		t.Error("a write that fails gives no error")
	}
}

func TestRead_WhatWriteWrote(t *testing.T) {
	want := slovenian
	want.Units = slices.Clone(want.Units)
	want.Units[3].Hidden = false // a comment for people
	if got := read(t, write(t, slovenian)); !reflect.DeepEqual(got, want) {
		t.Errorf("Read = %+v\nwant   %+v", got, want)
	}
}

// Every character a text can have comes back as it was.
func TestRoundTrip_Characters(t *testing.T) {
	texts := []string{
		"a", " a ", "\n", "a\n", "\na", "a\n\nb\n", "\"", `\`, `\n`, "a\\", "\ta\rb\a\b\f\v", "\x01\x7f", "#, fuzzy", "msgid \"x\"",
		"\u00e9\u2026\U0001f600", testtext.Arabic("some text"), "\u200f(1)", "'?", "%%", "\r\n", "x\ufeff",
	}
	f := i18n.Translations{Source: "en", Locale: "ar", Exported: exported}
	for i, s := range texts {
		f.Units = append(f.Units, i18n.Unit{Key: fmt.Sprintf("k%d %s", i, s), Source: i18n.Forms{Other: s}, Text: i18n.Forms{Other: s}})
	}
	if got := read(t, write(t, f)); !reflect.DeepEqual(got, f) {
		for i := range f.Units {
			if got.Units[i] != f.Units[i] {
				t.Errorf("%q came back as %+v", texts[i], got.Units[i])
			}
		}
	}
}

// The rule Write puts in a file is the language's own, for every language.
func TestRoundTrip_EveryLanguage(t *testing.T) {
	for _, code := range plural.Codes() {
		u := i18n.Unit{Key: "k", Plural: true, Source: i18n.Forms{One: "One", Other: "%d"}}
		for _, x := range i18n.FormsOf(code) {
			u.Text.Set(x.Form, string(x.Form)+" %d")
		}
		f := i18n.Translations{Source: "en", Locale: code, Units: []i18n.Unit{u}}
		if got := read(t, write(t, f)); !reflect.DeepEqual(got, f) {
			t.Errorf("%s: %+v, want %+v", code, got, f)
		}
	}
}

// The source language may have other forms than one and other; a file has room
// for two.
func TestRoundTrip_SourceLanguages(t *testing.T) {
	all := i18n.Forms{Zero: "zero", One: "one", Two: "two", Few: "few", Many: "many", Other: "other"}
	for source, want := range map[string]i18n.Forms{
		"":   {One: "one", Other: "other"},
		"en": {One: "one", Other: "other"},
		"ar": {One: "one", Other: "other"},
		"ru": {One: "one", Many: "many"},
		"ja": {Other: "other"},
	} {
		var forms i18n.Forms
		for _, x := range i18n.FormsOf(max(source, "en")) {
			forms.Set(x.Form, all.Get(x.Form))
		}
		f := i18n.Translations{Source: source, Locale: "fr", Units: []i18n.Unit{{Key: "k", Plural: true, Source: forms}}}
		if source == "" {
			f.Units[0].Source = i18n.Forms{One: "one", Other: "other"}
		}
		if got := read(t, write(t, f)); got.Source != source || got.Units[0].Source != want {
			t.Errorf("source %q: %+v, want %+v", source, got.Units[0].Source, want)
		}
	}
}

func header(fields string) string {
	return "msgid \"\"\nmsgstr \"\"\n" + fields + "\n"
}

const plurals = `
msgctxt "k"
msgid "a"
msgid_plural "b"
msgstr[0] "zero"
msgstr[1] "one"
msgstr[2] "two"
`

// A tool that saves a file may write the language's rule in its own words, with
// the forms in another order or fewer of them.
func TestRead_OtherToolsRules(t *testing.T) {
	forms := func(one, few, many string) i18n.Forms { return i18n.Forms{One: one, Few: few, Many: many} }
	for name, tt := range map[string]struct {
		rule string
		want i18n.Forms
	}{
		"Poedit's":         {`nplurals=3; plural=(n%10==1 && n%100!=11 ? 0 : n%10>=2 && n%10<=4 && (n%100<12 || n%100>14) ? 1 : 2);`, forms("zero", "one", "two")},
		"another order":    {`nplurals=3; plural=(n%10==1 && n%100!=11 ? 2 : n%10>=2 && n%10<=4 && (n%100<10 || n%100>=20) ? 0 : 1);`, forms("two", "zero", "one")},
		"no spaces, no ;":  {`nplurals=3;plural=n%10==1&&n%100!=11?0:n%10>=2&&n%10<=4&&(n%100<12||n%100>14)?1:2`, forms("zero", "one", "two")},
		"a fourth, unused": {`nplurals=4; plural=(n%10==1 && n%100!=11 ? 0 : n%10>=2 && n%10<=4 && (n%100<12 || n%100>14) ? 1 : n==n ? 2 : 3);`, forms("zero", "one", "two")},
	} {
		f, err := Read(strings.NewReader(header(`"Language: ru\n"`+"\n"+`"Plural-Forms: `+tt.rule+`\n"`)+plurals), 0)
		if err != nil || f.Units[0].Text != tt.want {
			t.Errorf("%s: %+v, %v; want %+v", name, f.Units, err, tt.want)
		}
	}
	// A tool that knows fewer forms had its translator write fewer texts.
	two := header(`"Language: ru\n"`+"\n"+`"Plural-Forms: nplurals=2; plural=n%10!=1 || n%100==11;\n"`) + strings.Replace(plurals, "msgstr[2] \"two\"\n", "", 1)
	for _, s := range []string{two, two + "msgstr[2] \"\"\n"} {
		if f, err := Read(strings.NewReader(s), 0); err != nil || f.Units[0].Text != forms("zero", "one", "one") {
			t.Errorf("two forms for three: %+v, %v", f.Units, err)
		}
	}
	for name, rule := range map[string]string{
		"none":                 "",
		"fewer than there are": "nplurals=2; plural=n%10!=1 || n%100==11;",
		"one for all of them":  "nplurals=1; plural=0;",
		"English in Russian":   "nplurals=2; plural=(n != 1);",
		"more than it says":    "nplurals=2; plural=(n%10==1 && n%100!=11 ? 0 : n%10>=2 && n%10<=4 && (n%100<12 || n%100>14) ? 1 : 2);",
		"dividing by zero":     "nplurals=3; plural=n%(n-n);",
		"dividing by zero, 2":  "nplurals=3; plural=1/0;",
		"no count":             "plural=0;",
		"a count of zero":      "nplurals=0; plural=0;",
		"a huge count":         "nplurals=4000000000; plural=0;",
		"no rule":              "nplurals=3;",
		"half a rule":          "nplurals=3; plural=n ? 1;",
		"not a rule":           "nplurals=3; plural=EXPRESSION;",
		"something after it":   "nplurals=1; plural=0 0;",
		"too deep":             "nplurals=1; plural=" + strings.Repeat("(", 500) + "0" + strings.Repeat(")", 500) + ";",
		"too many nots":        "nplurals=1; plural=" + strings.Repeat("!", 500) + "0;",
		"too long":             "nplurals=1; plural=0" + strings.Repeat("+0", 2000) + ";",
		"a number too large":   "nplurals=1; plural=99999999999999999999;",
		"an operator alone":    "nplurals=1; plural=n%;",
		"a parenthesis open":   "nplurals=1; plural=(n;",
		"wrapping below zero":  "nplurals=1; plural=n-1;",
		"a letter besides n":   "nplurals=1; plural=x;",
		"an assignment":        "nplurals=1; plural=n=1;",
		"nothing for a colon":  "nplurals=1; plural=n?0:;",
		"nothing for a choice": "nplurals=1; plural=n?:0;",
	} {
		_, err := Read(strings.NewReader(header(`"Language: ru\n"`+"\n"+`"Plural-Forms: `+rule+`\n"`)+plurals), 0)
		if !errors.Is(err, i18n.ErrFilePlurals) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// The rule doesn't matter while no plural text is translated.
	empty := strings.NewReplacer("zero", "", "one", "", "two", "").Replace(plurals)
	if f, err := Read(strings.NewReader(header(`"Language: ru\n"`)+empty), 0); err != nil || f.Units[0].Text != (i18n.Forms{}) {
		t.Errorf("nothing translated: %+v, %v", f, err)
	}
}

func TestRule(t *testing.T) {
	for s, want := range map[string]func(n uint64) uint64{
		"n":                      func(n uint64) uint64 { return n },
		"!n":                     func(n uint64) uint64 { return b(n == 0) },
		"!!n+1":                  func(n uint64) uint64 { return b(n != 0) + 1 },
		"1+2*n":                  func(n uint64) uint64 { return 1 + 2*n },
		"(1+2)*n":                func(n uint64) uint64 { return 3 * n },
		"20-n-3":                 func(n uint64) uint64 { return 20 - n - 3 },
		"n/3%2":                  func(n uint64) uint64 { return n / 3 % 2 },
		"n<3==1":                 func(n uint64) uint64 { return b(n < 3) },
		"n==1||n==2&&n==3":       func(n uint64) uint64 { return b(n == 1) },
		"n>=2 && n<=4":           func(n uint64) uint64 { return b(n >= 2 && n <= 4) },
		"n>4":                    func(n uint64) uint64 { return b(n > 4) },
		"n!=1":                   func(n uint64) uint64 { return b(n != 1) },
		"n?n==1?7:8:9":           func(n uint64) uint64 { return map[bool]uint64{true: 9}[n == 0] + 7*b(n == 1) + 8*b(n > 1) },
		"n==0 || 6/n > 2":        func(n uint64) uint64 { return b(n <= 2) }, // the right side isn't looked at for 0
		"n!=0 && 6/n > 2":        func(n uint64) uint64 { return b(n == 1 || n == 2) },
		"n>1 ? 1 : 0 ? 5 : \t 6": func(n uint64) uint64 { return map[bool]uint64{true: 1, false: 6}[n > 1] },
	} {
		_, rule, err := parseRule("nplurals=6; plural=" + s)
		if err != nil {
			t.Errorf("%s: %v", s, err)
			continue
		}
		for n := range uint64(12) {
			if got, ok := rule(n); !ok || got != want(n) {
				t.Errorf("%s for %d = %d, %v; want %d", s, n, got, ok, want(n))
			}
		}
	}
}

// Every number that a language tells apart is tried, however large.
func TestRead_RuleWrongForLargeNumbers(t *testing.T) {
	good := plural.For("kw").Gettext
	for _, part := range []string{"n%100000==40000 || ", "n%100000==60000 || ", " || n%100000==80000", " || n!=0 && n%1000000==100000"} {
		wrong := strings.Replace(good, part, "", 1)
		if wrong == good {
			t.Fatalf("the rule has no %q: %s", part, good)
		}
		for rule, ok := range map[string]bool{good: true, wrong: false} {
			count, x, err := parseRule("nplurals=6; plural=(" + rule + ");")
			if err != nil {
				t.Fatal(err)
			}
			if _, matched := match(count, x, plural.For("kw")); matched != ok {
				t.Errorf("without %q: %v", part, matched)
			}
		}
	}
}

func b(is bool) uint64 {
	if is {
		return 1
	}
	return 0
}

// What other tools do to a file and msgfmt accepts.
func TestRead_OtherToolsFiles(t *testing.T) {
	f := read(t, strings.ReplaceAll("\ufeff"+`# A comment.
#, fuzzy
msgid   ""
msgstr"Language: pt_BR\n"
  "Content-Type: text/plain; charset=utf-8\n"
"X-I18n-Exported: 2026-12-26T06:00:00+02:00\n"

#~| msgid "old"
#, fuzzy
#~ msgctxt "gone"
#~ msgid "gone"
#~ msgstr "gone"

#: file.go:12
#  A translator's note
#, c-format
#| msgctxt "k"
#| msgid "before"
msgctxt "k"
msgid "a" "b"
"c"
# in between
msgstr "\x41\102\?"
msgid "no context"
msgstr "x"
#, go-format,  fuzzy
msgctxt "f"
msgid "f"
msgstr "y"
#, fuzzy
msgctxt "g"
msgid "g"
msgstr ""
#=fuzzy
msgctxt "h"
msgid "h"
msgstr "z"
`, "\n", "\r\n"))
	want := i18n.Translations{Locale: "pt-BR", Exported: exported, Units: []i18n.Unit{
		{Key: "k", Source: i18n.Forms{Other: "abc"}, Previous: i18n.Forms{Other: "before"}, Text: i18n.Forms{Other: "AB?"}},
		{Key: "no context", Source: i18n.Forms{Other: "no context"}, Text: i18n.Forms{Other: "x"}},
		{Key: "f", Source: i18n.Forms{Other: "f"}, Text: i18n.Forms{Other: "y"}, NeedsWork: true},
		{Key: "g", Source: i18n.Forms{Other: "g"}},
		{Key: "h", Source: i18n.Forms{Other: "h"}, Text: i18n.Forms{Other: "z"}, NeedsWork: true},
	}}
	if !reflect.DeepEqual(f, want) {
		t.Errorf("Read = %+v\nwant   %+v", f, want)
	}
}

// One text on very many lines takes time by its size, not by its square.
func TestRead_ManyLines(t *testing.T) {
	line := strings.Repeat("a", 60)
	const n = 250_000
	f := read(t, header(`"Language: sl\n"`)+"msgid \"k\"\nmsgstr \"\"\n"+strings.Repeat(`"`+line+"\"\n", n))
	if got := len(f.Units[0].Text.Other); got != n*len(line) {
		t.Errorf("%d bytes", got)
	}
}

// As msgcat reads them.
func TestRead_Escapes(t *testing.T) {
	for s, want := range map[string]string{
		`"\x0041\x41z"`: "AAz", `"\x4142"`: "B", `"\1012"`: "A2", `"\303\251"`: "\u00e9", "\"\\303\"\n\"\\251\"": "\u00e9", `"\xc3" "\xa9"`: "\u00e9",
	} {
		if got := read(t, header(`"Language: sl\n"`)+"msgid \"k\"\nmsgstr "+s+"\n").Units[0].Text.Other; got != want {
			t.Errorf("%s = %q, want %q", s, got, want)
		}
	}
	for _, charset := range []string{"UTF-8", "utf8", "ASCII", "US-ASCII", `\"UTF-8\"`, "UTF-8; format=flowed", "CHARSET"} {
		read(t, header(`"Language: sl\n"`+"\n"+`"Content-Type: text/plain; charset=`+charset+`\n"`))
	}
}

func TestRead_Languages(t *testing.T) {
	for s, want := range map[string]string{
		"sl": "sl", "ar_EG": "ar-EG", "zh-Hant": "zh-Hant", "zh_hant_TW": "zh-Hant-TW", "sr@latin": "sr-Latn", "sr_RS@latin": "sr-Latn-RS",
		"de_DE.UTF-8": "de-DE", "ca@valencia": "ca", "uz@Cyrillic": "uz-Cyrl", "": "", "Slovenian language": "", "_": "",
	} {
		f, err := Read(strings.NewReader(header(`"Language: `+s+`\n"`)), 0)
		if want == "" {
			if !errors.Is(err, i18n.ErrFileSyntax) {
				t.Errorf("Language %q: %+v, %v", s, f, err)
			}
		} else if err != nil || f.Locale != want {
			t.Errorf("Language %q = %q, %v; want %q", s, f.Locale, err, want)
		}
	}
}

func TestRead_Refuses(t *testing.T) {
	head := header(`"Language: sl\n"`)
	lines := strings.Count(head, "\n")
	for name, tt := range map[string]struct {
		file string
		line int
	}{
		"nothing":                {"", 1},
		"no header":              {"msgid \"a\"\nmsgstr \"b\"\n", 1},
		"a page":                 {"<html>\n<body>\n", 1},
		"another charset":        {header(`"Language: sl\nContent-Type: text/plain; charset=ISO-8859-2\n"`), 1},
		"a bad source language":  {header(`"Language: sl\nX-Source-Language: the English\n"`), 1},
		"bytes that aren't text": {head + "msgid \"\xff\"\nmsgstr \"\"\n", lines + 1},
		"an escaped one":         {head + "msgid \"a\"\nmsgstr \"\\377\"\n", lines + 2},
		"no end of a string":     {head + "msgid \"a\nmsgstr \"\"\n", lines + 1},
		"an end that's escaped":  {head + `msgid "a\"`, lines + 1},
		"an unknown escape":      {head + `msgid "\q"`, lines + 1},
		"an escape too large":    {head + `msgid "\777"`, lines + 1},
		"an empty hex escape":    {head + `msgid "\x"`, lines + 1},
		"no string":              {head + "msgid\n", lines + 1},
		"text after a string":    {head + "msgid \"a\" b\n", lines + 1},
		"an unknown keyword":     {head + "msgfoo \"a\"\n", lines + 1},
		"a string alone":         {head + "# comment\n\"a\"\n", lines + 2},
		"no msgstr":              {head + "msgctxt \"a\"\nmsgid \"b\"\n", lines + 2},
		"no msgid":               {head + "msgctxt \"a\"\nmsgstr \"b\"\n", lines + 2},
		"msgid twice":            {head + "msgid \"a\"\nmsgid \"b\"\n", lines + 2},
		"a context too late":     {head + "msgid \"a\"\nmsgctxt \"b\"\n", lines + 2},
		"a plural too early":     {head + "msgid_plural \"a\"\n", lines + 1},
		"one for a plural":       {head + "msgid \"a\"\nmsgid_plural \"b\"\nmsgstr \"c\"\n", lines + 3},
		"many for one":           {head + "msgid \"a\"\nmsgstr[0] \"c\"\n", lines + 2},
		"out of order":           {head + "msgid \"a\"\nmsgid_plural \"b\"\nmsgstr[1] \"c\"\n", lines + 3},
		"not a number":           {head + "msgid \"a\"\nmsgid_plural \"b\"\nmsgstr[x] \"c\"\n", lines + 3},
		"a huge number":          {head + "msgid \"a\"\nmsgid_plural \"b\"\nmsgstr[4000000000] \"c\"\n", lines + 3},
		"too many forms":         {head + "msgid \"a\"\nmsgid_plural \"b\"\n" + strings.Join([]string{`msgstr[0] ""`, `msgstr[1] ""`, `msgstr[2] ""`, `msgstr[3] ""`, `msgstr[4] ""`, `msgstr[5] ""`, `msgstr[6] ""`}, "\n"), lines + 9},
		"one key twice":          {head + "msgctxt \"k\"\nmsgid \"a\"\nmsgstr \"\"\n\nmsgctxt \"k\"\nmsgid \"b\"\nmsgstr \"\"\n", lines + 6},
		"half a letter":          {head + "msgid \"a\"\nmsgstr \"\\303\"\n\"b\"\n", lines + 2},
		"and more after it":      {head + "msgid \"a\"\nmsgstr \"\"\n\"b\\n\"\n\"\\303\\251\\377\"\n\"c\\n\"\n\n# d\nmsgid \"e\"\nmsgstr \"\"\n", lines + 4},
		"two halves of two":      {head + "msgid \"a\"\nmsgstr \"\\303\"\n\"\\251\\303\"\n\"\\n\"\n", lines + 3},
		"a string after #|":      {head + "#| msgid \"a\"\n\"b\"\nmsgid \"a\"\nmsgstr \"\"\n", lines + 2},
		"a string after #~":      {head + "msgid \"a\"\n#~ x\n\"b\"\nmsgstr \"\"\n", lines + 3},
		"#| after a keyword":     {head + "msgid \"a\"\n#| \"b\"\nmsgstr \"\"\n", lines + 2},
		"an unknown #| keyword":  {head + "#| msgstr \"a\"\n", lines + 1},
	} {
		t.Run(name, func(t *testing.T) {
			f, err := Read(strings.NewReader(tt.file), 0)
			if !errors.Is(err, i18n.ErrFileSyntax) || !strings.Contains(err.Error(), fmt.Sprintf(": line %d: ", tt.line)) {
				t.Errorf("Read = %+v, %v; want an error at line %d", f, err, tt.line)
			}
		})
	}
}

func TestRead_Limit(t *testing.T) {
	file := header(`"Language: sl\n"`)
	if _, err := Read(strings.NewReader(file), int64(len(file))); err != nil {
		t.Errorf("a file of exactly the limit: %v", err)
	}
	if _, err := Read(strings.NewReader(file), math.MaxInt64); err != nil {
		t.Errorf("no limit at all: %v", err)
	}
	_, err := Read(strings.NewReader(file), int64(len(file)-1))
	if !errors.Is(err, i18n.ErrFileSize) {
		t.Fatalf("one byte too many: %v", err)
	}
	if got, want := err.(i18n.Ter).T(t.Context()), fmt.Sprintf("the file is larger than %d bytes", len(file)-1); got != want {
		t.Errorf("people see %q", got)
	}
	endless := &repeat{}
	if _, err = Read(endless, 0); !errors.Is(err, i18n.ErrFileSize) || !strings.Contains(err.Error(), "16 MiB") || endless.n > 17<<20 {
		t.Errorf("a file without an end: %v after %d bytes", err, endless.n)
	}
	broken := errors.New("connection lost")
	if _, err = Read(failing{broken}, 0); !errors.Is(err, broken) {
		t.Errorf("a reader that fails: %v", err)
	}
}

type repeat struct{ n int }

func (r *repeat) Read(p []byte) (int, error) {
	r.n += len(p)
	return copy(p, bytes.Repeat([]byte("#"), len(p))), nil
}

type failing struct{ err error }

func (f failing) Read([]byte) (int, error) { return 0, f.err }

// From the store to a file and back.
func TestExportImport(t *testing.T) {
	tr := i18ntest.New(t, i18n.Locale{Code: "en"})
	if err := tr.CreateLocale(i18n.Locale{Code: "ar"}); err != nil {
		t.Fatal(err)
	}
	export := func() string {
		f, err := tr.Export("ar", i18n.Query{Prefix: "po."})
		if err != nil {
			t.Fatal(err)
		}
		return write(t, f)
	}
	file := export()
	msgfmt(t, file)
	if cs, err := tr.Import("ar", read(t, file)); err != nil || len(cs) != 0 {
		t.Errorf("a file nobody touched: %+v, %v", cs, err)
	}
	f := read(t, file)
	for i := range f.Units {
		u := &f.Units[i]
		if !u.Plural {
			u.Text.Other = testtext.Arabic(u.Source.Other)
			continue
		}
		for _, x := range i18n.FormsOf("ar") {
			text := testtext.Arabic(string(x.Form))
			if !x.Single {
				text = "%d " + text
			}
			u.Text.Set(x.Form, text)
		}
	}
	file = write(t, f)
	msgfmt(t, file)
	cs, err := tr.Import("ar", read(t, file))
	if err != nil || len(cs.Of(i18n.ChangeAdded)) != 5 || len(cs) != 5 {
		t.Fatalf("Import = %+v, %v", cs, err)
	}
	ctx := i18ntest.Context(t, tr, "ar")
	if got, want := i18n.T(ctx, "po.books", 3), "3 "+testtext.Arabic("few"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	file = export()
	msgfmt(t, file)
	if cs, err := tr.Preview("ar", read(t, file)); err != nil || len(cs) != 0 {
		t.Errorf("exported again and untouched: %+v, %v", cs, err)
	}
}

// msgfmt checks a file with gettext's own tool, where there is one.
func msgfmt(t *testing.T, file string) {
	t.Helper()
	tool, err := exec.LookPath("msgfmt")
	if err != nil {
		return
	}
	path := filepath.Join(t.TempDir(), "x.po")
	if err := os.WriteFile(path, []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(tool, "-c", "-o", os.DevNull, path).CombinedOutput(); err != nil {
		t.Errorf("msgfmt -c: %v\n%s\n%s", err, out, file)
	}
}

// FuzzRead: no file makes Read panic, hang or give back what Write can't write
// so that it reads the same.
func FuzzRead(f *testing.F) {
	f.Add(write(f, slovenian))
	f.Add(header(`"Language: ru\nPlural-Forms: nplurals=3; plural=n%10==1 && n%100!=11 ? 0 : 1\n"`) + plurals)
	f.Add("#, fuzzy\n#| msgid \"a\"\n#~ x\nmsgctxt \"\\x41\\101\"\n")
	f.Fuzz(func(t *testing.T, file string) {
		got, err := Read(strings.NewReader(file), 1<<20)
		if err != nil {
			return
		}
		again, err := Read(strings.NewReader(write(t, got)), 0)
		if err != nil {
			t.Fatalf("Write's own file: %v\n%s", err, write(t, got))
		}
		for i := range got.Units { // written only for a translation that needs work
			if !got.Units[i].NeedsWork {
				got.Units[i].Previous = i18n.Forms{}
			}
			if got.Units[i].Previous == (i18n.Forms{}) {
				again.Units[i].Previous = i18n.Forms{}
			}
		}
		if !reflect.DeepEqual(got, again) {
			t.Errorf("%+v\nthen %+v", got, again)
		}
	})
}

func FuzzRule(f *testing.F) {
	for _, s := range []string{"n != 1", "n%10==1 && n%100!=11 ? 0 : 1", "1/(n-n)", "!(!n)", "n?1:2?3:4", "0-1"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		count, rule, err := parseRule("nplurals=2; plural=" + s)
		if err != nil {
			return
		}
		if count != 2 && !strings.Contains(s, "nplurals") {
			t.Errorf("count %d", count)
		}
		for n := range uint64(5) {
			rule(n)
		}
	})
}

// A stale plural text may be from before its key had forms, and a source
// language may have no form for one. Neither leaves a text out.
func TestWrite_SourceWithoutOne(t *testing.T) {
	got := write(t, i18n.Translations{Source: "ja", Locale: "en", Units: []i18n.Unit{{
		Key: "k", Plural: true, NeedsWork: true, Source: i18n.Forms{Other: "%d x"}, Previous: i18n.Forms{Other: "x: %d"}, Text: i18n.Forms{One: "a", Other: "%d b"},
	}}})
	if want := "#, fuzzy\n#| msgid \"x: %d\"\n#| msgid_plural \"x: %d\"\nmsgctxt \"k\"\nmsgid \"%d x\"\nmsgid_plural \"%d x\"\n"; !strings.Contains(got, want) {
		t.Errorf("Write =\n%s\nwant in it\n%s", got, want)
	}
	got = write(t, i18n.Translations{Source: "ru", Locale: "en", Units: []i18n.Unit{{
		Key: "k", Plural: true, NeedsWork: true, Source: i18n.Forms{One: "1", Few: "2", Many: "3"}, Previous: i18n.Forms{Other: "old"}, Text: i18n.Forms{One: "a", Other: "%d b"},
	}}})
	if want := "#| msgid_plural \"old\"\nmsgctxt \"k\"\nmsgid \"1\"\nmsgid_plural \"3\"\n"; !strings.Contains(got, want) {
		t.Errorf("Write =\n%s\nwant in it\n%s", got, want)
	}
}

// An entry with fewer forms than its language needs reads as it is, and the
// import refuses it.
func TestRead_FormsMissing(t *testing.T) {
	file := header(`"Language: ru\nPlural-Forms: nplurals=3; plural=n%10==1 && n%100!=11 ? 0 : n%10>=2 && n%10<=4 && (n%100<12 || n%100>14) ? 1 : 2;\n"`) +
		"msgctxt \"po.books\"\nmsgid \"One book\"\nmsgid_plural \"%d books\"\nmsgstr[0] \"%d a\"\nmsgstr[1] \"%d b\"\n"
	f := read(t, file)
	if want := (i18n.Forms{One: "%d a", Few: "%d b"}); f.Units[0].Text != want {
		t.Errorf("Text = %+v", f.Units[0].Text)
	}
	tr := i18ntest.New(t, i18n.Locale{Code: "en"})
	if err := tr.CreateLocale(i18n.Locale{Code: "ru"}); err != nil {
		t.Fatal(err)
	}
	if cs, err := tr.Import("ru", f); err != nil || len(cs) != 1 || !errors.Is(cs[0].Err, i18n.ErrForms) {
		t.Errorf("Import = %+v, %v", cs, err)
	}
}
