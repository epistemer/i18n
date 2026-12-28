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
	"unicode"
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
	format := counted || slices.ContainsFunc(source, func(x piece) bool {
		return x.isCode && (strings.Count(x.text, "%") > most || verbs.Parse(x.text).IsFormat())
	})
	out.source = join(source, format)
	if !format {
		texts := map[string]string{}
		for _, x := range source {
			if x.isCode {
				texts[x.id] = x.text
			}
		}
		for i, x := range target { // a tool may keep only the id of its own placeholder
			if x.isCode && x.text == "" {
				text, there := texts[x.id]
				target[i].text, finished = text, finished && there
				delete(texts, x.id) // an id stands in a target once, so a small file can't make a huge text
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

// merged puts the texts together that only a tool's marks part, so that a verb
// with a mark in it is seen.
func merged(pieces []piece) (out []piece) {
	for len(pieces) > 0 {
		n := slices.IndexFunc(pieces, func(x piece) bool { return x.isCode })
		switch n {
		case 0:
			out, pieces = append(out, pieces[0]), pieces[1:]
			continue
		case -1:
			n = len(pieces)
		}
		out, pieces = append(out, piece{text: join(pieces[:n], false)}), pieces[n:]
	}
	return out
}

// most is how many placeholders, and percent signs in them, a unit may have. No
// text that is written for people has as many, and to take one apart takes a
// hundred times its size.
const most = 10_000

func tooMany(pieces []piece) bool {
	n := 0
	for _, x := range pieces {
		if x.isCode {
			n += 1 + strings.Count(x.text, "%") + strings.Count(x.disp, "%")
		}
	}
	return n > most
}

// translation puts a target together that goes through fmt. Each verb in it
// gets the argument it stands for in the source, whatever its place: when fmt
// would read the text otherwise, because placeholders moved or one is gone, the
// verbs get explicit indexes.
//
// It gives false when a person has to look: when a placeholder or a typed verb
// isn't one of the source's, and when the text, as people will see it, shows
// something like a verb.
func translation(source, target []piece, counted bool) (string, bool) {
	if tooMany(source) || tooMany(target) {
		return join(target, true), false
	}
	source, target = merged(source), merged(target)
	codes, sure := placeholders(source)
	target, certain := codes.typed(target, counted)
	sure = sure && certain

	var plain, indexed, seen strings.Builder
	var want [][]int
	for _, x := range target {
		if !x.isCode {
			text := strings.ReplaceAll(x.text, "%", "%%")
			plain.WriteString(text)
			indexed.WriteString(text)
			seen.WriteString(x.text)
			continue
		}
		parts, certain := codes.meaning(x, counted)
		sure = sure && certain
		for _, p := range parts {
			plain.WriteString(p.Text)
			if isText(p) {
				seen.WriteString("\ufffc")
			} else {
				seen.WriteString(shown(p))
			}
			if p.Args == nil {
				indexed.WriteString(p.Text)
				continue
			}
			indexed.WriteString(p.Indexed())
			want = append(want, p.Args)
		}
	}
	if s := seen.String(); sure {
		for i := range len(s) {
			if s[i] == '%' {
				verb, plain := verbLike(s, i)
				sure = sure && (verb == "" || plain)
			}
		}
	}
	if len(want) == 0 || means(plain.String(), want, codes.args) {
		return plain.String(), sure
	}
	return indexed.String(), sure && means(indexed.String(), want, nil)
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
	order   []string                // their ids, as they stand
	parts   map[string][]verbs.Part // by id: the verbs, with their arguments, and what's around them
	args    map[int]bool            // all the arguments
	next    int                     // the argument after the last
	indexed bool                    // a verb is written with an index
	given   map[string]bool         // the ids that a placeholder without its text was read by
}

// placeholders reads the placeholders of a source text. One that isn't a verb
// is a tool's own. It gives false when the verbs in the placeholders aren't
// those of the whole text.
func placeholders(source []piece) (*codes, bool) {
	c := &codes{parts: map[string][]verbs.Part{}, args: map[int]bool{}, given: map[string]bool{}}
	whole := slices.DeleteFunc(verbs.Split(join(source, true)), func(p verbs.Part) bool { return p.Args == nil })
	sure := true
	for _, x := range source {
		if !x.isCode {
			continue
		}
		parts := verbs.Split(x.text)
		for i, p := range parts {
			if p.Args == nil {
				sure = sure && !halfVerb(p)
				continue
			}
			if len(whole) == 0 || whole[0].Text != p.Text {
				return &codes{}, false
			}
			parts[i], whole = whole[0], whole[1:]
			c.indexed = c.indexed || strings.Contains(p.Text, "[")
			for _, a := range parts[i].Args {
				c.args[a] = true
				c.next = max(c.next, a+1)
			}
		}
		if _, twice := c.parts[x.id]; twice || x.id == "" {
			return &codes{}, false
		}
		c.order = append(c.order, x.id)
		c.parts[x.id] = parts
	}
	if len(whole) > 0 { // one verb in two placeholders
		return &codes{}, false
	}
	return c, sure
}

// isText reports whether a part of a placeholder is written to be shown, as Write
// does with what would look like a verb ("%%d").
func isText(p verbs.Part) bool {
	rest, ok := strings.CutPrefix(p.Text, "%%")
	return ok && p.Args == nil && !strings.Contains(rest, "%")
}

// halfVerb reports whether a text in a placeholder has a percent sign that says
// neither that it's shown nor what it stands for.
func halfVerb(p verbs.Part) bool { return !isText(p) && strings.Contains(p.Text, "%") }

// explicit reports whether a directive writes the index of each argument.
func explicit(p verbs.Part) bool { return p.Text == p.Indexed() }

// typed finds the verbs that someone typed in a target as text, and makes them
// placeholders. It doesn't guess: a verb is one only when it's written as the
// source has it ("%5.2f"), or that with its index ("%5.2[3]f"), and the target
// lacks its placeholder. What it leaves is for translation to judge.
//
// It gives false where a typed verb may stand for more than one argument, and
// where it may be a plain percent sign ("100%sure").
func (c *codes) typed(target []piece, counted bool) (out []piece, certain bool) {
	has, indexes := map[string]bool{}, c.indexed
	lacksCount := counted && !c.args[0] // "One book" leaves it out, and a translation may not
	for _, x := range target {
		if !x.isCode {
			continue
		}
		has[x.id] = true
		indexes = indexes || strings.Contains(x.text, "[")
		if _, known := c.parts[x.id]; !known && isCount(x.text) {
			lacksCount = false
		}
	}
	plain, withIndex := map[string][]string{}, map[string][]string{} // the ids of the missing ones, by what they're written as
	for _, id := range c.order {
		if parts := c.parts[id]; !has[id] && len(parts) == 1 && parts[0].Args != nil {
			withIndex[parts[0].Indexed()] = append(withIndex[parts[0].Indexed()], id)
			plain[parts[0].Text] = append(plain[parts[0].Text], id)
		}
	}
	first := func(from map[string][]string, verb string) (string, bool) {
		for ids := from[verb]; len(ids) > 0; ids = ids[1:] {
			if from[verb] = ids; !has[ids[0]] {
				return ids[0], true
			}
		}
		delete(from, verb)
		return "", false
	}
	certain = true
	plains := map[string]bool{}
	for _, x := range target {
		if x.isCode {
			out = append(out, x)
			continue
		}
		start := 0
		for i := range len(x.text) {
			if x.text[i] != '%' {
				continue
			}
			verb, percent := verbLike(x.text, i)
			code := piece{text: verb, isCode: true}
			var byIndex, byText bool
			if code.id, byIndex = first(withIndex, verb); !byIndex {
				code.id, byText = first(plain, verb)
			}
			count := lacksCount && isCount(verb)
			if !byIndex && !byText && !count {
				continue
			}
			if percent {
				certain = false
				continue
			}
			if byIndex || byText {
				has[code.id] = true
			} else {
				lacksCount = false
			}
			if strings.Contains(verb, "[") {
				indexes = true
			} else {
				plains[verb] = true
			}
			if i > start {
				out = append(out, piece{text: x.text[start:i]})
			}
			out = append(out, code)
			start = i + len(verb)
		}
		out = append(out, piece{text: x.text[start:]})
	}
	for verb := range plains {
		// After a verb with an index, one without means the argument after it to
		// fmt. And of two alike, which one was left out?
		_, another := first(plain, verb)
		certain = certain && !indexes && !another
	}
	return out, certain
}

func isCount(verb string) bool { return verb == "%d" || verb == "%[1]d" }

// shown returns a part of a format as people will see it. In the place of a
// number it has a digit, and in that of any other argument a character that is
// neither a letter nor a digit.
func shown(p verbs.Part) string {
	switch {
	case p.Args == nil:
		return strings.ReplaceAll(p.Text, "%%", "%")
	case strings.HasSuffix(p.Text, "d"), strings.HasSuffix(p.Text, "f"):
		return "0"
	}
	return "\ufffc"
}

// verbLike returns what looks like a verb at s[i:], where a percent sign
// stands, whether fmt can read it or not ("%[2d", or "%1$s" as other languages
// have it). It returns "" where nothing does, and says when it's more likely a
// percent sign:
//
//   - after a number, and before a space: "50% off", "5 % o 6 %"
//   - before a word that a space parts from it: "in % des Preises", "%50 indirim"
//   - between a number and a word: "100%er", "5%-ige"
func verbLike(s string, i int) (verb string, percent bool) {
	const longest = 40 // more than anyone writes, so that reading a text takes time by its size
	begin := i + 1
	if strings.HasPrefix(s[begin:], "%") { // how fmt writes a percent sign
		return "%%", false
	}
	end, index := begin, false
	var next rune
	var size int
	for before := rune(0); ; before = next {
		next, size = utf8.DecodeRuneInString(s[end:])
		if size == 0 || !strings.ContainsRune("+-# 0123456789.*[]$", next) && !unicode.Is(unicode.Cf, next) { // or a mark for the direction
			break
		}
		index = index || next == '[' || next == '$' && unicode.IsDigit(before)
		if end += size; end-i > longest {
			return s[i:end], false
		}
	}
	if !unicode.IsLetter(next) {
		size = 0
	}
	verb, flags := s[i:end+size], s[begin:end]
	switch {
	case index: // nobody writes "%[2]" for people
		return verb, false
	case size == 0:
		return "", false
	}
	before, _ := utf8.DecodeLastRuneInString(s[:i])
	spaced, _ := utf8.DecodeLastRuneInString(strings.TrimRight(s[max(0, i-longest):i], " \u00a0\u202f"))
	after, _ := utf8.DecodeRuneInString(s[end+size:])
	word := unicode.IsLetter(after)
	return verb, unicode.IsDigit(spaced) && flags != "" && strings.Trim(flags, " ") == "" ||
		word && strings.HasSuffix(flags, " ") ||
		word && unicode.IsDigit(before) && (flags == "" || flags == "-")
}

// meaning reads a placeholder of the target. It gives false where a person has
// to look: for one that the source hasn't and that doesn't say what it stands
// for, one that shows another verb than the source's, and one that stands there
// again with nothing but its id, which it does in no valid file: taken for the
// text of the source each time, a small file would make a huge text.
func (c *codes) meaning(x piece, counted bool) ([]verbs.Part, bool) {
	inSource, known := c.parts[x.id]
	if known && !strings.Contains(x.text, "%") && x.text != textOf(inSource) { // a tool that keeps only the ids
		if c.given[x.id] {
			return nil, false
		}
		c.given[x.id] = true
		return inSource, true
	}
	parts, disp := verbs.Split(x.text), verbs.Split(x.disp)
	if known && x.text == textOf(inSource) {
		return inSource, true
	}
	certain := x.text != "" // one that says nothing may be meant for a verb
	for i := range parts {
		p := &parts[i]
		if p.Args == nil {
			certain = certain && !halfVerb(*p)
			continue
		}
		// Write says which argument a placeholder stands for in what it shows.
		says := explicit(*p)
		if len(disp) == len(parts) && len(disp[i].Args) == len(p.Args) && explicit(disp[i]) {
			p.Args, says = disp[i].Args, true
		}
		switch {
		case known && len(parts) == len(inSource) && len(p.Args) == len(inSource[i].Args):
			// A width or a precision may be the translator's.
			certain = certain && last(p.Text) == last(inSource[i].Text) &&
				(slices.Equal(p.Args, inSource[i].Args) || !says && !strings.Contains(p.Text, "["))
			p.Args = inSource[i].Args
		case known: // of another shape: see below
		case says:
		case counted && !c.args[0] && isCount(p.Text):
			p.Args = []int{0} // "One book" leaves the count out, and this doesn't
		default:
			// Nothing says which. The argument after the last isn't there, so
			// the check of the translation refuses it.
			certain = false
			for k := range p.Args {
				p.Args[k] = c.next + k
			}
		}
	}
	same := slices.EqualFunc(parts, inSource, func(x, y verbs.Part) bool { return len(x.Args) == len(y.Args) })
	return parts, certain && (!known || same)
}

func textOf(parts []verbs.Part) string {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.Text)
	}
	return b.String()
}

func last(s string) rune {
	r, _ := utf8.DecodeLastRuneInString(s)
	return r
}
