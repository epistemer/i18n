// Package langtag reads BCP 47 language tags, the codes of locales.
package langtag

import "strings"

// Canonical returns code in canonical case, and false when it isn't BCP 47
// syntax.
func Canonical(code string) (string, bool) {
	if code == "" {
		return "", false
	}

	for i := 0; i < len(code); i++ {
		b := code[i]
		if !isLetter(b) && !isDigit(b) && b != '-' {
			return "", false
		}
	}

	subtags := strings.Split(code, "-")
	for _, sub := range subtags {
		if sub == "" {
			return "", false
		}
	}

	// First subtag: 2-8 letters, or the singleton "x" (or "X").
	first := subtags[0]
	if len(first) == 1 {
		if first[0] != 'x' && first[0] != 'X' {
			return "", false
		}
	} else if len(first) >= 2 && len(first) <= 8 {
		if !isAllLetters(first) {
			return "", false
		}
	} else {
		return "", false
	}

	// Subsequent subtags: 1-8 letters or digits.
	for _, sub := range subtags[1:] {
		if len(sub) < 1 || len(sub) > 8 {
			return "", false
		}
	}

	// A singleton needs a subtag after it ("en-u" is invalid). Outside private
	// use, that subtag can't be another singleton ("en-u-v-foo" is invalid).
	// After "x", every subtag is private use and may be one character ("x-a").
	for i, sub := range subtags {
		if len(sub) != 1 {
			continue
		}
		if i == len(subtags)-1 {
			return "", false
		}
		if sub == "x" || sub == "X" {
			break
		}
		if len(subtags[i+1]) == 1 {
			return "", false
		}
	}

	var inSingleton bool
	result := make([]string, len(subtags))
	for i, sub := range subtags {
		if i == 0 {
			result[i] = strings.ToLower(sub)
			if len(sub) == 1 {
				inSingleton = true
			}
			continue
		}
		if inSingleton {
			result[i] = strings.ToLower(sub)
			continue
		}
		if len(sub) == 1 {
			inSingleton = true
			result[i] = strings.ToLower(sub)
			continue
		}
		// After the language and before any singleton:
		// a 4-letter alphabetic subtag is title case (script, "Hant");
		// a 2-letter alphabetic or 3-digit subtag is uppercase (region, "EG", "419");
		// everything else lowercase.
		if len(sub) == 4 && isAllLetters(sub) {
			result[i] = toTitle(sub)
		} else if (len(sub) == 2 && isAllLetters(sub)) || (len(sub) == 3 && isAllDigits(sub)) {
			result[i] = strings.ToUpper(sub)
		} else {
			result[i] = strings.ToLower(sub)
		}
	}

	return strings.Join(result, "-"), true
}

// Base returns the language subtag of a canonical code ("ar" for
// "ar-EG"), or "" when code is a private-use tag ("x-acme") or has no subtag
// after the language (then the base is the code itself: return "" too, so
// callers only try a base that differs from the code).
func Base(code string) string {
	if code == "x" || strings.HasPrefix(code, "x-") {
		return ""
	}
	idx := strings.IndexByte(code, '-')
	if idx == -1 {
		return ""
	}
	return code[:idx]
}

func isLetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func isAllLetters(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isLetter(s[i]) {
			return false
		}
	}
	return true
}

func isAllDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isDigit(s[i]) {
			return false
		}
	}
	return true
}

func toTitle(s string) string {
	b := []byte(strings.ToLower(s))
	if len(b) > 0 && b[0] >= 'a' && b[0] <= 'z' {
		b[0] -= 'a' - 'A'
	}
	return string(b)
}
