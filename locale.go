package i18n

import (
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/epistemer/i18n/internal/langtag"
)

// Locale describes a locale. It is a plain value: copy it, compare it with ==.
type Locale struct {
	// Code is the canonical BCP 47 language tag, e.g. "ar", "en", "ar-EG".
	Code string

	// NativeName is the name of the locale in its own language.
	NativeName string

	// FlagCode is an optional identifier for UI display.
	FlagCode string

	// RTL indicates whether text in this locale is written right-to-left.
	RTL bool
}

// canonical validates code as BCP 47 syntax and returns it in canonical case.
// Errors wrap ErrInvalidCode.
func canonical(code string) (string, error) {
	canon, ok := langtag.Canonical(code)
	if !ok {
		return "", invalidCodeError(code)
	}
	return canon, nil
}

type langItem struct {
	code string
	q    float64
	pos  int
}

// acceptLanguage parses an HTTP Accept-Language header value into canonical
// codes, best first. It never returns duplicates.
func acceptLanguage(header string) []string {
	if strings.TrimSpace(header) == "" {
		return nil
	}

	parts := strings.Split(header, ",")
	var items []langItem
	pos := 0

	for _, part := range parts {
		pieces := strings.Split(part, ";")
		tag := strings.TrimSpace(pieces[0])
		if tag == "" || tag == "*" {
			continue
		}

		q := 1.0
		for _, param := range pieces[1:] {
			param = strings.TrimSpace(param)
			k, v, ok := strings.Cut(param, "=")
			if ok && strings.EqualFold(strings.TrimSpace(k), "q") {
				val := strings.TrimSpace(v)
				if parsed, err := strconv.ParseFloat(val, 64); err == nil && !math.IsNaN(parsed) && !math.IsInf(parsed, 0) {
					q = parsed
				}
				break
			}
		}

		if q <= 0 {
			continue
		}
		if q > 1.0 {
			q = 1.0
		}

		canon, err := canonical(tag)
		if err != nil {
			continue
		}

		items = append(items, langItem{
			code: canon,
			q:    q,
			pos:  pos,
		})
		pos++
	}

	if len(items) == 0 {
		return nil
	}

	sort.SliceStable(items, func(i, j int) bool {
		return items[i].q > items[j].q
	})

	seen := make(map[string]bool, len(items))
	result := make([]string, 0, len(items))
	for _, it := range items {
		if !seen[it.code] {
			seen[it.code] = true
			result = append(result, it.code)
		}
	}

	if len(result) == 0 {
		return nil
	}
	return result
}
