package xliff

import (
	"bytes"
	"cmp"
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
		return p.add(i18n.Unit{
			Key: keyOf(e), Source: i18n.Forms{Other: s.source}, Previous: i18n.Forms{Other: s.previous},
			Text: i18n.Forms{Other: s.target}, NeedsWork: s.needsWork,
		})
	}
	return p.skip(e)
}

func keyOf(e xml.StartElement) string {
	if name := attr(e, "name"); name != "" {
		return name
	}
	return attr(e, "id")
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
	u := i18n.Unit{Key: keyOf(group), Plural: true}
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
	disp   string // how a placeholder is shown to people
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
			s, segment := part{order: len(parts) + 1}, e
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
					s.translated = len(s.target) > 0 && is(segment, "segment")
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
			if is(e, "ignorable") && len(s.target) == 0 {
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
		slices.SortStableFunc(parts, func(a, b part) int { return cmp.Compare(a.order, b.order) })
		for _, s := range parts {
			target = append(target, s.target...)
		}
	}
	format := counted || slices.ContainsFunc(source, func(x piece) bool { return x.isCode && verbs.Parse(x.text).HasArgs() })
	out.source = join(source, format)
	if !format {
		for i, x := range target { // a tool may keep only the id of its own placeholder
			if j := slices.IndexFunc(source, func(y piece) bool { return y.isCode && y.id == x.id }); x.isCode && x.text == "" && j >= 0 {
				target[i].text = source[j].text
			}
		}
		out.target = join(target, false)
	} else {
		var sure bool
		out.target, sure = translation(source, target, counted)
		finished = finished && sure
	}
	out.needsWork = !finished
	return out, nil
}

// inline reads the content of a source or a target, in whatever marks a tool
// put around parts of it.
func (p *reader) inline(into []piece) ([]piece, error) {
	err := p.children(func(e xml.StartElement) error {
		switch {
		case is(e, "ph"):
			x := piece{text: attr(e, "equiv"), disp: attr(e, "disp"), id: attr(e, "id"), isCode: true}
			if x.text == "" {
				x.text = x.disp
			}
			into = append(into, x)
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

// translation puts a target together that goes through fmt. Each verb in it
// gets the argument it stands for in the source, whatever its place: when fmt
// would read the text otherwise, because placeholders moved or one is gone, the
// verbs get explicit indexes. It gives false when a person has to look: what
// the placeholders stand for isn't clear, or one is gone where something like a
// verb was typed.
func translation(source, target []piece, counted bool) (string, bool) {
	codes, sure := placeholders(source)
	target, typo := codes.typed(target, counted)

	var parts []verbs.Part // of the whole target
	for _, x := range target {
		if !x.isCode {
			parts = append(parts, verbs.Part{Text: strings.ReplaceAll(x.text, "%", "%%")})
			continue
		}
		parts = append(parts, codes.meaning(x, counted)...)
	}
	var plain, indexed strings.Builder
	var want [][]int
	for _, p := range parts {
		plain.WriteString(p.Text)
		if p.Args == nil {
			indexed.WriteString(p.Text)
			continue
		}
		indexed.WriteString(p.Indexed())
		want = append(want, p.Args)
	}
	if len(want) == 0 || means(plain.String(), want, codes.args) {
		return plain.String(), sure && !typo
	}
	return indexed.String(), sure && !typo
}

// means reports whether fmt gives the directives of text the arguments in want,
// and has none of all left over to complain about.
func means(text string, want [][]int, all map[int]bool) bool {
	used := map[int]bool{}
	i, reordered := 0, false
	for _, p := range verbs.Split(text) {
		if p.Args == nil {
			continue
		}
		if i == len(want) || !slices.Equal(p.Args, want[i]) {
			return false
		}
		for _, a := range p.Args {
			used[a] = true
		}
		reordered = reordered || strings.Contains(p.Text, "[")
		i++
	}
	if i < len(want) {
		return false
	}
	for a := range all {
		if !used[a] && !reordered {
			return false
		}
	}
	return true
}

// codes is what the placeholders of a source text stand for.
type codes struct {
	order []string                // their ids, as they stand
	parts map[string][]verbs.Part // by id: the verbs, with their arguments, and what's around them
	verbs map[string]bool         // their letters
	args  map[int]bool            // all the arguments
	next  int                     // the argument after the last
}

// placeholders reads the placeholders of a source text. One that isn't a verb
// is a tool's own. It gives false when the verbs in the placeholders aren't
// those of the whole text.
func placeholders(source []piece) (*codes, bool) {
	c := &codes{parts: map[string][]verbs.Part{}, verbs: map[string]bool{}, args: map[int]bool{}}
	whole := slices.DeleteFunc(verbs.Split(join(source, true)), func(p verbs.Part) bool { return p.Args == nil })
	for _, x := range source {
		if !x.isCode {
			continue
		}
		parts := verbs.Split(x.text)
		for i, p := range parts {
			if p.Args == nil {
				continue
			}
			if len(whole) == 0 || whole[0].Text != p.Text {
				return &codes{}, false
			}
			parts[i], whole = whole[0], whole[1:]
			for _, a := range parts[i].Args {
				c.args[a] = true
				c.next = max(c.next, a+1)
			}
			c.verbs[letter(p)] = true
		}
		c.order = append(c.order, x.id)
		c.parts[x.id] = parts
	}
	return c, true
}

// explicit reports whether a directive writes the index of each argument.
func explicit(p verbs.Part) bool { return p.Text == p.Indexed() }

// letter is the verb of a directive.
func letter(p verbs.Part) string {
	_, size := utf8.DecodeLastRuneInString(p.Text)
	return p.Text[len(p.Text)-size:]
}

// typed finds the verbs that someone typed in a target as text, and makes them
// placeholders: left as text, they'd be shown to people. One that the target
// lacks is known by its text, or else by its verb. "100%er" stays text, because
// the source has no %e. typo says that the target lacks a placeholder and that
// something in it may be meant for one.
func (c *codes) typed(target []piece, counted bool) (out []piece, typo bool) {
	missing := map[string][]string{} // by the text of a placeholder, and by its verb: ids
	has := map[string]bool{}
	for _, x := range target {
		if x.isCode {
			has[x.id] = true
		}
	}
	count := 0
	for _, id := range c.order {
		if parts := c.parts[id]; !has[id] && len(parts) == 1 && parts[0].Args != nil {
			missing[parts[0].Text] = append(missing[parts[0].Text], id)
			missing[letter(parts[0])] = append(missing[letter(parts[0])], id)
			count++
		}
	}
	take := func(name string) (string, bool) {
		for len(missing[name]) > 0 {
			id := missing[name][0]
			missing[name] = missing[name][1:]
			if !has[id] {
				has[id] = true
				count--
				return id, true
			}
		}
		return "", false
	}
	for _, x := range target {
		if x.isCode {
			out = append(out, x)
			continue
		}
		start := 0
		for i := 0; i < len(x.text); i++ {
			if x.text[i] != '%' {
				continue
			}
			p, ok := directive(x.text[i:])
			if !ok {
				continue
			}
			code := piece{text: p.Text, isCode: true}
			if code.id, ok = take(p.Text); !ok {
				if !verbs.Parse(p.Text).IsFormat() { // "50% off"
					continue
				}
				if !c.verbs[letter(p)] && !(counted && letter(p) == "d") {
					typo = true
					continue
				}
				if !explicit(p) {
					code.id, _ = take(letter(p))
				}
			}
			out = append(out, piece{text: x.text[start:i]}, code)
			i += len(p.Text) - 1
			start = i + 1
		}
		out = append(out, piece{text: x.text[start:]})
	}
	return out, typo && count > 0
}

// directive reads the one that s, which begins with a percent sign, may begin
// with.
func directive(s string) (verbs.Part, bool) {
	const longest = 40 // more than anyone writes, so that reading a text takes time by its size
	s = s[:min(len(s), longest)]
	if i := strings.IndexByte(s[1:], '%'); i >= 0 {
		s = s[:1+i]
	}
	parts := verbs.Split(s)
	return parts[0], parts[0].Args != nil
}

// meaning reads a placeholder of the target.
func (c *codes) meaning(x piece, counted bool) []verbs.Part {
	inSource, known := c.parts[x.id]
	parts := verbs.Split(x.text)
	if known && !sameShape(parts, inSource) { // a tool that keeps only the ids
		return inSource
	}
	for i := range parts {
		p := &parts[i]
		switch {
		case p.Args == nil:
			continue
		case known:
			p.Args = inSource[i].Args // a width or a precision may be the translator's
			continue
		case explicit(*p):
			continue
		}
		// One that the source hasn't, or has less often. Write says which
		// argument it stands for in what it shows.
		if shown := verbs.Split(x.disp); len(shown) == len(parts) && len(shown[i].Args) == len(p.Args) && explicit(shown[i]) {
			p.Args = shown[i].Args
			continue
		}
		if counted && !c.args[0] && letter(*p) == "d" {
			p.Args = []int{0} // "One book" leaves the count out, and this doesn't
			continue
		}
		// Nothing says which. The argument after the last isn't there, so the
		// check of the translation refuses it.
		for k := range p.Args {
			p.Args[k] = c.next + k
		}
	}
	return parts
}

func sameShape(a, b []verbs.Part) bool {
	return slices.EqualFunc(a, b, func(x, y verbs.Part) bool { return len(x.Args) == len(y.Args) })
}
