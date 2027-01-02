package i18n

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"github.com/epistemer/i18n/internal/plural"
	"github.com/epistemer/i18n/internal/storepb"
	"github.com/epistemer/i18n/internal/verbs"
	bolt "go.etcd.io/bbolt"
	"google.golang.org/protobuf/proto"
)

// Set stores text as the override of key in the locale code, and records the
// source text it was based on (interface §8.1). Only registered keys can be
// set, and text must fit the format verbs of the code's text, when it has any
// (interface §5.2). An empty text always fits. A plural text takes SetForms.
// Errors: ErrInvalidCode, ErrUnknownKey, ErrForms, ErrFormat, ErrUnknownLocale.
func (t *Translator) Set(code, key, text string) error {
	canon, e, err := t.editable(code, key)
	if err != nil {
		return err
	}
	if e.plural {
		return formsError(key, plural.For(canon))
	}
	return t.save(canon, e, Forms{Other: text})
}

// SetForms stores text as the override of a plural key in the locale code. It
// needs every form that FormsOf(code) lists and no other, and each must fit
// the code's verbs (interface §5.4). Forms that are all empty are an edit that
// shows nothing, as Set's empty text is. A plain key takes one form, Other.
// Errors: ErrInvalidCode, ErrUnknownKey, ErrForms, ErrFormat, ErrUnknownLocale.
func (t *Translator) SetForms(code, key string, text Forms) error {
	canon, e, err := t.editable(code, key)
	if err != nil {
		return err
	}
	return t.save(canon, e, text)
}

// editable returns the canonical form of code, and the registered key.
func (t *Translator) editable(code, key string) (string, *entry, error) {
	canon, err := canonical(code)
	if err != nil {
		return "", nil, err
	}
	e := t.reg.m[key]
	if e == nil {
		return "", nil, unknownKeyError(key)
	}
	return canon, e, nil
}

// rulesFor returns which forms a key has in a locale: a plain one has Other.
func (t *Translator) rulesFor(e *entry, code string) *plural.Rules {
	if e.plural {
		return plural.For(code)
	}
	return plural.For("")
}

// checkText says why text can't be an override of e in code, or returns nil.
func (t *Translator) checkText(code string, e *entry, text Forms) error {
	rules := t.rulesFor(e, code)
	for i, x := range allForms {
		if _, used := rules.Use(plural.Form(i)); used == (text.Get(x) == "") && text != (Forms{}) {
			return formsError(e.key, rules)
		}
	}
	if bad, misfit := t.misfit(e, code, text); misfit {
		return formatError(bad, e.key, e.text)
	}
	return nil
}

func (t *Translator) save(code string, e *entry, text Forms) error {
	if err := t.checkText(code, e, text); err != nil {
		return err
	}
	return t.db.Update(func(tx *bolt.Tx) error {
		top := t.top(tx)
		if sub(top, t.names(code).text) == nil {
			return unknownLocaleError(code)
		}
		return t.saveTx(top, code, e, text, t.baseTx(top, code, e))
	})
}

// saveTx stores an override whose forms are right for its key and locale, and
// from, the source text it's based on. The locale exists.
func (t *Translator) saveTx(top *bolt.Bucket, code string, e *entry, text, from Forms) error {
	n, k := t.names(code), []byte(e.key)
	bases, err := top.CreateBucketIfNotExists(n.base)
	if err != nil {
		return err
	}
	// The record is about the key's single text and its forms. An edit of one
	// leaves what's known of the other, which shows again if the key goes back.
	base := baseRecord(bases, e.key)
	if base == nil {
		base = &storepb.Base{}
	}
	if e.plural {
		base.Forms, base.FormsSetUnix = from.record(), t.now().Unix()
	} else {
		base.Text, base.SetUnix = from.Other, t.now().Unix()
	}
	rec, err := marshal(base)
	if err != nil {
		return err
	}
	if err := bases.Put(k, rec); err != nil {
		return err
	}
	if !e.plural {
		return sub(top, n.text).Put(k, []byte(text.Other))
	}
	plurals, err := top.CreateBucketIfNotExists(n.plural)
	if err != nil {
		return err
	}
	v, err := marshal(text.record())
	if err != nil {
		return err
	}
	return plurals.Put(k, v)
}

// baseRecord reads what the overrides of a key were based on, or returns nil.
func baseRecord(bases *bolt.Bucket, key string) *storepb.Base {
	v := get(bases, []byte(key))
	if v == nil {
		return nil
	}
	var rec storepb.Base
	if proto.Unmarshal(v, &rec) != nil {
		return nil
	}
	return &rec
}

// misfit returns the text of an override that can't stand for the code's.
// Nobody knows here whether T gets arguments for a plain text, so one that may
// not be a format takes anything (interface §5.2). A plural text always gets
// its count.
func (t *Translator) misfit(e *entry, code string, text Forms) (string, bool) {
	if e.plural {
		bad := misfitOf(e.sig, text, plural.For(code))
		return bad, bad != ""
	}
	return text.Other, e.sig.IsFormat() && !fitsText(e.sig, text.Other)
}

// misfitTx is misfit for a text that is stored: it also knows which text that one
// was written for.
func (t *Translator) misfitTx(top *bolt.Bucket, code string, e *entry, text Forms) (string, bool) {
	if bad, misfit := t.misfit(e, code, text); misfit {
		return bad, true
	}
	if (e.plural || e.sig.IsFormat()) && t.misnumberedTx(top, code, e, text) {
		return text.main(), true
	}
	return "", false
}

// misnumberedTx reports whether text, the override of e in code, numbers its
// arguments (%[1]s) by another list than e's text has by now: an argument that
// came before the others, or went, gives each number another one's value, and
// neither count nor verbs need tell (interface §5.2).
//
// The text it was written for is asked. One that doesn't number its own
// arguments uses them all, so it says how many there were; any other, and a store
// that has none, says nothing.
func (t *Translator) misnumberedTx(top *bolt.Bucket, code string, e *entry, text Forms) bool {
	if e == nil || !e.sig.HasArgs() || e.sig.Reordered || !numbered(text) {
		return false
	}
	base, _, ok := t.basedOnTx(top, code, e)
	if !ok || base == (Forms{}) {
		return false
	}
	was := verbs.Parse(base.main())
	return !was.Broken && !was.Reordered && len(was.Uses) != len(e.sig.Uses)
}

// numbered reports whether a text, or one of its forms, has an explicit index.
func numbered(text Forms) bool {
	return slices.ContainsFunc(allForms[:], func(x Form) bool {
		s := text.Get(x)
		return strings.Contains(s, "[") && verbs.Parse(s).Reordered
	})
}

// baseTx is the source text an override in code is based on: the code's text
// for the source locale; for any other locale, what it would show without its
// own override (interface §5.1, steps 2–4). A text that is hidden there is passed
// over, down to the code's: nobody translates nothing, and hiding a text or
// showing it again makes no translation stale.
func (t *Translator) baseTx(top *bolt.Bucket, code string, e *entry) Forms {
	if code == t.source.Code {
		return e.forms
	}
	return t.belowTx(top, code, e, true)
}

// fallbackTx is what code shows without its own override.
func (t *Translator) fallbackTx(top *bolt.Bucket, code string, e *entry) Forms {
	return t.belowTx(top, code, e, false)
}

// belowTx is the first text that code falls back to, and with shown the first
// that shows something. An override that doesn't fit is skipped, as T skips it.
func (t *Translator) belowTx(top *bolt.Bucket, code string, e *entry, shown bool) Forms {
	for _, c := range t.chain(code)[1:] {
		if ov, ok := t.overrideTx(top, c, e); ok && !(shown && ov == Forms{}) {
			if _, misfit := t.misfitTx(top, c, e, ov); !misfit {
				return ov
			}
		}
	}
	return e.forms
}

// orCode is a recorded source text, or the code's where the record has none: it
// was hidden then.
func (e *entry) orCode(text Forms) Forms {
	if text == (Forms{}) {
		return e.forms
	}
	return text
}

// Reset removes the override of key in the locale code, all its forms
// included, and returns the text the locale shows now (for a plural text, its
// main form: Other, or the last one the language has).
// Errors: ErrInvalidCode, ErrUnknownLocale.
func (t *Translator) Reset(code, key string) (string, error) {
	canon, err := canonical(code)
	if err != nil {
		return "", err
	}
	var text string
	err = t.db.Update(func(tx *bolt.Tx) error {
		top := t.top(tx)
		n := t.names(canon)
		texts := sub(top, n.text)
		if texts == nil {
			return unknownLocaleError(canon)
		}
		for _, b := range []*bolt.Bucket{texts, sub(top, n.plural), sub(top, n.base)} {
			if b == nil {
				continue
			}
			if err := b.Delete([]byte(key)); err != nil {
				return err
			}
		}
		// The same transaction, so it sees its own delete.
		if e := t.reg.m[key]; e != nil && e.plural {
			text = t.fallbackTx(top, canon, e).main() // T always has a count, so it skips what doesn't fit
			return nil
		}
		text = t.resolveTx(tx, canon, key, nil, nil).text
		return nil
	})
	return text, err
}

// Entry describes one key in one locale, for an editor. Text, Source and Base
// hold the main form of a plural text: Other, or the last one its language has.
type Entry struct {
	Key      string
	Text     string // what T shows in this locale (§5.1), unformatted
	Source   string // what T shows in the source locale
	Override bool   // a person set this value in this locale
	Base     string // the source text the override was based on; "" without one
	Misfit   bool   // the override, or one of its forms, no longer fits the code's text, or numbers the arguments of an older one, so T skips it when given args
	Meta     []byte // the key's meta

	Plural bool // declared with Plural: edit it with SetForms

	// The forms of Text, Source and Base, each in the forms of the language it
	// is written in. A plain text is in Other.
	Forms, SourceForms, BaseForms Forms

	// Stale is true when the source text changed since the override was made.
	// It only marks: T still shows the override. Saving it again, changed or
	// not, clears it.
	Stale bool
}

// Query selects entries for Search.
type Query struct {
	Prefix   string           // keys starting with this
	Contains string           // case-insensitive, in the key, or any form of Text or Source; "" matches all
	Match    func(Entry) bool // optional; applied before Offset and Limit
	Offset   int
	Limit    int // 0 means no limit
}

// Search lists the keys of the locale code that match q, sorted by key.
// Orphaned keys are left out. It runs in one read transaction.
// Errors: ErrInvalidCode, ErrUnknownLocale.
func (t *Translator) Search(code string, q Query) ([]Entry, error) {
	canon, err := canonical(code)
	if err != nil {
		return nil, err
	}
	contains := strings.ToLower(q.Contains)
	prefix := []byte(q.Prefix)
	var out []Entry
	err = t.db.View(func(tx *bolt.Tx) error {
		top := t.top(tx)
		if _, ok := t.localeTx(tx, canon); !ok {
			return unknownLocaleError(canon)
		}
		catalog := sub(top, bktCatalog)
		if catalog == nil {
			return nil
		}
		skipped := 0
		c := catalog.Cursor()
		for k, v := c.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, v = c.Next() {
			var ce storepb.CatalogEntry
			if err := proto.Unmarshal(v, &ce); err != nil {
				return fmt.Errorf("i18n: catalog entry %q: %w", k, err)
			}
			// Only keys this release registers: that also covers a Search
			// that runs before Load has marked the orphans.
			e := t.reg.m[string(k)]
			if ce.GetOrphaned() || e == nil {
				continue
			}
			if contains == "" && q.Match == nil && skipped < q.Offset {
				skipped++ // no need to build an entry that's skipped anyway
				continue
			}
			en := t.describeTx(top, canon, e)
			if contains != "" && !strings.Contains(strings.ToLower(en.Key), contains) &&
				!en.Forms.contains(contains) && !en.SourceForms.contains(contains) {
				continue
			}
			if q.Match != nil && !q.Match(en) {
				continue
			}
			if skipped < q.Offset {
				skipped++
				continue
			}
			out = append(out, en)
			if q.Limit > 0 && len(out) == q.Limit {
				break
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// describeTx builds the Entry of a registered key in code. The code's text
// comes from the registry, like T's.
func (t *Translator) describeTx(top *bolt.Bucket, code string, e *entry) Entry {
	en := Entry{Key: e.key, Meta: bytes.Clone(e.meta), Plural: e.plural}

	en.SourceForms = t.sourceTx(top, e)
	en.Source = en.SourceForms.main()

	if en.Forms, en.Override = t.overrideTx(top, code, e); !en.Override {
		en.Forms = t.fallbackTx(top, code, e)
		en.Text = en.Forms.main()
		return en
	}
	en.Text = en.Forms.main()
	_, en.Misfit = t.misfitTx(top, code, e, en.Forms)
	if base, _, ok := t.basedOnTx(top, code, e); ok {
		en.BaseForms, en.Base = base, base.main()
		en.Stale = e.orCode(base) != t.baseTx(top, code, e)
	}
	return en
}

// sourceTx is what the source locale's visitors see: the deployment's edit when
// there's one that fits, else the code's text.
func (t *Translator) sourceTx(top *bolt.Bucket, e *entry) Forms {
	if ov, ok := t.overrideTx(top, t.source.Code, e); ok {
		if _, misfit := t.misfitTx(top, t.source.Code, e, ov); !misfit {
			return ov
		}
	}
	return e.forms
}

// basedOnTx is the recorded source text of the override that shows, and when
// it was saved, in Unix seconds: of its forms, or of the single text that shows
// for all of them, in Other.
func (t *Translator) basedOnTx(top *bolt.Bucket, code string, e *entry) (from Forms, at int64, ok bool) {
	n := t.names(code)
	rec := baseRecord(sub(top, n.base), e.key)
	if rec == nil {
		return Forms{}, 0, false
	}
	if e.plural && get(sub(top, n.plural), []byte(e.key)) != nil {
		return formsOf(rec.Forms), rec.GetFormsSetUnix(), rec.Forms != nil
	}
	// Without a time the record holds only what the forms were based on.
	return Forms{Other: rec.GetText()}, rec.GetSetUnix(), rec.GetSetUnix() != 0
}

// Orphans lists the keys gone from the code, sorted. Prune deletes exactly
// these, unless a Load runs in between.
func (t *Translator) Orphans() ([]string, error) {
	var out []string
	err := t.db.View(func(tx *bolt.Tx) error {
		var err error
		out, err = t.orphansTx(sub(t.top(tx), bktCatalog))
		return err
	})
	return out, err
}

// orphansTx lists catalog keys marked orphaned that this release doesn't
// register. The second check matters before Load: a key that came back must
// never be pruned.
func (t *Translator) orphansTx(catalog *bolt.Bucket) ([]string, error) {
	if catalog == nil {
		return nil, nil
	}
	var out []string
	err := catalog.ForEach(func(k, v []byte) error {
		var ce storepb.CatalogEntry
		if err := proto.Unmarshal(v, &ce); err != nil {
			return fmt.Errorf("i18n: catalog entry %q: %w", k, err)
		}
		if ce.GetOrphaned() && t.reg.m[string(k)] == nil {
			out = append(out, string(k))
		}
		return nil
	})
	return out, err
}

// Prune deletes the orphaned keys from the catalog, with every override and
// base record they have in any locale, and returns them.
func (t *Translator) Prune() ([]string, error) {
	var removed []string
	err := t.db.Update(func(tx *bolt.Tx) error {
		top := t.top(tx)
		catalog := sub(top, bktCatalog)
		var err error
		if removed, err = t.orphansTx(catalog); err != nil || len(removed) == 0 {
			return err
		}
		// Every t:, p: and b: bucket, whether or not its locale record exists.
		var perLocale []*bolt.Bucket
		err = top.ForEach(func(name, v []byte) error {
			if v == nil && len(name) > 1 && name[1] == ':' && bytes.IndexByte([]byte("tpb"), name[0]) >= 0 {
				if b := top.Bucket(name); b != nil {
					perLocale = append(perLocale, b)
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		for _, k := range removed {
			if err := catalog.Delete([]byte(k)); err != nil {
				return err
			}
			for _, b := range perLocale {
				if err := b.Delete([]byte(k)); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return removed, nil
}
