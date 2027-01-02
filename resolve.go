package i18n

import (
	"context"
	"reflect"

	"github.com/epistemer/i18n/internal/langtag"
	"github.com/epistemer/i18n/internal/plural"
	"github.com/epistemer/i18n/internal/verbs"
	bolt "go.etcd.io/bbolt"
)

type ctxKey struct{}

type ctxVal struct {
	t         *Translator
	l         Locale
	hasLocale bool
}

// WithContext returns a context carrying t and the locale l. T and every
// key's T read them from it.
func WithContext(ctx context.Context, t *Translator, l Locale) context.Context {
	return context.WithValue(ctx, ctxKey{}, &ctxVal{t: t, l: l, hasLocale: true})
}

// FromContext returns the Translator in ctx, or nil.
func FromContext(ctx context.Context) *Translator {
	if v, ok := ctx.Value(ctxKey{}).(*ctxVal); ok {
		return v.t
	}
	return nil
}

// Code returns the locale in ctx: the one WithContext attached, the default
// locale when only a Translator is there, and Locale{} without one.
func Code(ctx context.Context) Locale {
	v, ok := ctx.Value(ctxKey{}).(*ctxVal)
	if !ok || v.t == nil {
		return Locale{}
	}
	if v.hasLocale {
		return v.l
	}
	return v.t.Default()
}

// T returns the text of the key named key in the context's locale, formatted
// with args when there are any (interface §5.1, §5.2). An argument that
// implements Ter is rendered in the same context first, so a label passed as
// an argument shows in the same locale.
func T(ctx context.Context, key string, args ...any) string {
	return resolveCtx(ctx, key, nil, args)
}

// resolveCtx is T for any handle: e is the registered entry when the caller
// has it, nil when only the name is known.
func resolveCtx(ctx context.Context, name string, e *entry, args []any) string {
	// Labels among the arguments render first, outside any transaction: a
	// nested read transaction in one goroutine can wait behind a writer that
	// waits for the outer one (interface §5.2).
	args = renderArgs(ctx, args)
	v, _ := ctx.Value(ctxKey{}).(*ctxVal)
	if v == nil || v.t == nil {
		if e == nil {
			e = reg.m[name] // read-only once frozen; at init only Key and Plural write
		}
		return codeText(name, e, nil, args).render(args)
	}
	t := v.t
	var out shown
	err := t.db.View(func(tx *bolt.Tx) error {
		code := v.l.Code
		if !v.hasLocale {
			code = t.defaultTx(tx).Code
		}
		out = t.resolveTx(tx, code, name, e, args)
		return nil
	})
	if err != nil {
		t.readFailed(err)
		if e == nil {
			e = t.reg.m[name]
		}
		out = codeText(name, e, t.rules, args)
	}
	// Formatting runs after the transaction too: an argument's String or
	// Error method may call T.
	return out.render(args)
}

// shown is a text a visitor gets, before its arguments are applied.
type shown struct {
	text string
	how  formatting
}

type formatting uint8

const (
	asIs      formatting = iota // a key's own name, or a plural text without a count
	withArgs                    // a plain text: formatted when there are arguments
	withCount                   // a form of a plural text: always formatted
)

func (s shown) render(args []any) string {
	switch s.how {
	case withArgs:
		return format(s.text, args)
	case withCount:
		return formatCounted(s.text, args)
	}
	return s.text
}

// codeText is what a key shows when nobody's text does: its text in the code,
// or its name when the code has none. rules are the source language's.
//
// Without a Translator nothing says which language the code is written in, and
// rules is nil: 1 gets One when there is one, and every other number the main
// form.
func codeText(name string, e *entry, rules *plural.Rules, args []any) shown {
	if e == nil {
		return shown{text: name}
	}
	if !e.plural {
		return shown{text: e.text, how: withArgs}
	}
	n, ok := countOf(args)
	switch {
	case !ok:
		return shown{text: e.text}
	case rules != nil:
		return shown{text: e.forms.pick(allForms[rules.Form(n)]), how: withCount}
	case n == 1:
		return shown{text: e.forms.pick(FormOne), how: withCount}
	}
	return shown{text: e.text, how: withCount}
}

// resolveTx resolves within tx, so T (in a View) and Reset (in its Update)
// share it. See docs/implementation.md, section 4. Overrides that don't fit
// args are skipped; with no args, none is.
func (t *Translator) resolveTx(tx *bolt.Tx, code, name string, e *entry, args []any) shown {
	top := t.top(tx)
	if e == nil {
		e = t.entryTx(top, name)
	}
	if top == nil {
		return codeText(name, e, t.rules, args)
	}
	if e != nil && e.plural {
		n, counted := countOf(args)
		for _, c := range t.chain(code) {
			ov, ok := t.overrideTx(top, c, e)
			if !ok {
				continue
			}
			if !counted {
				return shown{text: ov.main()}
			}
			// The language the text is written in picks the form, and one that
			// doesn't fit takes the others with it: a page never mixes two
			// languages by count (interface §5.4).
			rules := plural.For(c)
			if fitsForms(e.sig, ov, rules) && !t.misnumberedTx(top, c, e, ov) {
				return shown{text: ov.Get(allForms[rules.Form(n)]), how: withCount}
			}
		}
		return codeText(name, e, t.rules, args)
	}

	k := []byte(name)
	var sig verbs.Signature // a key the catalog has never seen has none
	if e != nil {
		sig = e.sig
	}
	for _, c := range t.chain(code) {
		// Read directly, without overrideTx: this is the path of nearly every
		// text on a page.
		v := get(top.Bucket(t.names(c).text), k)
		if v == nil {
			continue
		}
		if ov := string(v); len(args) == 0 || fitsText(sig, ov) && !t.misnumberedTx(top, c, e, Forms{Other: ov}) {
			return shown{text: ov, how: withArgs}
		}
	}
	return codeText(name, e, t.rules, args)
}

// chain returns the locales tried for code, in order: the code, its base
// language, then the source, without repeats.
func (t *Translator) chain(code string) []string {
	out := make([]string, 0, 3)
	out = append(out, code)
	if base := langtag.Base(code); base != "" && base != code {
		out = append(out, base)
	}
	if src := t.source.Code; src != code && (len(out) < 2 || out[1] != src) {
		out = append(out, src)
	}
	return out
}

// renderArgs returns args with every argument that implements Ter replaced by
// its text in ctx (interface §5.2). args itself is never modified; when no
// argument is a Ter, it's returned as is, without allocating.
func renderArgs(ctx context.Context, args []any) []any {
	i := 0
	for ; i < len(args); i++ {
		if _, ok := args[i].(Ter); ok {
			break
		}
	}
	if i == len(args) {
		return args
	}
	out := make([]any, len(args))
	copy(out, args)
	for ; i < len(out); i++ {
		if l, ok := out[i].(Ter); ok {
			out[i] = renderArg(ctx, l)
		}
	}
	return out
}

// renderArg renders one label with no arguments of its own. A nil pointer or
// nil func label whose T panics renders as "<nil>", as fmt prints a nil
// pointer Stringer; any other panic is the label's own and propagates.
func renderArg(ctx context.Context, l Ter) (out string) {
	defer func() {
		if p := recover(); p != nil {
			if isNil(l) {
				out = "<nil>"
				return
			}
			panic(p)
		}
	}()
	return l.T(ctx)
}

func isNil(x any) bool {
	v := reflect.ValueOf(x)
	switch v.Kind() {
	case reflect.Pointer, reflect.Func:
		return v.IsNil()
	}
	return false
}
