package i18n

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/epistemer/i18n/internal/plural"
	"github.com/epistemer/i18n/internal/verbs"
)

// entry is one registered key.
type entry struct {
	key, text string // for a plural text, text is its main form
	meta      []byte
	sig       verbs.Signature // verbs of text, parsed once
	plural    bool
	forms     Forms // a plain text is in Other
}

// newEntry describes a plain text when plural is false, and forms then holds
// it in Other.
func newEntry(key string, forms Forms, isPlural bool, meta []byte) *entry {
	text := forms.main()
	return &entry{key: key, text: text, meta: bytes.Clone(meta), sig: verbs.Parse(text), plural: isPlural, forms: forms}
}

// registry holds the keys declared with Key and Plural. The package uses one, reg.
// Tests build their own to simulate releases.
type registry struct {
	m        map[string]*entry
	problems []string
	frozen   atomic.Bool
}

func newRegistry() *registry {
	return &registry{m: make(map[string]*entry)}
}

// reg is filled by Key and Plural during package initialization, which runs on one
// goroutine, and frozen by the first Load. After that it's only read.
var reg = newRegistry()

// Key declares a translation key with its default text in the source locale,
// and optional meta stored once per key.
//
// Call Key only in package-level variable initializers. After the first Load
// it panics.
func Key(key, text string, meta ...byte) *Translatable {
	return reg.add(key, text, meta)
}

func (r *registry) add(k, text string, meta []byte) *Translatable {
	return &Translatable{name: k, e: r.put("Key", newEntry(k, Forms{Other: text}, false, meta))}
}

func (r *registry) addPlural(k string, text Forms, meta []byte) *Counted {
	return &Counted{name: k, e: r.put("Plural", newEntry(k, text, true, meta))}
}

// put registers e, for a call of the function fn, and returns the entry its
// key has: the first one registered, or nil for an empty key.
func (r *registry) put(fn string, e *entry) *entry {
	if r.frozen.Load() {
		panic(fmt.Sprintf("i18n: %s(%q) called after Load; declare keys in package-level variables", fn, e.key))
	}
	if e.key == "" {
		r.problems = append(r.problems, fmt.Sprintf("empty key with text %q", e.text))
		return nil
	}
	old, ok := r.m[e.key]
	if !ok {
		r.m[e.key] = e
		return e
	}
	switch {
	case old.plural != e.plural:
		r.problems = append(r.problems, fmt.Sprintf("key %q registered twice, with Key and with Plural", e.key))
	case old.forms != e.forms && e.plural:
		r.problems = append(r.problems, fmt.Sprintf("key %q registered twice, with different forms: %q and %q", e.key, old.forms, e.forms))
	case old.forms != e.forms:
		r.problems = append(r.problems, fmt.Sprintf("key %q registered twice, with texts %q and %q", e.key, old.text, e.text))
	case !bytes.Equal(old.meta, e.meta):
		r.problems = append(r.problems, fmt.Sprintf("key %q registered twice, with different meta", e.key))
	}
	return old
}

// freeze stops further registration and reports every problem found while
// keys were registered.
func (r *registry) freeze() error {
	r.frozen.Store(true)
	return joinProblems(r.problems)
}

func joinProblems(problems []string) error {
	errs := make([]error, len(problems))
	for i, p := range problems {
		errs[i] = errors.New("i18n: " + p)
	}
	return errors.Join(errs...)
}

// keys returns the registered keys, sorted.
func (r *registry) keys() []string {
	ks := make([]string, 0, len(r.m))
	for k := range r.m {
		ks = append(ks, k)
	}
	slices.Sort(ks)
	return ks
}

// checkForms reports every plural text whose forms aren't right for the
// source language, whose locale code is given: a form it needs and doesn't
// have, one the language doesn't use, and verbs that differ between forms.
func (r *registry) checkForms(source string) error {
	rules := plural.For(source)
	var problems []string
	for _, k := range r.keys() {
		e := r.m[k]
		if !e.plural {
			continue
		}
		for _, p := range formProblems(e, rules) {
			problems = append(problems, fmt.Sprintf("plural key %q: %s", k, p))
		}
	}
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("i18n: the source language %q uses the plural forms %s:\n%w", source, formNames(rules), joinProblems(problems))
}

func formProblems(e *entry, rules *plural.Rules) []string {
	var problems []string
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }
	for i, x := range allForms {
		_, used := rules.Use(plural.Form(i))
		switch text := e.forms.Get(x); {
		case used && text == "":
			add("the form %s is missing", x)
		case !used && text != "":
			add("the language has no form %s", x)
		}
	}
	// The main form is what the other forms, and every translation, are
	// compared with, so it has to be right itself.
	if e.text == "" {
		return problems
	}
	if e.sig.Broken {
		add("fmt can't format %q", e.text)
		return problems
	}
	for _, verb := range sortedVerbs(e.sig.Uses[0]) {
		if !strings.ContainsRune("vbdoOxX", verb) {
			// fmt takes others for a whole number too, but %c, %q and %U show a
			// character, %T a type, and * is a width.
			add("%q shows the count, its first argument, with %%%c, which doesn't print a number", e.text, verb)
			return problems
		}
	}
	for i, x := range allForms {
		text := e.forms.Get(x)
		if u, used := rules.Use(plural.Form(i)); used && text != "" {
			if why := misfitForm(e.sig, text, u.Single); why != "" {
				add("the form %s, %q, %s", x, text, why)
			}
		}
	}
	return problems
}
