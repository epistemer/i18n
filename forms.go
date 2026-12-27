package i18n

import (
	"context"
	"reflect"
	"slices"
	"strings"

	"github.com/epistemer/i18n/internal/plural"
	"github.com/epistemer/i18n/internal/storepb"
)

// Form names one of the six plural forms that languages have, as CLDR, the
// Unicode data on languages, names them.
type Form string

const (
	FormZero  Form = "zero"
	FormOne   Form = "one"
	FormTwo   Form = "two"
	FormFew   Form = "few"
	FormMany  Form = "many"
	FormOther Form = "other"
)

// allForms is in CLDR's order, so a plural.Form indexes it.
var allForms = [plural.Count]Form{FormZero, FormOne, FormTwo, FormFew, FormMany, FormOther}

// Forms holds the forms of a plural text. A language uses some of them:
// English One and Other, Arabic all six. FormsOf lists a language's.
type Forms struct{ Zero, One, Two, Few, Many, Other string }

// field returns the field for x, or nil when x isn't one of the six.
func (f *Forms) field(x Form) *string {
	switch x {
	case FormZero:
		return &f.Zero
	case FormOne:
		return &f.One
	case FormTwo:
		return &f.Two
	case FormFew:
		return &f.Few
	case FormMany:
		return &f.Many
	case FormOther:
		return &f.Other
	}
	return nil
}

// Get returns the text of the form x, or "" when x isn't one of the six.
func (f Forms) Get(x Form) string {
	if p := f.field(x); p != nil {
		return *p
	}
	return ""
}

// Set changes the text of the form x. It does nothing when x isn't one of
// the six, so a page can pass the names it gets from a form.
func (f *Forms) Set(x Form, text string) {
	if p := f.field(x); p != nil {
		*p = text
	}
}

// main is the form that stands for all of them where one text is needed:
// Other, or the last one there is. No whole number is Other in Polish or
// Russian.
func (f Forms) main() string {
	for _, x := range slices.Backward(allForms[:]) {
		if s := f.Get(x); s != "" {
			return s
		}
	}
	return ""
}

// pick returns the text for the form x. A translation saved before its
// language gained a form lacks it, and shows its main form there.
func (f Forms) pick(x Form) string {
	if s := f.Get(x); s != "" {
		return s
	}
	return f.main()
}

// in returns what f shows in a language: exactly the forms the language uses.
func (f Forms) in(r *plural.Rules) Forms {
	var out Forms
	for _, u := range r.Uses {
		out.Set(allForms[u.Form], f.pick(allForms[u.Form]))
	}
	return out
}

// single gives text to every form a language uses: a text saved while its key
// was a plain one shows for every number.
func single(text string, r *plural.Rules) Forms { return Forms{Other: text}.in(r) }

// contains reports whether any form has the lowercase text in it.
func (f Forms) contains(lower string) bool {
	return slices.ContainsFunc(allForms[:], func(x Form) bool {
		return strings.Contains(strings.ToLower(f.Get(x)), lower)
	})
}

func (f Forms) record() *storepb.Forms {
	return &storepb.Forms{Zero: f.Zero, One: f.One, Two: f.Two, Few: f.Few, Many: f.Many, Other: f.Other}
}

func formsOf(r *storepb.Forms) Forms {
	return Forms{Zero: r.GetZero(), One: r.GetOne(), Two: r.GetTwo(), Few: r.GetFew(), Many: r.GetMany(), Other: r.GetOther()}
}

// FormUse is one plural form of a language, for an editor's field.
type FormUse struct {
	Form     Form
	Examples []int // some of the numbers it's for, such as 3, 4, 5, 103
	Single   bool  // it's for one number only, so its text may leave the count out
}

// FormsOf returns the plural forms the language of a locale code uses for
// whole numbers, in CLDR's order. A language that CLDR doesn't list, or a code
// that isn't valid, has one form, FormOther.
func FormsOf(code string) []FormUse {
	r := rulesOf(code)
	out := make([]FormUse, len(r.Uses))
	for i, u := range r.Uses {
		out[i] = FormUse{Form: allForms[u.Form], Examples: slices.Clone(u.Examples), Single: u.Single}
	}
	return out
}

func rulesOf(code string) *plural.Rules {
	if canon, err := canonical(code); err == nil {
		code = canon
	}
	return plural.For(code)
}

// formNames lists the forms a language uses, for a message.
func formNames(r *plural.Rules) string {
	names := make([]string, len(r.Uses))
	for i, u := range r.Uses {
		names[i] = u.Form.String()
	}
	return strings.Join(names, ", ")
}

// Counted is the handle Plural returns: a translation key whose text depends
// on a count. It isn't a Ter, so it can't reach a component without its
// count: With gives it one.
type Counted struct {
	name string
	e    *entry
}

// Plural declares a translation key whose text depends on a count, with the
// forms the source language uses and optional meta stored once per key.
//
// The count is the text's first argument. A form for one number only may
// leave it out ("One book"); a form that several numbers share must show it.
// Load checks this, and that the forms are those of the source language.
//
// Like Key, call Plural only in package-level variable initializers. After
// the first Load it panics.
func Plural(key string, text Forms, meta ...byte) *Counted {
	return reg.addPlural(key, text, meta)
}

// K returns the key's name.
func (c *Counted) K() string { return c.name }

// T returns the key's text for n in the context's locale, formatted with n
// and then args. The language the text is written in picks the form, and a
// negative n uses the form of its absolute value.
func (c *Counted) T(ctx context.Context, n int, args ...any) string {
	return resolveCtx(ctx, c.name, c.e, append([]any{n}, args...))
}

// With returns a Ter that renders the key with n and args, for a component
// that takes a Ter. The text is looked up when the Ter renders. Arguments
// given to the returned Ter's T are ignored, and the result has no K.
func (c *Counted) With(n int, args ...any) Ter {
	if c == nil {
		return nil
	}
	return &bound{
		t:    Tfunc(func(ctx context.Context, args ...any) string { return c.T(ctx, n, args...) }),
		args: slices.Clone(args),
	}
}

// countOf returns the size of the first argument when it's a whole number.
func countOf(args []any) (uint64, bool) {
	if len(args) == 0 {
		return 0, false
	}
	switch v := reflect.ValueOf(args[0]); v.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if n := v.Int(); n < 0 {
			return -uint64(n), true
		} else {
			return uint64(n), true
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return v.Uint(), true
	}
	return 0, false
}
