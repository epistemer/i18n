package i18n

import (
	"context"
	"slices"
)

// Translatable is the handle Key and DynamicWrap return: a translation key
// that renders its text in a context's locale. It implements TKer, and With
// records arguments for later (interface §3.2).
type Translatable struct {
	name string
	e    *entry // nil for a DynamicWrap handle: the resolver looks the name up when it runs
}

// K returns the key's name.
func (k *Translatable) K() string { return k.name }

// T returns the key's text in the context's locale (interface §5.1),
// formatted with args when there are any. An argument that implements Ter is
// rendered in the same context first (§5.2).
func (k *Translatable) T(ctx context.Context, args ...any) string {
	return resolveCtx(ctx, k.name, k.e, args)
}

// With returns a Ter that renders the key with args, for a component that
// takes a Ter: Success(L10nReviewed.With(n)). The text is looked up and
// formatted when the Ter renders, so an argument that is itself a Ter shows
// in the locale it renders in. Arguments given to the returned Ter's T are
// ignored. The result has no K: it is the key's text with arguments, not the
// key.
func (k *Translatable) With(args ...any) Ter {
	if k == nil {
		return nil
	}
	return &bound{t: k, args: slices.Clone(args)}
}

// With returns a Ter that renders t with args, for any Ter: a label from
// L10n(path), an enum's Label. It hands the recorded args to t's T, so a Ter
// that ignores its arguments still ignores them. Arguments given to the
// returned Ter's T are ignored, and the result has no K. With of nil, or of
// a nil pointer or function held in a Ter, is nil.
func With(t Ter, args ...any) Ter {
	if t == nil || isNil(t) {
		return nil
	}
	return &bound{t: t, args: slices.Clone(args)}
}

// bound is a Ter with its arguments recorded. It's a pointer, so comparing
// two Ters that hold one never panics on the slice.
type bound struct {
	t    Ter
	args []any
}

func (b *bound) T(ctx context.Context, _ ...any) string { return b.t.T(ctx, b.args...) }

// Dynamic returns a Ter that looks key up when it renders, for a key whose
// name is only known at runtime, such as one stored in the app's data. The key
// itself is still registered with Key somewhere.
func Dynamic(key string) Ter {
	return Tfunc(func(ctx context.Context, args ...any) string {
		return resolveCtx(ctx, key, nil, args)
	})
}

// DynamicWrap returns a handle for a key whose name is only known at runtime.
func DynamicWrap(name string) *Translatable {
	return &Translatable{name: name}
}
