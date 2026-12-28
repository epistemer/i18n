// Package verbs reads the formatting verbs of a text the way fmt does. The
// translator checks texts with it, and the file formats mark them up.
package verbs

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Signature records how a format string uses its arguments, parsed the way
// fmt parses it. See docs/implementation.md, section 5.
type Signature struct {
	Uses      map[int]map[rune]bool // argument index → the verbs it's used with ('*' for a width or precision)
	Reordered bool                  // an explicit argument index appears
	Broken    bool                  // fmt would print a %! error for it
	certain   bool                  // some directive can't be a plain percent sign; see IsFormat
}

// HasArgs reports whether the format uses any argument.
func (s Signature) HasArgs() bool { return len(s.Uses) > 0 }

// IsFormat reports whether the text is written to be formatted. fmt reads a
// directive in "50% off" (the verb o with a space flag) and in "Save 10%!"
// (an unknown verb), but nobody knows whether T gets arguments when a text is
// saved or listed. So a text is a format there only when at least one of its
// directives can't be a plain percent sign: its verb is one of fmt's, it has no
// space flag, and no '-' without a width. T with arguments doesn't ask this:
// it knows it formats, and checks the whole Signature.
func (s Signature) IsFormat() bool { return s.HasArgs() && s.certain }

func (s *Signature) use(arg int, verb rune) {
	if s.Uses == nil {
		s.Uses = make(map[int]map[rune]bool)
	}
	if s.Uses[arg] == nil {
		s.Uses[arg] = make(map[rune]bool)
	}
	s.Uses[arg][verb] = true
}

// Parse parses format as fmt.Sprintf would, without arguments.
func Parse(format string) Signature {
	return parseFormat(format, nil)
}

// List returns the distinct format directives of format, each spelled
// as written, in order of first appearance and joined by a single space.
func List(format string) string {
	var verbs []string
	for _, p := range Split(format) {
		if p.Args != nil && !slices.Contains(verbs, p.Text) {
			verbs = append(verbs, p.Text)
		}
	}
	return strings.Join(verbs, " ")
}

// Part is a piece of a format: a directive that uses arguments, or the text
// between two of them, a "%%" included.
type Part struct {
	Text string // as written
	Args []int  // the arguments a directive uses, in order; the last is its verb's
	lits []string
}

// Indexed returns a directive with the arguments it uses written out:
// "%[1]d" for "%d".
func (p Part) Indexed() string {
	var b strings.Builder
	for i, lit := range p.lits {
		b.WriteString(lit)
		if i < len(p.Args) {
			b.WriteString("[" + strconv.Itoa(p.Args[i]+1) + "]")
		}
	}
	return b.String()
}

// lit adds text that doesn't use an argument. Without a Part, nothing is kept.
func (p *Part) lit(s string) {
	if p != nil {
		p.lits[len(p.lits)-1] += s
	}
}

// arg adds the use of an argument by a '*' or a verb.
func (p *Part) arg(n int, s string) {
	if p != nil {
		p.Args = append(p.Args, n)
		p.lits = append(p.lits, s)
	}
}

// Split cuts a format into its directives and the texts around them. What fmt
// can't read is text.
func Split(format string) []Part {
	var parts []Part
	end := 0
	text := func(to int) {
		if to > end {
			parts = append(parts, Part{Text: format[end:to]})
		}
	}
	parseFormat(format, func(from, to int, p Part) {
		text(from)
		p.Text = format[from:to]
		parts = append(parts, p)
		end = to
	})
	text(len(format))
	return parts
}

// parseFormat calls visit, when there is one, for each directive that uses an
// argument, with where it stands.
func parseFormat(format string, visit func(from, to int, p Part)) Signature {
	var sig Signature
	argNum := 0
	end := len(format)
	bracket := strings.LastIndexByte(format, ']') // so that no index looks for one in vain
	for i := 0; i < end; {
		if format[i] != '%' {
			i++
			continue
		}
		pct := i
		i++
		if i >= end {
			sig.Broken = true // %!(NOVERB)
			break
		}
		space, minus, width := false, false, false
		for i < end && isFlag(format[i]) {
			space = space || format[i] == ' '
			minus = minus || format[i] == '-'
			i++
		}
		var part *Part
		if visit != nil {
			part = &Part{lits: []string{format[pct:i]}}
		}
		good := true

		// An index, then a '*' width or a numeric width.
		var afterIndex bool
		argNum, i, afterIndex, good = argIndex(&sig, format, i, argNum, bracket, good)
		if i < end && format[i] == '*' {
			sig.use(argNum, '*')
			part.arg(argNum, "*")
			argNum++
			i++
			afterIndex = false
			width = true
		} else {
			start := i
			var ok bool
			if i, ok = digits(format, i); !ok {
				sig.Broken = true // fmt skips the rest of the string: %!(NOVERB)
				break
			}
			width = i > start
			part.lit(format[start:i])
			if afterIndex && width { // "%[3]2d"
				good = false
			}
		}

		// A precision: '.', an index, then '*' or digits.
		if i < end && format[i] == '.' {
			i++
			part.lit(".")
			if afterIndex { // "%[3].2d"
				good = false
			}
			argNum, i, afterIndex, good = argIndex(&sig, format, i, argNum, bracket, good)
			if i < end && format[i] == '*' {
				sig.use(argNum, '*')
				part.arg(argNum, "*")
				argNum++
				i++
				afterIndex = false
			} else {
				start := i
				var ok bool
				if i, ok = digits(format, i); !ok {
					sig.Broken = true
					break
				}
				part.lit(format[start:i])
			}
		}

		if !afterIndex {
			argNum, i, _, good = argIndex(&sig, format, i, argNum, bracket, good)
		}
		if i >= end {
			sig.Broken = true // %!(NOVERB)
			break
		}
		verb, size := utf8.DecodeRuneInString(format[i:])
		i += size
		switch {
		case verb == '%':
			// A literal percent sign; it uses no argument.
		case !good:
			sig.Broken = true // %!v(BADINDEX)
		default:
			sig.use(argNum, verb)
			part.arg(argNum, string(verb))
			argNum++
			if isVerb(verb) && !space && (!minus || width) {
				sig.certain = true
			}
			if visit != nil {
				visit(pct, i, *part)
			}
		}
	}
	return sig
}

// argIndex reads an optional "[n]" at format[i:], as fmt's argNumber does.
// A malformed or zero index makes the verb bad.
func argIndex(sig *Signature, format string, i, argNum, bracket int, good bool) (int, int, bool, bool) {
	if i >= len(format) || format[i] != '[' {
		return argNum, i, false, good
	}
	sig.Reordered = true
	for j := i + 1; j <= bracket; j++ {
		if format[j] == ']' {
			n, ok := atoi(format[i+1 : j])
			if !ok {
				return argNum, j + 1, false, false // "[x]"
			}
			if n < 1 {
				return argNum, j + 1, true, false // "[0]"
			}
			return n - 1, j + 1, true, good
		}
	}
	// No closing bracket: fmt reports a bad index and resumes after '['.
	return argNum, i + 1, false, false
}

// digits skips a run of digits at format[i:], as fmt's parsenum does. A
// number over 1e6 is too large for fmt, which then gives up on the string.
func digits(format string, i int) (int, bool) {
	n := 0
	for i < len(format) && isDigit(format[i]) {
		n = n*10 + int(format[i]-'0')
		if n > 1e6 {
			return i, false
		}
		i++
	}
	return i, true
}

// atoi parses an argument index as fmt does: digits only, at most 1e6.
func atoi(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	n := 0
	for i := 0; i < len(s); i++ {
		if !isDigit(s[i]) {
			return 0, false
		}
		n = n*10 + int(s[i]-'0')
		if n > 1e6 {
			return 0, false
		}
	}
	return n, true
}

func isFlag(b byte) bool {
	switch b {
	case '+', '-', '#', ' ', '0':
		return true
	}
	return false
}

// isVerb reports whether Sprintf has a meaning for the verb. A type's own
// Format method may take others.
func isVerb(r rune) bool { return strings.ContainsRune("vTtbcdoOqxXUeEfFgGsp", r) }

func isDigit(b byte) bool { return b >= '0' && b <= '9' }
