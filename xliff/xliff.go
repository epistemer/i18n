// Package xliff writes a locale's texts as an XLIFF 2.0 file and reads them
// back. It's the format translation agencies and their tools exchange.
//
//	f, err := tr.Export("sl", i18n.Query{Match: i18n.Untranslated})
//	err = xliff.Write(w, f)
//
//	f, err := xliff.Read(r, maxBytes)
//	changes, err := tr.Preview("sl", f)
//	changes, err = tr.Import("sl", f)
//
// A text's formatting verbs are placeholders in the file, so a tool can move
// them and doesn't let anyone break them.
package xliff

import (
	"bufio"
	"encoding/xml"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/epistemer/i18n"
	"github.com/epistemer/i18n/internal/langtag"
	"github.com/epistemer/i18n/internal/plural"
	"github.com/epistemer/i18n/internal/verbs"
)

// The names this package gives to what XLIFF has none for.
const (
	namespace        = "urn:oasis:names:tc:xliff:document:2.0"
	typePlural       = "i18n:plural"
	typePrefix       = "i18n:"
	stale            = "i18n:stale"
	categoryExported = "i18n-exported"
	categoryPrevious = "i18n-previous"
)

// forms pairs i18n's names of the forms with the rules'.
var forms = [plural.Count]i18n.Form{i18n.FormZero, i18n.FormOne, i18n.FormTwo, i18n.FormFew, i18n.FormMany, i18n.FormOther}

// sourceText is the source text that a unit for the form x of the target
// language shows. It's the same form's, unless the source language has none, or
// its text leaves the count out and x can't: English One may be "One book", and
// French one is for 0 too. In both cases it's the main form's.
func sourceText(x plural.Use, source *plural.Rules, f i18n.Forms) string {
	text := f.Get(forms[x.Form])
	if _, ok := source.Use(x.Form); ok && text != "" && (x.Single || verbs.Parse(text).Uses[0] != nil) {
		return text
	}
	if text = f.Get(mainForm(source)); text == "" {
		text = f.Other // what a text was before its key had forms
	}
	return text
}

// rules also takes a code that isn't written as Export writes it.
func rules(code string) *plural.Rules {
	if canon, ok := langtag.Canonical(code); ok {
		code = canon
	}
	return plural.For(code)
}

func mainForm(r *plural.Rules) i18n.Form { return forms[r.Uses[len(r.Uses)-1].Form] }

// setSources is the way back: what each unit showed, by the target language's
// form, becomes the source's forms. A text that may stand in for a form is left
// out: the import then doesn't compare that form.
func setSources(to *i18n.Forms, shown map[plural.Form]string, source, target *plural.Rules) {
	last := mainForm(source)
	for i, form := range forms {
		if _, ok := source.Use(plural.Form(i)); (!ok || form == last) && shown[plural.Form(i)] != "" {
			to.Set(last, shown[plural.Form(i)])
		}
	}
	main := to.Get(last)
	for i, form := range forms {
		text := shown[plural.Form(i)]
		from, ok := source.Use(plural.Form(i))
		if !ok || form == last {
			continue
		}
		if use, _ := target.Use(plural.Form(i)); !use.Single && from.Single && (main == "" || text == main) {
			continue
		}
		to.Set(form, text)
	}
}

// Write writes f as an XLIFF 2.0 file.
func Write(w io.Writer, f i18n.Translations) error {
	b := &writer{Writer: bufio.NewWriter(w)}
	b.raw(`<?xml version="1.0" encoding="UTF-8"?>` + "\n<xliff")
	b.attr("xmlns", namespace)
	b.attr("version", "2.0")
	b.attr("srcLang", f.Source)
	if f.Locale != "" {
		b.attr("trgLang", f.Locale)
	}
	b.raw(">\n  <file id=\"i18n\" xml:space=\"preserve\">\n")
	if !f.Exported.IsZero() {
		b.notes("    ", note{categoryExported, f.Exported.UTC().Format(time.RFC3339)})
	}
	source, target := rules(f.Source), rules(f.Locale)
	for i, u := range f.Units {
		id := "u" + strconv.Itoa(i+1)
		var notes []note
		if u.Hidden {
			notes = append(notes, note{text: "Hidden on purpose: this text shows nothing. A translation makes it show again."})
		}
		if !u.Plural {
			s := segment{source: u.Source.Other, target: u.Text.Other, needsWork: u.NeedsWork, format: isFormat(u.Source.Other)}
			if p := u.Previous.Other; p != "" {
				notes = append(notes, note{categoryPrevious, p})
			}
			b.unit("    ", id, u.Key, "", notes, s)
			continue
		}
		b.raw("    <group")
		b.attr("id", "g"+strconv.Itoa(i+1))
		b.attr("name", u.Key)
		b.attr("type", typePlural)
		b.raw(">\n")
		for _, x := range target.Uses {
			form := forms[x.Form]
			s := segment{source: sourceText(x, source, u.Source), target: u.Text.Get(form), needsWork: u.NeedsWork, format: true}
			notes := append(slices.Clone(notes), note{text: "For the numbers " + numbers(x)})
			if u.Previous != (i18n.Forms{}) {
				notes = append(notes, note{categoryPrevious, sourceText(x, source, u.Previous)})
			}
			b.unit("      ", id+"."+string(form), u.Key+"["+string(form)+"]", typePrefix+string(form), notes, s)
		}
		b.raw("    </group>\n")
	}
	b.raw("  </file>\n</xliff>\n")
	return b.Flush()
}

func numbers(x plural.Use) string {
	return strings.Trim(strings.ReplaceAll(fmt.Sprint(x.Examples), " ", ", "), "[]")
}

// isFormat reports whether a plain text's verbs are marked up. One that fmt
// can't read, or that may only have percent signs in it, is plain text.
func isFormat(source string) bool {
	sig := verbs.Parse(source)
	return sig.IsFormat() && !sig.Broken
}

type note struct{ category, text string }

type segment struct {
	source, target string
	needsWork      bool
	format         bool // the text goes through fmt: its verbs are placeholders, and "%%" is a percent sign
}

type writer struct{ *bufio.Writer }

func (b *writer) raw(s string) { b.WriteString(s) }

func (b *writer) attr(name, value string) {
	b.raw(" " + name + `="`)
	xml.EscapeText(b, []byte(value))
	b.raw(`"`)
}

func (b *writer) notes(indent string, notes ...note) {
	if len(notes) == 0 {
		return
	}
	b.raw(indent + "<notes>\n")
	for i, n := range notes {
		b.raw(indent + "  <note")
		b.attr("id", "n"+strconv.Itoa(i+1))
		if n.category != "" {
			b.attr("category", n.category)
		}
		b.raw(">")
		b.escape(n.text, false)
		b.raw("</note>\n")
	}
	b.raw(indent + "</notes>\n")
}

func (b *writer) unit(indent, id, name, kind string, notes []note, s segment) {
	b.raw(indent + "<unit")
	b.attr("id", id)
	b.attr("name", name)
	if kind != "" {
		b.attr("type", kind)
	}
	b.raw(">\n")
	b.notes(indent+"  ", notes...)
	b.raw(indent + "  <segment")
	switch {
	case s.target == "":
	case s.needsWork:
		b.attr("state", "initial")
		b.attr("subState", stale)
	default:
		b.attr("state", "translated")
	}
	b.raw(">\n" + indent + "    <source>")
	codes := b.source(s)
	b.raw("</source>\n")
	if s.target != "" {
		b.raw(indent + "    <target>")
		b.target(s, codes)
		b.raw("</target>\n")
	}
	b.raw(indent + "  </segment>\n" + indent + "</unit>\n")
}

// code is a placeholder: its id, and the arguments and verb it stands for.
type code struct {
	id   string
	what string
	used bool
}

// key says what a directive prints: which arguments, with which verb.
func key(p verbs.Part) string {
	r := []rune(p.Text)
	return fmt.Sprint(p.Args) + string(r[len(r)-1])
}

func (b *writer) source(s segment) []code {
	if !s.format {
		b.escape(s.source, true)
		return nil
	}
	var codes []code
	signs := 0
	parts := verbs.Split(s.source)
	found := looksLikeVerbs(parts, s.source)
	for i, p := range parts {
		if p.Args == nil {
			b.text(p.Text, found[i], &signs)
			continue
		}
		c := code{id: strconv.Itoa(len(codes) + 1), what: key(p)}
		codes = append(codes, c)
		b.placeholder(c.id, p.Text, p.Text)
	}
	return codes
}

// target writes a translation. Each of its placeholders has the id of the one
// in the source that prints the same.
func (b *writer) target(s segment, codes []code) {
	if !s.format {
		b.escape(s.target, true)
		return
	}
	extra, signs := 0, 0
	parts := verbs.Split(s.target)
	found := looksLikeVerbs(parts, s.source)
	for i, p := range parts {
		if p.Args == nil {
			b.text(p.Text, found[i], &signs)
			continue
		}
		k := slices.IndexFunc(codes, func(c code) bool { return !c.used && c.what == key(p) })
		if k < 0 { // one the source doesn't have, or has less often
			extra++
			// No placeholder of the source says which argument it stands for.
			b.placeholder("t"+strconv.Itoa(extra), p.Text, p.Indexed())
			continue
		}
		codes[k].used = true
		disp := p.Text
		if strings.Contains(disp, "[") {
			disp = p.Indexed()
		}
		b.placeholder(codes[k].id, p.Text, disp)
	}
}

// looksLikeVerbs finds what people, and Read, would take for a verb in the texts
// of a format. For each part that is a text it gives, for each percent sign in
// it, how many bytes after the sign belong to it, or -1 for a plain sign.
func looksLikeVerbs(parts []verbs.Part, source string) [][]int {
	var own []string // a "100%sure" is one where the source has "%s"
	for _, p := range verbs.Split(source) {
		if p.Args != nil {
			own = append(own, p.Text, p.Indexed())
		}
	}
	var all strings.Builder
	for _, p := range parts {
		all.WriteString(shown(p))
	}
	text, at, found := all.String(), 0, make([][]int, len(parts))
	for i, p := range parts {
		end := at + len(shown(p))
		for k := at; k < end && p.Args == nil; k++ {
			if text[k] != '%' {
				continue
			}
			n := -1
			if verb, percent := verbLike(text, k); verb == "%%" {
				n = 0
			} else if verb != "" && !percent || slices.Contains(own, verb) {
				n = min(len(verb), end-k) - 1
			}
			found[i] = append(found[i], n)
		}
		at = end
	}
	return found
}

// text writes the text between two verbs. What would look like a verb is a
// placeholder too, written as fmt has it ("%%d"), so that nobody takes it for one.
// A tool may put a placeholder wherever its text stands, so "%" alone won't do.
func (b *writer) text(s string, found []int, signs *int) {
	s = strings.ReplaceAll(s, "%%", "%")
	for _, n := range found {
		before, after, _ := strings.Cut(s, "%")
		b.escape(before, true)
		if n < 0 {
			b.raw("%")
		} else {
			*signs++
			b.placeholder("p"+strconv.Itoa(*signs), "%%"+after[:n], "%%"+after[:n])
			after = after[n:]
		}
		s = after
	}
	b.escape(s, true)
}

func (b *writer) placeholder(id, text, shown string) {
	b.raw("<ph")
	b.attr("id", id)
	b.attr("equiv", text)
	b.attr("disp", shown)
	b.raw("/>")
}

// escape writes text. XML has no way to write most control characters, and
// XLIFF has one for a text (inline), not for a note.
func (b *writer) escape(s string, inline bool) {
	start := 0
	flush := func(to int) { xml.EscapeText(b, []byte(s[start:to])) }
	for i, r := range s {
		if r == '\t' || r == '\n' || r == '\r' || r >= ' ' && r != 0xfffe && r != 0xffff {
			continue
		}
		flush(i)
		start = i + len(string(r))
		if inline {
			fmt.Fprintf(b, `<cp hex="%04X"/>`, r)
		} else {
			b.raw("\ufffd")
		}
	}
	flush(len(s))
}
