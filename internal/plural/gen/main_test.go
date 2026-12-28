package main

import (
	"strings"
	"testing"
)

// A rule this generator can't read must stop it, never be left out.
func TestTable_RefusesWhatItCantRead(t *testing.T) {
	doc := func(cats string) string {
		return `{"supplemental":{"plurals-type-cardinal":{"und":{"pluralRule-count-other":""},"aa":{` + cats + `}}}}`
	}
	for name, tt := range map[string]struct{ in, want string }{
		"not JSON":         {"{", "plurals.json"},
		"no fallback":      {`{"supplemental":{"plurals-type-cardinal":{}}}`, `"und"`},
		"a new category":   {doc(`"pluralRule-count-dozen":"n = 12"`), `unknown category "pluralRule-count-dozen"`},
		"a new operand":    {doc(`"pluralRule-count-one":"q = 1"`), `"q = 1"`},
		"a new operator":   {doc(`"pluralRule-count-one":"n within 1..2"`), `"n within 1..2"`},
		"divided by zero":  {doc(`"pluralRule-count-one":"n % 0 = 1"`), `"n % 0 = 1"`},
		"past the numbers": {doc(`"pluralRule-count-one":"n % 10000000 = 1"`), `"n % 10000000 = 1"`},
		"a decimal number": {doc(`"pluralRule-count-one":"n = 1.5"`), `"n = 1.5"`},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := table([]byte(tt.in))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %v, want one with %s", err, tt.want)
			}
		})
	}
}
