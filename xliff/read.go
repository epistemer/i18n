package xliff

import (
	"bytes"
	"encoding/xml"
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
	"github.com/epistemer/i18n/internal/verbs"
)

// maxDepth is how deep elements may be nested. A file of this package goes to
// seven, and marks a tool adds inside a text to a few more.
const maxDepth = 32

// Read reads an XLIFF 2.0 or 2.1 file, of at most limit bytes; 0 means 16 MiB.
// The file has to be in UTF-8. One with a DOCTYPE is refused, and nothing in a
// file is ever opened or fetched.
//
// When a translator moved a text's placeholders or left one out, the text gets
// the explicit indexes ("%[2]d") that fmt needs.
// Errors: i18n.ErrFileSize, i18n.ErrFileSyntax, and what r returns.
func Read(r io.Reader, limit int64) (i18n.Translations, error) {
	raw, err := fileerr.ReadAll(r, limit)
	if err != nil {
		return i18n.Translations{}, err
	}
	if !utf8.Valid(raw) {
		return i18n.Translations{}, i18n.FileError(badLine(raw), "not UTF-8")
	}
	p := &reader{dec: xml.NewDecoder(bytes.NewReader(raw)), seen: map[string]bool{}}
	if err := p.document(); err != nil {
		line, _ := p.dec.InputPos()
		return i18n.Translations{}, i18n.FileError(line, err.Error())
	}
	return p.out, nil
}

// badLine is the first line that isn't UTF-8.
func badLine(raw []byte) int {
	n := 1
	for line := range bytes.Lines(raw) {
		if !utf8.Valid(line) {
			break
		}
		n++
	}
	return n
}

type reader struct {
	dec    *xml.Decoder
	depth  int
	out    i18n.Translations
	seen   map[string]bool // keys
	source *plural.Rules
	target *plural.Rules
}

// next returns the next token that means something. An end closes the element
// that children was called for.
func (p *reader) next() (xml.Token, error) {
	for {
		t, err := p.dec.Token()
		if err != nil {
			return nil, err
		}
		switch t := t.(type) {
		case xml.StartElement:
			if p.depth++; p.depth > maxDepth {
				return nil, fmt.Errorf("elements nested more than %d deep", maxDepth)
			}
			return t, nil
		case xml.EndElement:
			p.depth--
			return t, nil
		case xml.CharData:
			return t, nil
		case xml.Directive:
			return nil, fmt.Errorf("a DOCTYPE")
		}
	}
}

// children calls each for every child element, which has to read it to its
// end, and text, when there is one, for the text between them.
func (p *reader) children(each func(xml.StartElement) error, text func(string)) error {
	for {
		t, err := p.next()
		if err != nil {
			return err
		}
		switch t := t.(type) {
		case xml.StartElement:
			if err := each(t); err != nil {
				return err
			}
		case xml.CharData:
			if text != nil {
				text(string(t))
			}
		case xml.EndElement:
			return nil
		}
	}
}

func (p *reader) skip(xml.StartElement) error { return p.children(p.skip, nil) }

// text reads an element's text.
func (p *reader) text() (string, error) {
	var b strings.Builder
	err := p.children(p.skip, func(s string) { b.WriteString(s) })
	return b.String(), err
}

func attr(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Space == "" && a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func is(e xml.StartElement, name string) bool {
	return e.Name.Space == namespace && e.Name.Local == name
}

func (p *reader) document() error {
	for {
		t, err := p.next()
		if err == io.EOF {
			return fmt.Errorf("no xliff element")
		}
		if err != nil {
			return err
		}
		root, ok := t.(xml.StartElement)
		if !ok {
			continue
		}
		if v := attr(root, "version"); !is(root, "xliff") || (v != "2.0" && v != "2.1") {
			return fmt.Errorf("not an XLIFF 2.0 file")
		}
		if p.out.Source, ok = langtag.Canonical(attr(root, "srcLang")); !ok {
			return fmt.Errorf("srcLang isn't a language code")
		}
		if p.out.Locale, ok = langtag.Canonical(attr(root, "trgLang")); !ok {
			return fmt.Errorf("no trgLang, or not a language code")
		}
		p.source, p.target = plural.For(p.out.Source), plural.For(p.out.Locale)
		err = p.children(func(e xml.StartElement) error {
			if is(e, "file") {
				return p.children(p.unitOrGroup, nil)
			}
			return p.skip(e)
		}, nil)
		if err != nil {
			return err
		}
		// What follows has to be well formed too.
		for {
			if _, err := p.next(); err == io.EOF {
				return nil
			} else if err != nil {
				return err
			}
		}
	}
}

// unitOrGroup reads a child of a file or of a group that isn't a plural text.
func (p *reader) unitOrGroup(e xml.StartElement) error {
	switch {
	case is(e, "notes"):
		return p.notes(func(category, text string) {
			if at, err := time.Parse(time.RFC3339, strings.TrimSpace(text)); err == nil && category == categoryExported {
				p.out.Exported = at.UTC()
			}
		})
	case is(e, "group") && attr(e, "type") == typePlural:
		return p.plural(e)
	case is(e, "group"):
		return p.children(p.unitOrGroup, nil)
	case is(e, "unit"):
		s, err := p.unit(false)
		if err != nil {
			return err
		}
		key := attr(e, "name")
		if key == "" {
			key = attr(e, "id")
		}
		return p.add(i18n.Unit{
			Key: key, Source: i18n.Forms{Other: s.source}, Previous: i18n.Forms{Other: s.previous},
			Text: i18n.Forms{Other: s.target}, NeedsWork: s.needsWork,
		})
	}
	return p.skip(e)
}

func (p *reader) add(u i18n.Unit) error {
	if p.seen[u.Key] {
		return fmt.Errorf("a second unit for one key")
	}
	p.seen[u.Key] = true
	u.NeedsWork = u.NeedsWork && u.Text != (i18n.Forms{})
	p.out.Units = append(p.out.Units, u)
	return nil
}

func (p *reader) notes(each func(category, text string)) error {
	return p.children(func(e xml.StartElement) error {
		text, err := p.text()
		if err == nil && is(e, "note") {
			each(attr(e, "category"), text)
		}
		return err
	}, nil)
}

// plural reads a group with a unit for each form of the target language.
func (p *reader) plural(group xml.StartElement) error {
	u := i18n.Unit{Key: attr(group, "name"), Plural: true}
	seen := map[i18n.Form]bool{}
	source, previous := map[plural.Form]string{}, map[plural.Form]string{}
	err := p.children(func(e xml.StartElement) error {
		if !is(e, "unit") {
			return p.skip(e)
		}
		form := i18n.Form(strings.TrimPrefix(attr(e, "type"), typePrefix))
		i := slices.Index(forms[:], form)
		if i < 0 || seen[form] {
			return fmt.Errorf("a unit in a plural group without a form of its own")
		}
		seen[form] = true
		s, err := p.unit(true)
		if err != nil {
			return err
		}
		source[plural.Form(i)], previous[plural.Form(i)] = s.source, s.previous
		u.Text.Set(form, s.target)
		u.NeedsWork = u.NeedsWork || s.needsWork
		return nil
	}, nil)
	if err != nil {
		return err
	}
	setSources(&u.Source, source, p.source, p.target)
	setSources(&u.Previous, previous, p.source, p.target)
	return p.add(u)
}

// unitText is what a unit says, put together from its segments: a tool may
// have cut the text into several.
type unitText struct {
	source, target, previous string
	needsWork                bool
}

// piece is a text on its way in: a placeholder has its id.
type piece struct {
	text   string
	id     string
	isCode bool
}

type part struct { // a segment, or what's between two
	source, target []piece
	translated     bool
	order          int
}

func (p *reader) unit(counted bool) (unitText, error) {
	var out unitText
	var parts []part
	finished := true
	err := p.children(func(e xml.StartElement) error {
		switch {
		case is(e, "notes"):
			return p.notes(func(category, text string) {
				if category == categoryPrevious {
					out.previous = text
				}
			})
		case is(e, "segment"), is(e, "ignorable"):
			s := part{order: len(parts) + 1}
			err := p.children(func(e xml.StartElement) error {
				var err error
				switch {
				case is(e, "source"):
					s.source, err = p.inline(nil)
				case is(e, "target"):
					if n, err := strconv.Atoi(attr(e, "order")); err == nil {
						s.order = n
					}
					s.target, err = p.inline(nil)
					s.translated = len(s.target) > 0
				default:
					err = p.skip(e)
				}
				return err
			}, nil)
			// No state counts as finished: some tools fill in a translation and
			// leave it out.
			if s.translated && attr(e, "state") == "initial" {
				finished = false
			}
			if is(e, "ignorable") && !s.translated {
				s.target = s.source
			} else if is(e, "segment") && !s.translated {
				finished = false // a part of the text isn't translated yet
			}
			parts = append(parts, s)
			return err
		}
		return p.skip(e)
	}, nil)
	if err != nil {
		return out, err
	}

	var source, target []piece
	for _, s := range parts {
		source = append(source, s.source...)
	}
	if slices.ContainsFunc(parts, func(s part) bool { return s.translated }) {
		slices.SortStableFunc(parts, func(a, b part) int { return a.order - b.order })
		for _, s := range parts {
			target = append(target, s.target...)
		}
	}
	format := counted || slices.ContainsFunc(source, func(x piece) bool { return x.isCode })
	out.source = join(source, format)
	out.target = translation(source, target, format)
	out.needsWork = !finished
	return out, nil
}

// inline reads the content of a source or a target, in whatever marks a tool
// put around parts of it.
func (p *reader) inline(into []piece) ([]piece, error) {
	err := p.children(func(e xml.StartElement) error {
		switch {
		case is(e, "ph"):
			text := attr(e, "equiv")
			if text == "" {
				text = attr(e, "disp")
			}
			into = append(into, piece{text: text, id: attr(e, "id"), isCode: true})
			return p.skip(e)
		case is(e, "cp"):
			n, err := strconv.ParseUint(attr(e, "hex"), 16, 32)
			if err != nil || !utf8.ValidRune(rune(n)) || n > utf8.MaxRune {
				return fmt.Errorf("a cp that isn't a character")
			}
			into = append(into, piece{text: string(rune(n))})
			return p.skip(e)
		case is(e, "pc"), is(e, "mrk"):
			var err error
			into, err = p.inline(into)
			return err
		}
		return p.skip(e)
	}, func(s string) { into = append(into, piece{text: s}) })
	return into, err
}

// join puts a text together. In one that goes through fmt, a percent sign that
// isn't a placeholder is written "%%".
func join(pieces []piece, format bool) string {
	var b strings.Builder
	for _, x := range pieces {
		if format && !x.isCode {
			x.text = strings.ReplaceAll(x.text, "%", "%%")
		}
		b.WriteString(x.text)
	}
	return b.String()
}

// translation puts a target together. Its placeholders mean the arguments that
// those with their ids have in the source; when fmt would read the text
// otherwise, because they moved or one is gone, they get explicit indexes.
func translation(source, target []piece, format bool) string {
	// What each placeholder of the source stands for.
	codes := map[string]verbs.Part{}
	all := map[int]bool{}
	inSource := verbs.Split(join(source, format))
	inSource = slices.DeleteFunc(inSource, func(x verbs.Part) bool { return x.Args == nil })
	i := 0
	for _, x := range source {
		if !x.isCode {
			continue
		}
		if i == len(inSource) || inSource[i].Text != x.text { // a tool's own placeholder, for something else
			clear(codes)
			clear(all)
			break
		}
		codes[x.id] = inSource[i]
		for _, a := range inSource[i].Args {
			all[a] = true
		}
		i++
	}

	target = slices.Clone(target)
	for _, x := range source {
		if _, ok := codes[x.id]; ok && x.isCode {
			target = typed(target, x)
		}
	}
	want := make([]*verbs.Part, 0, len(target))
	for i, x := range target {
		if !x.isCode {
			continue
		}
		c, ok := codes[x.id]
		if !ok {
			want = append(want, nil)
			continue
		}
		if x.text == "" {
			target[i].text = c.Text
		}
		want = append(want, &c)
	}
	text := join(target, format)
	if len(want) == 0 || means(text, want, all) {
		return text
	}
	i = 0
	for j, x := range target {
		if x.isCode {
			if want[i] != nil {
				target[j].text = want[i].Indexed()
			}
			i++
		}
	}
	return join(target, format)
}

// typed finds a placeholder that the target doesn't have but that someone typed
// there as text, and makes it one. Left as text, it would be shown to people.
func typed(target []piece, code piece) []piece {
	if slices.ContainsFunc(target, func(x piece) bool { return x.isCode && x.id == code.id }) {
		return target
	}
	for i, x := range target {
		if before, after, ok := strings.Cut(x.text, code.text); ok && !x.isCode {
			return slices.Replace(target, i, i+1, piece{text: before}, code, piece{text: after})
		}
	}
	return target
}

// means reports whether fmt gives each directive of text the arguments its
// placeholder stands for, and has no argument left over to complain about.
func means(text string, want []*verbs.Part, all map[int]bool) bool {
	got := verbs.Split(text)
	got = slices.DeleteFunc(got, func(x verbs.Part) bool { return x.Args == nil })
	if len(got) != len(want) {
		return false
	}
	used := map[int]bool{}
	for i, x := range got {
		if want[i] != nil && !slices.Equal(x.Args, want[i].Args) {
			return false
		}
		for _, a := range x.Args {
			used[a] = true
		}
	}
	if verbs.Parse(text).Reordered {
		return true
	}
	for a := range all {
		if !used[a] {
			return false
		}
	}
	return true
}
