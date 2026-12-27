package i18n

import (
	"fmt"
	"maps"
	"slices"

	"github.com/epistemer/i18n/internal/plural"
	"github.com/epistemer/i18n/internal/verbs"
)

// fits reports whether an override with signature ov can replace text with
// signature code when T is called with arguments (interface §5.2).
func fits(code, ov verbs.Signature) bool {
	if !code.HasArgs() {
		return true
	}
	if ov.Broken {
		return false
	}
	for arg, used := range ov.Uses {
		for verb := range used {
			if !code.Uses[arg][verb] {
				return false
			}
		}
	}
	if !ov.Reordered {
		// Without an explicit index fmt reports unused arguments as EXTRA.
		for arg := range code.Uses {
			if ov.Uses[arg] == nil {
				return false
			}
		}
	}
	return true
}

// fitsText reports whether the override text fits sig. An empty override
// always fits: it renders empty, with or without args (interface §5.2).
func fitsText(sig verbs.Signature, text string) bool {
	return text == "" || fits(sig, verbs.Parse(text))
}

// misfitForm says why a form can't stand for a plural text whose main form has
// the signature sig, or "" when it can (interface §5.4). The count is the first
// argument. Only a form for a single number may leave it out, so one that
// several numbers share always tells them apart.
func misfitForm(sig verbs.Signature, text string, single bool) string {
	ov := verbs.Parse(text)
	if ov.Broken {
		return "isn't a format fmt can read"
	}
	for arg, used := range ov.Uses {
		for verb := range used {
			if !sig.Uses[arg][verb] {
				return "uses other verbs than the text's main form"
			}
		}
	}
	if ov.Uses[0] == nil && !single {
		return "must show the count, because more than one number uses it"
	}
	for arg := range sig.Uses {
		// Without an explicit index, a verb would get another one's argument.
		if ov.Uses[arg] == nil && !ov.Reordered && arg != 0 {
			return "leaves out an argument that isn't the count"
		}
	}
	return ""
}

// fitsForms reports whether forms, in a language with these rules, can stand
// for a plural text whose main form has the signature sig. A hidden text, with
// nothing in any form, always fits.
func fitsForms(sig verbs.Signature, forms Forms, rules *plural.Rules) bool {
	return misfitOf(sig, forms, rules) == ""
}

// misfitOf returns the first form that doesn't fit, or "".
func misfitOf(sig verbs.Signature, forms Forms, rules *plural.Rules) string {
	if forms == (Forms{}) {
		return ""
	}
	shared := "" // a text that passed for a form several numbers share
	for _, u := range slices.Backward(rules.Uses) {
		text := forms.Get(allForms[u.Form])
		if text == "" || text == shared {
			continue
		}
		if misfitForm(sig, text, u.Single) != "" {
			return text
		}
		if !u.Single {
			shared = text
		}
	}
	return ""
}

// formatCounted applies args, the count first, to a form that fits. A form
// that uses none of them is formatted with none, so its "%%" is still a
// percent sign.
func formatCounted(text string, args []any) string {
	if !verbs.Parse(text).HasArgs() {
		args = nil
	}
	return fmt.Sprintf(text, args...)
}

func sortedVerbs(used map[rune]bool) []rune { return slices.Sorted(maps.Keys(used)) }

// format applies args to text. With no args, or empty text, text is returned
// as is (interface §5.2).
func format(text string, args []any) string {
	if len(args) == 0 || text == "" {
		return text
	}
	return fmt.Sprintf(text, args...)
}
