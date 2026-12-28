package i18n

import (
	"context"
	"errors"
	"sort"

	"github.com/epistemer/i18n/internal/langtag"
	bolt "go.etcd.io/bbolt"
	berrors "go.etcd.io/bbolt/errors"
)

// Locales returns every locale, sorted by code, whether or not visitors are
// given it: Offered lists those. The source locale is always included, with
// its stored record when there is one.
func (t *Translator) Locales() []Locale {
	var out []Locale
	err := t.db.View(func(tx *bolt.Tx) error {
		var err error
		out, err = t.localesTx(tx)
		return err
	})
	if err != nil {
		return []Locale{t.source}
	}
	return out
}

func (t *Translator) localesTx(tx *bolt.Tx) ([]Locale, error) {
	var out []Locale
	var sourceFound bool
	if locales := sub(t.top(tx), bktLocales); locales != nil {
		err := locales.ForEach(func(k, _ []byte) error {
			code := string(k)
			if l, ok := t.localeTx(tx, code); ok {
				out = append(out, l)
				if code == t.source.Code {
					sourceFound = true
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	if !sourceFound {
		idx := sort.Search(len(out), func(i int) bool {
			return out[i].Code >= t.source.Code
		})
		out = append(out, Locale{})
		copy(out[idx+1:], out[idx:])
		out[idx] = t.source
	}
	return out, nil
}

// Offered returns the locales visitors are given, the default first and the
// rest sorted by code. A language picker lists these.
func (t *Translator) Offered() []Locale {
	var out []Locale
	err := t.db.View(func(tx *bolt.Tx) error {
		all, err := t.localesTx(tx)
		if err != nil {
			return err
		}
		def := t.defaultTx(tx)
		marks := sub(t.top(tx), bktUnoffered)
		out = append(out, def)
		for _, l := range all {
			if l.Code != def.Code && get(marks, []byte(l.Code)) == nil {
				out = append(out, l)
			}
		}
		return nil
	})
	if err != nil {
		return []Locale{t.source}
	}
	return out
}

// SetOffered says whether visitors are given a locale. A new locale is
// offered. One that isn't keeps its texts and can be edited, and Middleware,
// Match, ParseAcceptLanguage and Cookie treat it as missing. Its texts still
// show in a context that names it, and to a regional locale that falls back
// to it.
//
// The default locale is always offered, also when the configuration makes a
// locale that isn't offered the default. Its mark stays, and counts again
// once another locale is the default.
// Errors: ErrUnknownLocale, and ErrDefaultLocale for the default.
func (t *Translator) SetOffered(code string, on bool) error {
	canon, err := canonical(code)
	if err != nil {
		return unknownLocaleError(code)
	}
	return t.db.Update(func(tx *bolt.Tx) error {
		if _, ok := t.localeTx(tx, canon); !ok {
			return unknownLocaleError(canon)
		}
		top := t.top(tx)
		if on {
			return clearUnoffered(top, canon)
		}
		if canon == t.defaultTx(tx).Code {
			return defaultLocaleError(canon)
		}
		marks, err := top.CreateBucketIfNotExists(bktUnoffered)
		if err != nil {
			return err
		}
		return marks.Put([]byte(canon), unofferedMark)
	})
}

// Locale returns the locale with this code, if it exists. An invalid code
// reports false.
func (t *Translator) Locale(code string) (Locale, bool) {
	canon, err := canonical(code)
	if err != nil {
		return Locale{}, false
	}
	var l Locale
	var ok bool
	_ = t.db.View(func(tx *bolt.Tx) error {
		l, ok = t.localeTx(tx, canon)
		return nil
	})
	return l, ok
}

// CreateLocale adds a locale. A new locale starts empty: every key shows
// through the resolution order until someone translates it. Visitors are
// given it at once; SetOffered holds it back while it's being translated.
// Errors: ErrInvalidCode, ErrLocaleExists.
func (t *Translator) CreateLocale(l Locale) error {
	canon, err := canonical(l.Code)
	if err != nil {
		return err
	}
	l.Code = canon
	return t.db.Update(func(tx *bolt.Tx) error {
		top, err := tx.CreateBucketIfNotExists(t.bucket)
		if err != nil {
			return err
		}
		if sub(top, t.names(canon).text) != nil {
			return localeExistsError(canon)
		}
		// A release that doesn't know the mark, or the plural texts, leaves
		// them behind when it deletes a locale.
		if err := clearUnoffered(top, canon); err != nil {
			return err
		}
		if err := t.clearPlurals(top, canon); err != nil {
			return err
		}
		return t.putLocale(top, l)
	})
}

// UpdateLocale changes a locale's native name, flag code and direction.
// Errors: ErrInvalidCode, ErrUnknownLocale.
func (t *Translator) UpdateLocale(l Locale) error {
	canon, err := canonical(l.Code)
	if err != nil {
		return err
	}
	l.Code = canon
	return t.db.Update(func(tx *bolt.Tx) error {
		top := t.top(tx)
		if sub(top, t.names(canon).text) == nil {
			return unknownLocaleError(canon)
		}
		return t.putLocale(top, l)
	})
}

// DeleteLocale removes a locale with all its overrides: its record, its
// t:<code>, p:<code> and b:<code> buckets, and its mark when it isn't offered.
// Errors: ErrInvalidCode, ErrSourceLocale, ErrUnknownLocale.
func (t *Translator) DeleteLocale(code string) error {
	canon, err := canonical(code)
	if err != nil {
		return err
	}
	if canon == t.source.Code {
		return sourceLocaleError(canon)
	}
	return t.db.Update(func(tx *bolt.Tx) error {
		top := t.top(tx)
		if top == nil {
			return unknownLocaleError(canon)
		}
		n := t.names(canon)
		if top.Bucket(n.text) == nil {
			return unknownLocaleError(canon)
		}
		if locales := sub(top, bktLocales); locales != nil {
			if err := locales.Delete([]byte(canon)); err != nil {
				return err
			}
		}
		if err := clearUnoffered(top, canon); err != nil {
			return err
		}
		if err := top.DeleteBucket(n.text); err != nil {
			return err
		}
		if err := t.clearPlurals(top, canon); err != nil {
			return err
		}
		if err := top.DeleteBucket(n.base); err != nil && !errors.Is(err, berrors.ErrBucketNotFound) {
			return err
		}
		return nil
	})
}

// Match returns the closest offered locale for code: the code itself, then
// its base language, then Default(). For codes stored outside a request,
// such as the language a user registered with.
func (t *Translator) Match(code string) Locale {
	var out Locale
	err := t.db.View(func(tx *bolt.Tx) error {
		canon, err := canonical(code)
		if err != nil {
			out = t.defaultTx(tx)
			return nil
		}
		if l, ok := t.offeredTx(tx, canon); ok {
			out = l
			return nil
		}
		if base := langtag.Base(canon); base != "" {
			if l, ok := t.offeredTx(tx, base); ok {
				out = l
				return nil
			}
		}
		out = t.defaultTx(tx)
		return nil
	})
	if err != nil {
		return t.Default()
	}
	return out
}

// ParseAcceptLanguage returns the best offered locale for an
// Accept-Language header value: each tag in order of preference, first
// exactly, then by its base language; Default() when nothing matches.
func (t *Translator) ParseAcceptLanguage(header string) Locale {
	var out Locale
	err := t.db.View(func(tx *bolt.Tx) error {
		if l, ok := t.acceptTx(tx, header); ok {
			out = l
		} else {
			out = t.defaultTx(tx)
		}
		return nil
	})
	if err != nil {
		return t.Default()
	}
	return out
}

// Codes returns every locale, sorted by code, from the Translator in ctx;
// nil without one. Like Locales, it includes those visitors aren't given: a
// language picker lists FromContext(ctx).Offered().
func Codes(ctx context.Context) []Locale {
	t := FromContext(ctx)
	if t == nil {
		return nil
	}
	return t.Locales()
}
