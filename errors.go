package i18n

import (
	"context"
	"errors"
	"fmt"

	"github.com/epistemer/i18n/internal/plural"
	"github.com/epistemer/i18n/internal/verbs"
)

// Sentinel errors wrapped by the Translator's returned errors. Compare with
// errors.Is.
//
// Every error the Translator returns that wraps one of these is public: it
// implements TKer and Kind() string (for github.com/epistemer/errors), while
// keeping the same Error() string and Unwrap() target. i18n never returns
// the other variables bare; they are not public.
//
// ErrUnknownLocale is public itself (amendment I2, neozp D13): an app that
// finds a locale missing, as Translator.Locale reports with its bool, returns
// the variable and people see "that language isn't available" in their own
// language, with kind not_found. It has a key of its own, with no argument,
// since there's no code to name.
var (
	ErrInvalidCode         = errors.New("i18n: invalid locale code")
	ErrUnknownLocale error = &publicSentinel{msg: "i18n: unknown locale", key: keyErrNoLocale}
	ErrLocaleExists        = errors.New("i18n: locale already exists")
	ErrSourceLocale        = errors.New("i18n: the source locale can't be deleted")
	ErrDefaultLocale       = errors.New("i18n: the default locale is always offered")
	ErrUnknownKey          = errors.New("i18n: unknown key")
	ErrFormat              = errors.New("i18n: text doesn't fit the code's format verbs")
	ErrForms               = errors.New("i18n: text doesn't have the plural forms of its language")
)

var (
	keyErrNoLocale      = errKeyNoArg("errors.i18n.no_locale", "that language isn't available", "not_found")
	keyErrInvalidCode   = errKey("errors.i18n.invalid_code", `"%s" isn't a valid locale code`, "invalid")
	keyErrUnknownLocale = errKey("errors.i18n.unknown_locale", "there's no locale with the code %s", "not_found")
	keyErrLocaleExists  = errKey("errors.i18n.locale_exists", "the locale %s already exists", "conflict")
	keyErrSourceLocale  = errKey("errors.i18n.source_locale", "%s is the source locale, so it can't be deleted", "conflict")
	keyErrDefaultLocale = errKey("errors.i18n.default_locale", "%s is the default locale, so visitors are always given it", "conflict")
	keyErrUnknownKey    = errKey("errors.i18n.unknown_key", "there's no text with the key %s", "not_found")
	keyErrFormat        = errKey("errors.i18n.format", "the translation's placeholders must match the original's: %s", "invalid")
	keyErrForms         = errKey("errors.i18n.forms", "this text needs these plural forms: %s", "invalid")
)

// publicSentinel is the sentinel variable that is public itself: T, K and
// Kind from a key without an argument. The Translator's errors wrap it, so
// errors.Is and errors.Unwrap hold as they always did.
type publicSentinel struct {
	msg string
	key errorKey
}

func (e *publicSentinel) Error() string { return e.msg }
func (e *publicSentinel) K() string     { return e.key.K() }
func (e *publicSentinel) Kind() string  { return e.key.kind }
func (e *publicSentinel) T(ctx context.Context, _ ...any) string {
	return e.key.T(ctx)
}

// errorKey is a public error's key and its kind, as errors' Kind.String()
// spells it. The kind is written once, here, for both the key's meta and
// Kind().
type errorKey struct {
	TKer
	kind string
}

func errKey(name, text, kind string) errorKey {
	return errorKey{Key(name, text, []byte(`{"kind":"`+kind+`","args":["string"]}`)...), kind}
}

func errKeyNoArg(name, text, kind string) errorKey {
	return errorKey{Key(name, text, []byte(`{"kind":"`+kind+`","args":[]}`)...), kind}
}

// pubError is what the Translator returns: Error() for logs, as before
// amendment I1, and T, K and Kind for people through
// github.com/epistemer/errors.
type pubError struct {
	err error // the variable, which Unwrap returns
	key errorKey
	arg string
	msg string
}

func (e *pubError) Error() string { return e.msg }
func (e *pubError) Unwrap() error { return e.err }
func (e *pubError) K() string     { return e.key.K() }
func (e *pubError) Kind() string  { return e.key.kind }
func (e *pubError) T(ctx context.Context, _ ...any) string {
	return e.key.T(ctx, e.arg)
}

func newPubError(sentinel error, key errorKey, arg, msg string) *pubError {
	return &pubError{err: sentinel, key: key, arg: arg, msg: msg}
}

func newDetailError(sentinel error, key errorKey, detail string) *pubError {
	return newPubError(sentinel, key, detail, fmt.Sprintf("%s: %q", sentinel, detail))
}

func invalidCodeError(code string) *pubError {
	return newDetailError(ErrInvalidCode, keyErrInvalidCode, code)
}

func unknownLocaleError(code string) *pubError {
	arg := code
	if canon, err := canonical(code); err == nil {
		arg = canon
	}
	return newPubError(ErrUnknownLocale, keyErrUnknownLocale, arg, fmt.Sprintf("%s: %q", ErrUnknownLocale, code))
}

func localeExistsError(canon string) *pubError {
	return newDetailError(ErrLocaleExists, keyErrLocaleExists, canon)
}

func sourceLocaleError(canon string) *pubError {
	return newDetailError(ErrSourceLocale, keyErrSourceLocale, canon)
}

func defaultLocaleError(canon string) *pubError {
	return newDetailError(ErrDefaultLocale, keyErrDefaultLocale, canon)
}

func unknownKeyError(key string) *pubError {
	return newDetailError(ErrUnknownKey, keyErrUnknownKey, key)
}

// formatError's argument is the code text's verbs. Set refuses a text only
// when the code's is a format (verbs.Signature.IsFormat), so there's always one.
func formatError(text, key, codeText string) *pubError {
	return newPubError(
		ErrFormat,
		keyErrFormat,
		verbs.List(codeText),
		fmt.Sprintf("%s: %q for key %q, whose code text is %q", ErrFormat, text, key, codeText),
	)
}

// formsError's argument is the forms the key needs in the locale.
func formsError(key string, rules *plural.Rules) *pubError {
	return newPubError(
		ErrForms,
		keyErrForms,
		formNames(rules),
		fmt.Sprintf("%s: key %q needs %s", ErrForms, key, formNames(rules)),
	)
}
