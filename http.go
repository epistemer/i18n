package i18n

import (
	"net/http"
	"strings"
	"time"

	"github.com/epistemer/i18n/internal/langtag"
	bolt "go.etcd.io/bbolt"
)

// MiddlewareOption configures Middleware.
type MiddlewareOption func(*middlewareOptions)

type middlewareOptions struct {
	ignoreAcceptLanguage bool
}

// IgnoreAcceptLanguage makes the deployment's default locale beat the
// browser's languages, for example on a dashboard white-labeled in Arabic for
// staff with English browsers. A visitor's chosen locale (the cookie) still
// wins.
func IgnoreAcceptLanguage() MiddlewareOption {
	return func(o *middlewareOptions) { o.ignoreAcceptLanguage = true }
}

// Middleware picks each request's locale and attaches it, with t, to the
// request's context (interface §7). The order: the locale cookie, then the
// Accept-Language header unless ignored, then Default(). A locale that isn't
// offered (SetOffered) counts as missing. It reads the store once per request.
func (t *Translator) Middleware(opts ...MiddlewareOption) func(http.Handler) http.Handler {
	var o middlewareOptions
	for _, opt := range opts {
		opt(&o)
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			l, negotiated := t.requestLocale(r, o)
			if negotiated {
				// The header took part, even if the default won: a cache must
				// not serve this response to a visitor whose header matches.
				w.Header().Add("Vary", "Accept-Language")
			}
			next.ServeHTTP(w, r.WithContext(WithContext(r.Context(), t, l)))
		})
	}
}

// requestLocale resolves a request's locale in one read transaction, and
// reports whether Accept-Language took part in the choice.
func (t *Translator) requestLocale(r *http.Request, o middlewareOptions) (Locale, bool) {
	var l Locale
	negotiated := false
	err := t.db.View(func(tx *bolt.Tx) error {
		if c, err := r.Cookie(t.cookie); err == nil {
			if code, err := canonical(c.Value); err == nil {
				if found, ok := t.offeredTx(tx, code); ok {
					l = found
					return nil
				}
			}
		}
		if !o.ignoreAcceptLanguage {
			negotiated = true
			// HTTP allows the list to span several header lines.
			header := strings.Join(r.Header.Values("Accept-Language"), ",")
			if found, ok := t.acceptTx(tx, header); ok {
				l = found
				return nil
			}
		}
		l = t.defaultTx(tx)
		return nil
	})
	if err != nil {
		t.readFailed(err)
		// The header would have taken part, so caches must still vary on it.
		return t.source, !o.ignoreAcceptLanguage
	}
	return l, negotiated
}

// acceptTx finds the best offered locale for an Accept-Language header:
// each tag in order of preference, first exactly, then by its base language.
func (t *Translator) acceptTx(tx *bolt.Tx, header string) (Locale, bool) {
	for _, tag := range acceptLanguage(header) {
		if l, ok := t.offeredTx(tx, tag); ok {
			return l, true
		}
		if base := langtag.Base(tag); base != "" {
			if l, ok := t.offeredTx(tx, base); ok {
				return l, true
			}
		}
	}
	return Locale{}, false
}

// Cookie returns the cookie that records a visitor's chosen locale: one year,
// Path=/, SameSite=Lax, readable by scripts. Set Domain or Secure on it
// before writing it if the app needs them.
// Errors: ErrUnknownLocale, also for a locale that isn't offered.
func (t *Translator) Cookie(code string) (*http.Cookie, error) {
	var l Locale
	var ok bool
	if canon, err := canonical(code); err == nil {
		_ = t.db.View(func(tx *bolt.Tx) error {
			l, ok = t.offeredTx(tx, canon)
			return nil
		})
	}
	if !ok {
		return nil, unknownLocaleError(code)
	}
	return &http.Cookie{
		Name:     t.cookie,
		Value:    l.Code,
		Path:     "/",
		MaxAge:   365 * 24 * 60 * 60,
		SameSite: http.SameSiteLaxMode,
	}, nil
}

// SetCookie writes Cookie(code) to w.
// Errors: ErrUnknownLocale, also for a locale that isn't offered.
func (t *Translator) SetCookie(w http.ResponseWriter, code string) error {
	c, err := t.Cookie(code)
	if err != nil {
		return err
	}
	http.SetCookie(w, c)
	return nil
}

// ClearCookie removes the visitor's chosen locale, so Accept-Language and the
// default decide again. An app that set Domain or Secure on its cookie must
// clear it with the same attributes: browsers keep a cookie that a clearing
// cookie doesn't match.
func (t *Translator) ClearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     t.cookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,              // Max-Age=0
		Expires:  time.Unix(1, 0), // for clients that ignore Max-Age
		SameSite: http.SameSiteLaxMode,
	})
}
