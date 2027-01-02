package po

import (
	"bytes"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/epistemer/i18n"
	"github.com/epistemer/i18n/internal/fileerr"
	"github.com/epistemer/i18n/internal/langtag"
	"github.com/epistemer/i18n/internal/plural"
)

// Read reads a PO file, of at most limit bytes; 0 means 16 MiB. The file has
// to be in UTF-8 and to say its language.
//
// A plural translation is matched to the language's forms by the numbers the
// file's Plural-Forms rule gives them, so the order a tool wrote them in
// doesn't matter. An entry without a context has its msgid as the key.
// Obsolete entries (#~) are left out.
// Errors: i18n.ErrFileSize, i18n.ErrFileSyntax, i18n.ErrFilePlurals, and what r
// returns.
func Read(r io.Reader, limit int64) (i18n.Translations, error) {
	raw, err := fileerr.ReadAll(r, limit)
	if err != nil {
		return i18n.Translations{}, err
	}
	entries, err := parse(raw)
	if err != nil {
		return i18n.Translations{}, err
	}
	return translations(entries)
}

// entry is one entry as the file has it.
type entry struct {
	line     int // of its msgid
	ctx      *string
	id       *string
	idPlural *string
	str      *string
	strs     []string // msgstr[0] and so on
	fuzzy    bool
	previous [2]string // msgid and msgid_plural, from #| lines
}

func parse(raw []byte) ([]*entry, error) {
	var out []*entry
	cur := &entry{}
	n := 0
	// What a line with only a string adds to. A text may have a line for each
	// of its words, so they're put together once, at the end.
	var last *string
	var lines strings.Builder
	// The lines whose escapes are parts of letters, and where each begins in the
	// text.
	type start struct{ at, line int }
	var halves []start
	lastPrevious := false
	var bad error
	flush := func() {
		if last == nil {
			return
		}
		if *last = lines.String(); !utf8.ValidString(*last) && bad == nil {
			// The lines themselves are valid, so the first byte that isn't is
			// from an escape, and its letter may have gone on in a later line.
			at, line := firstInvalid(*last), n
			for _, h := range halves {
				if h.at <= at {
					line = h.line
				}
			}
			bad = i18n.FileError(line, "an escape that isn't UTF-8")
		}
		last = nil
		lines.Reset()
		halves = halves[:0]
	}
	done := func() { // the entry is complete when something of the next one comes
		flush()
		if cur.str != nil || cur.strs != nil {
			out = append(out, cur)
			cur = &entry{}
		}
	}
	for text := range bytes.Lines(raw) {
		n++
		if !utf8.Valid(text) {
			return nil, i18n.FileError(n, "not UTF-8")
		}
		line := strings.TrimSpace(string(text))
		if line == "" {
			continue
		}
		previous := false
		if line[0] == '#' {
			switch {
			case strings.HasPrefix(line, "#,"), strings.HasPrefix(line, "#="):
				done()
				for f := range strings.SplitSeq(line[2:], ",") {
					cur.fuzzy = cur.fuzzy || strings.TrimSpace(f) == "fuzzy"
				}
				continue
			case strings.HasPrefix(line, "#|"):
				if !lastPrevious {
					done()
				}
				previous = true
				line = strings.TrimSpace(line[2:])
			case strings.HasPrefix(line, "#~"): // obsolete, and so are the flags above it
				done()
				if cur.id == nil && cur.ctx == nil {
					cur = &entry{}
				}
				continue
			default:
				done()
				continue
			}
		}
		if line == "" {
			continue
		}
		if line[0] != '"' {
			i := strings.IndexAny(line, " \t\"")
			if i < 0 {
				return nil, i18n.FileError(n, "a keyword without a string")
			}
			word := line[:i]
			line = strings.TrimSpace(line[i:])
			var err error
			flush()
			if lastPrevious = previous; previous {
				last, err = cur.previousField(word)
			} else {
				if word == "msgctxt" || word == "msgid" {
					done()
				}
				last, err = cur.field(word, n)
			}
			if err != nil {
				return nil, i18n.FileError(n, err.Error())
			}
		} else if last == nil || previous != lastPrevious {
			return nil, i18n.FileError(n, "a string without a keyword")
		}
		at := lines.Len()
		half, err := unquote(&lines, line)
		if err != nil {
			return nil, i18n.FileError(n, err.Error())
		}
		if half {
			halves = append(halves, start{at, n})
		}
	}
	done()
	if bad != nil {
		return nil, bad
	}
	if cur.id != nil || cur.ctx != nil {
		return nil, i18n.FileError(n, "the last entry has no msgstr")
	}
	return out, nil
}

// field returns where the string of a keyword goes.
func (e *entry) field(word string, line int) (*string, error) {
	fresh := func(p **string, after bool) (*string, error) {
		if *p != nil || !after {
			return nil, fmt.Errorf("%s out of place", word)
		}
		*p = new(string)
		return *p, nil
	}
	switch word {
	case "msgctxt":
		return fresh(&e.ctx, e.id == nil)
	case "msgid":
		e.line = line
		return fresh(&e.id, true)
	case "msgid_plural":
		return fresh(&e.idPlural, e.id != nil && e.str == nil)
	case "msgstr":
		return fresh(&e.str, e.id != nil && e.idPlural == nil)
	}
	if index, ok := strings.CutPrefix(word, "msgstr["); ok && e.idPlural != nil {
		// In order, and no more than a language can have.
		if index == strconv.Itoa(len(e.strs))+"]" && len(e.strs) < plural.Count {
			if e.strs == nil {
				e.strs = make([]string, 0, plural.Count) // never moved: last points into it
			}
			e.strs = append(e.strs, "")
			return &e.strs[len(e.strs)-1], nil
		}
	}
	return nil, fmt.Errorf("%s out of place", word)
}

func (e *entry) previousField(word string) (*string, error) {
	switch word {
	case "msgid":
		return &e.previous[0], nil
	case "msgid_plural":
		return &e.previous[1], nil
	case "msgctxt":
		return new(string), nil
	}
	return nil, fmt.Errorf("#| %s", word)
}

// unquote adds the strings on one line to b, as C puts them together. It says
// whether an escape among them is a part of a letter.
func unquote(b *strings.Builder, s string) (half bool, err error) {
	for s != "" {
		if s[0] != '"' {
			return half, fmt.Errorf("no string where one should be")
		}
		i := 1
		for {
			if i >= len(s) {
				return half, fmt.Errorf("a string that doesn't end")
			}
			c := s[i]
			if c == '"' {
				break
			}
			if c != '\\' {
				b.WriteByte(c)
				i++
				continue
			}
			v, size, ok := escape(s[i+1:])
			if !ok {
				return half, fmt.Errorf("an unknown escape")
			}
			half = half || v >= utf8.RuneSelf
			b.WriteByte(v)
			i += 1 + size
		}
		s = strings.TrimSpace(s[i+1:])
	}
	return half, nil
}

// firstInvalid is where a text stops being UTF-8.
func firstInvalid(s string) int {
	for i, r := range s {
		if r == utf8.RuneError && !strings.HasPrefix(s[i:], string(utf8.RuneError)) {
			return i
		}
	}
	return len(s)
}

// escape reads what follows a backslash.
func escape(s string) (value byte, size int, ok bool) {
	if s == "" {
		return 0, 0, false
	}
	if i := strings.IndexByte(`abfnrtv\"'?`, s[0]); i >= 0 {
		return "\a\b\f\n\r\t\v\\\"'?"[i], 1, true
	}
	if s[0] == 'x' { // as many digits as there are, and the last two count
		i := 1
		for i < len(s) && strings.IndexByte("0123456789abcdefABCDEF", s[i]) >= 0 {
			i++
		}
		v, err := strconv.ParseUint(s[max(1, i-2):i], 16, 8)
		return byte(v), i, err == nil
	}
	i := 0
	for i < len(s) && i < 3 && s[i] >= '0' && s[i] <= '7' {
		i++
	}
	v, err := strconv.ParseUint(s[:i], 8, 8)
	return byte(v), i, err == nil
}

// translations makes the entries of a file into units.
func translations(entries []*entry) (i18n.Translations, error) {
	i := slices.IndexFunc(entries, func(e *entry) bool { return e.ctx == nil && *e.id == "" })
	if i < 0 || entries[i].str == nil {
		return i18n.Translations{}, i18n.FileError(1, "no header")
	}
	head := entries[i]
	entries = slices.Delete(entries, i, i+1)
	fields := map[string]string{}
	for line := range strings.Lines(*head.str) {
		name, value, _ := strings.Cut(line, ":")
		fields[strings.ToLower(strings.TrimSpace(name))] = strings.TrimSpace(value)
	}
	field := func(name string) string { return fields[strings.ToLower(name)] }

	if _, charset, ok := strings.Cut(strings.ToLower(field(fieldType)), "charset="); ok {
		charset, _, _ = strings.Cut(charset, ";")
		switch strings.Trim(charset, ` "`) {
		case "utf-8", "utf8", "us-ascii", "ascii", "charset": // the last is a template's
		default:
			return i18n.Translations{}, i18n.FileError(head.line, "the charset isn't UTF-8")
		}
	}
	var f i18n.Translations
	var ok bool
	if f.Locale, ok = locale(field(fieldLanguage)); !ok {
		return i18n.Translations{}, i18n.FileError(head.line, "no Language in the header, or not a language code")
	}
	source := plural.For("en") // gettext's own idea of a source text: one and many
	if s := field(fieldSource); s != "" {
		if f.Source, ok = locale(s); !ok {
			return i18n.Translations{}, i18n.FileError(head.line, fieldSource+" isn't a language code")
		}
		source = plural.For(f.Source)
	}
	if at, err := time.Parse(time.RFC3339, field(fieldExported)); err == nil {
		f.Exported = at.UTC()
	}

	lang := plural.For(f.Locale)
	var index [plural.Count]int // form → its msgstr
	count, matched := 0, false
	seen := make(map[string]bool, len(entries))
	for _, e := range entries {
		u := i18n.Unit{Plural: e.idPlural != nil}
		if u.Key = *e.id; e.ctx != nil {
			u.Key = *e.ctx
		}
		if seen[u.Key] {
			return i18n.Translations{}, i18n.FileError(e.line, "a second entry for one key")
		}
		seen[u.Key] = true
		if !u.Plural {
			u.Source.Other = *e.id
			u.Previous.Other = e.previous[0]
			u.Text.Other = *e.str
		} else {
			u.Source = sourceForms(source, *e.id, *e.idPlural)
			u.Previous = sourceForms(source, e.previous[0], e.previous[1])
			if slices.ContainsFunc(e.strs, func(s string) bool { return s != "" }) {
				if !matched {
					n, rule, err := parseRule(field(fieldPlurals))
					if err == nil {
						count = n
						index, matched = match(count, rule, lang)
					}
					if !matched {
						return i18n.Translations{}, fileerr.Plurals(f.Locale)
					}
				}
				// More texts than the header counts: it isn't the header they
				// were written with, and nothing says what they're for.
				if slices.ContainsFunc(e.strs[min(count, len(e.strs)):], func(s string) bool { return s != "" }) {
					return i18n.Translations{}, fileerr.Plurals(f.Locale)
				}
				for _, x := range lang.Uses {
					if i := index[x.Form]; i < len(e.strs) {
						u.Text.Set(forms[x.Form], e.strs[i])
					}
				}
			}
		}
		u.NeedsWork = e.fuzzy && u.Text != (i18n.Forms{})
		f.Units = append(f.Units, u)
	}
	return f, nil
}

// sourceForms puts the two source forms a PO file has where they came from.
func sourceForms(source *plural.Rules, one, many string) i18n.Forms {
	var f i18n.Forms
	if _, ok := source.Use(plural.One); ok {
		f.One = one
	}
	f.Set(mainForm(source), many)
	return f
}

// locale reads a language as gettext writes it: ar_EG, sr@latin, and the
// charset that a system's locale name has after a dot.
func locale(s string) (string, bool) {
	s, modifier, _ := strings.Cut(s, "@")
	s, _, _ = strings.Cut(s, ".")
	s = strings.ReplaceAll(s, "_", "-")
	if script := map[string]string{"latin": "Latn", "cyrillic": "Cyrl"}[strings.ToLower(modifier)]; script != "" {
		lang, rest, _ := strings.Cut(s, "-")
		s = strings.TrimSuffix(lang+"-"+script+"-"+rest, "-")
	}
	return langtag.Canonical(s)
}
