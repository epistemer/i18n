// Package plural knows which plural form each language uses for a whole
// number: Unicode's rules (CLDR), generated into table.go. See
// docs/adr/0004-plurals-and-files.md.
package plural

import (
	"maps"
	"slices"
	"strings"
)

//go:generate go run ./gen

// Form is one of CLDR's six plural categories, in CLDR's order.
type Form uint8

const (
	Zero Form = iota
	One
	Two
	Few
	Many
	Other
	Count int = iota // how many categories there are
)

var names = [Count]string{"zero", "one", "two", "few", "many", "other"}

// String returns the category's CLDR name.
func (f Form) String() string { return names[f] }

// Use is one form of a language.
type Use struct {
	Form     Form
	Examples []int // the first numbers it's for, and one from 100 on
	Single   bool  // for one whole number only
}

// Rules are a language's rules for whole numbers.
type Rules struct {
	Uses []Use // the forms whole numbers use, in CLDR's order; never empty
	// Gettext is the same rule as a PO file's Plural-Forms header has it: a C
	// expression of n that gives an index into Uses.
	Gettext string
	pick    func(n uint64) Form
}

// Form returns the form for n.
func (r *Rules) Form(n uint64) Form { return r.pick(n) }

// Use returns how the language uses f, and false when it doesn't.
func (r *Rules) Use(f Form) (Use, bool) {
	for _, u := range r.Uses {
		if u.Form == f {
			return u, true
		}
	}
	return Use{}, false
}

// For returns the rules of a canonical locale code: its own, or those of the
// closest language it's a variant of ("pt" for "pt-BR"). A language that CLDR
// doesn't list has one form, Other.
func For(code string) *Rules {
	for c := code; c != ""; {
		if r, ok := languages[c]; ok {
			return r
		}
		i := strings.LastIndexByte(c, '-')
		if i < 0 {
			break
		}
		c = c[:i]
	}
	return languages["und"]
}

// Codes returns the locale codes CLDR has rules for, sorted.
func Codes() []string { return slices.Sorted(maps.Keys(languages)) }
