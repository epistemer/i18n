// Package po writes a locale's texts as a gettext PO file and reads them back.
// Translators edit one in Poedit, Weblate or any other tool for gettext.
//
//	f, err := tr.Export("sl", i18n.Query{Match: i18n.Untranslated})
//	err = po.Write(w, f)
//
//	f, err := po.Read(r, maxBytes)
//	changes, err := tr.Preview("sl", f)
//	changes, err = tr.Import("sl", f)
//
// The key is the entry's context (msgctxt), and the text of the source locale
// its msgid. A translation that needs work is marked fuzzy.
package po

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/epistemer/i18n"
	"github.com/epistemer/i18n/internal/plural"
	"github.com/epistemer/i18n/internal/verbs"
)

// The header fields this package reads.
const (
	fieldLanguage = "Language"
	fieldSource   = "X-Source-Language" // as Poedit names it
	fieldPlurals  = "Plural-Forms"
	fieldType     = "Content-Type"
	fieldExported = "X-I18n-Exported"
)

// forms pairs i18n's names of the forms with the rules'.
var forms = [plural.Count]i18n.Form{i18n.FormZero, i18n.FormOne, i18n.FormTwo, i18n.FormFew, i18n.FormMany, i18n.FormOther}

// Write writes f as a PO file.
func Write(w io.Writer, f i18n.Translations) error {
	b := bufio.NewWriter(w)
	rules := plural.For(f.Locale)
	fields := [][2]string{
		{fieldLanguage, f.Locale},
		{"MIME-Version", "1.0"},
		{fieldType, "text/plain; charset=UTF-8"},
		{"Content-Transfer-Encoding", "8bit"},
		{fieldPlurals, fmt.Sprintf("nplurals=%d; plural=(%s);", len(rules.Uses), rules.Gettext)},
	}
	if f.Source != "" {
		fields = append(fields, [2]string{fieldSource, f.Source})
	}
	if !f.Exported.IsZero() {
		fields = append(fields, [2]string{fieldExported, f.Exported.UTC().Format(time.RFC3339)})
	}
	var header strings.Builder
	for _, x := range fields {
		header.WriteString(x[0] + ": " + x[1] + "\n")
	}
	keyword(b, "", "msgid", "")
	keyword(b, "", "msgstr", header.String())

	source := plural.For(f.Source)
	for _, u := range f.Units {
		b.WriteByte('\n')
		if u.Hidden {
			b.WriteString("#. Hidden on purpose: this text shows nothing. A translation makes it show again.\n")
		}
		if u.Plural {
			b.WriteString("#. Forms: " + examples(rules) + "\n")
		}
		fuzzy := u.NeedsWork && u.Text != (i18n.Forms{})
		var flags string
		if fuzzy {
			flags += ", fuzzy"
		}
		if goFormat(u) {
			flags += ", go-format"
		}
		if flags != "" {
			b.WriteString("#" + flags + "\n")
		}
		if fuzzy && u.Previous != (i18n.Forms{}) {
			texts(b, "#| ", u.Plural, u.Previous, source)
		}
		keyword(b, "", "msgctxt", u.Key)
		texts(b, "", u.Plural, u.Source, source)
		if !u.Plural {
			keyword(b, "", "msgstr", u.Text.Other)
			continue
		}
		for i, x := range rules.Uses {
			keyword(b, "", "msgstr["+strconv.Itoa(i)+"]", u.Text.Get(forms[x.Form]))
		}
	}
	return b.Flush()
}

// examples lists the numbers each form is for, in the order of msgstr[0] and
// so on.
func examples(rules *plural.Rules) string {
	list := make([]string, len(rules.Uses))
	for i, u := range rules.Uses {
		list[i] = strings.Trim(strings.ReplaceAll(fmt.Sprint(u.Examples), " ", ", "), "[]")
	}
	return strings.Join(list, " | ")
}

// texts writes a source text. A PO file has room for two forms of it.
func texts(b *bufio.Writer, prefix string, isPlural bool, f i18n.Forms, source *plural.Rules) {
	if !isPlural {
		keyword(b, prefix, "msgid", f.Other)
		return
	}
	many := f.Get(mainForm(source))
	if many == "" { // a text from before the key had forms
		many = f.Other
	}
	one := f.One
	if one == "" {
		one = many
	}
	keyword(b, prefix, "msgid", one)
	keyword(b, prefix, "msgid_plural", many)
}

// mainForm is the one that stands for the others: the last the language has.
func mainForm(rules *plural.Rules) i18n.Form { return forms[rules.Uses[len(rules.Uses)-1].Form] }

// goFormat reports whether an entry gets the flag go-format, with which
// msgfmt -c compares the verbs. It would refuse a plural form without the
// count, and a translation that leaves an argument out on purpose.
func goFormat(u i18n.Unit) bool {
	source := verbs.Parse(u.Source.Other)
	if u.Plural || !source.IsFormat() || source.Broken {
		return false
	}
	return u.Text.Other == "" || len(verbs.Parse(u.Text.Other).Uses) == len(source.Uses)
}

// keyword writes a keyword with its string. One with several lines gets a line
// for each, as gettext's own tools write it.
func keyword(b *bufio.Writer, prefix, name, s string) {
	b.WriteString(prefix + name + " ")
	if i := strings.IndexByte(s, '\n'); i >= 0 && i < len(s)-1 {
		b.WriteString("\"\"\n" + prefix)
		for i >= 0 && i < len(s)-1 {
			quote(b, s[:i+1])
			b.WriteString("\n" + prefix)
			s = s[i+1:]
			i = strings.IndexByte(s, '\n')
		}
	}
	quote(b, s)
	b.WriteByte('\n')
}

var escapes = map[rune]string{'\\': `\\`, '"': `\"`, '\n': `\n`, '\t': `\t`, '\r': `\r`, '\a': `\a`, '\b': `\b`, '\f': `\f`, '\v': `\v`}

func quote(b *bufio.Writer, s string) {
	b.WriteByte('"')
	for _, r := range s { // a byte that isn't UTF-8 becomes U+FFFD
		if e, ok := escapes[r]; ok {
			b.WriteString(e)
		} else if r < ' ' || r == 0x7f {
			fmt.Fprintf(b, `\%03o`, r)
		} else {
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
}
