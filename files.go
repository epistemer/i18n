package i18n

import (
	"slices"
	"time"

	bolt "go.etcd.io/bbolt"
)

// Translations is a locale's texts as plain data, on their way to a
// translator's file or back. The packages po and xliff write and read it.
type Translations struct {
	Source, Locale string    // the codes of the source locale and of the one translated into
	Exported       time.Time // when Export read the texts; zero when a file doesn't say
	Units          []Unit
}

// Unit is one text in Translations. A plain text is in Other.
type Unit struct {
	Key       string
	Plural    bool
	Source    Forms // what the source locale shows, or the code's text when it hides it
	Previous  Forms // the source text a stale translation was made from, when that's known
	Text      Forms // the translation; empty when there is none
	NeedsWork bool  // the translation is stale or doesn't fit; it isn't imported until that's cleared
	Hidden    bool  // shows nothing, on purpose: Text is empty and that's the translation
}

// Untranslated matches the entries nobody has translated in this locale, for
// Query.Match. In the source locale these are the texts nobody has edited.
func Untranslated(e Entry) bool { return !e.Override }

// NeedsReview matches the translations to look at again, for Query.Match:
// those that are Stale or a Misfit.
func NeedsReview(e Entry) bool { return e.Stale || e.Misfit }

// Export returns the texts of the locale code that match q, for a file. Their
// source is what the source locale shows today, white-label edits included.
// For the source locale itself it's the code's text, beside the deployment's
// edits.
// Errors: ErrInvalidCode, ErrUnknownLocale.
func (t *Translator) Export(code string, q Query) (Translations, error) {
	// Before the texts are read: an edit made meanwhile is then newer than the
	// file, and Import doesn't overwrite it.
	at := t.now().UTC().Truncate(time.Second)
	entries, err := t.Search(code, q)
	if err != nil {
		return Translations{}, err
	}
	canon, _ := canonical(code) // Search has checked it
	out := Translations{Source: t.source.Code, Locale: canon, Exported: at, Units: make([]Unit, len(entries))}
	// A regional translation may be based on its base language's text, which
	// the file has no place for.
	fromSource := len(t.chain(canon)) <= 2
	for i, e := range entries {
		u := Unit{Key: e.Key, Plural: e.Plural, Source: e.SourceForms}
		if canon == t.source.Code || u.Source == (Forms{}) { // nobody can translate a text the deployment hides
			u.Source = t.reg.m[e.Key].forms
		}
		if e.Override {
			u.Text = e.Forms
			u.Hidden = e.Forms == Forms{}
			u.NeedsWork = NeedsReview(e) && !u.Hidden
			if u.NeedsWork && e.Stale && fromSource {
				u.Previous = e.BaseForms
			}
		}
		out.Units[i] = u
	}
	return out, nil
}

// Change is what importing one text does.
type Change struct {
	Key      string
	Plural   bool
	Kind     ChangeKind
	Old, New Forms // the locale's own text before, and the file's
	Stale    bool  // made from a source text that has changed since the export, as Entry.Stale will say
	Err      error // why it's refused; public, like the Translator's other errors
}

// ChangeKind says what a Change does. Import saves ChangeAdded, ChangeEdited
// and ChangeConfirmed, and nothing for the others.
type ChangeKind string

const (
	ChangeAdded      ChangeKind = "added"      // the locale had no translation
	ChangeEdited     ChangeKind = "edited"     // the file's text replaces the one that was exported, or one named in overwrite
	ChangeConfirmed  ChangeKind = "confirmed"  // the same text, kept for a source text that changed: no longer Stale
	ChangeConflict   ChangeKind = "conflict"   // someone edited the text after the export; theirs stays
	ChangeUnfinished ChangeKind = "unfinished" // the file marks it as needing work
	ChangeRefused    ChangeKind = "refused"    // an unknown key, verbs that don't fit, or missing forms: see Err
)

// Changes lists what an import does, in the file's order. Texts that stay as
// they are aren't in it.
type Changes []Change

// Of returns the changes of one kind.
func (c Changes) Of(kind ChangeKind) Changes {
	return slices.DeleteFunc(slices.Clone(c), func(x Change) bool { return x.Kind != kind })
}

// Preview returns what Import would do with f, without overwriting anything,
// and writes nothing.
// Errors: ErrInvalidCode, ErrUnknownLocale, ErrFileLocale.
func (t *Translator) Preview(code string, f Translations) (Changes, error) {
	canon, err := importable(code, f)
	if err != nil {
		return nil, err
	}
	var out Changes
	err = t.db.View(func(tx *bolt.Tx) error {
		out, err = t.importTx(tx, canon, f, nil, false)
		return err
	})
	return out, err
}

// Import saves the translations in f to the locale code, in one transaction,
// and returns what it did.
//
// A text that someone edited after the export is a conflict and keeps their
// edit, unless overwrite names its key. With no Exported in f, every text that
// would replace a different one is a conflict. A text that's empty in f isn't
// translated there, so an import never deletes one. When a key is in f twice,
// the first counts.
// Errors: ErrInvalidCode, ErrUnknownLocale, ErrFileLocale.
func (t *Translator) Import(code string, f Translations, overwrite ...string) (Changes, error) {
	canon, err := importable(code, f)
	if err != nil {
		return nil, err
	}
	var out Changes
	err = t.db.Update(func(tx *bolt.Tx) error {
		out, err = t.importTx(tx, canon, f, overwrite, true)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// importable checks that f is for the locale code. One that doesn't say which
// locale it's for is taken as it is.
func importable(code string, f Translations) (string, error) {
	canon, err := canonical(code)
	if err != nil {
		return "", err
	}
	if f.Locale == "" {
		return canon, nil
	}
	if locale, err := canonical(f.Locale); err != nil || locale != canon {
		return "", fileLocaleError(f.Locale)
	}
	return canon, nil
}

func (t *Translator) importTx(tx *bolt.Tx, code string, f Translations, overwrite []string, save bool) (Changes, error) {
	top := t.top(tx)
	if sub(top, t.names(code).text) == nil {
		return nil, unknownLocaleError(code)
	}
	if f.Exported.After(t.now()) {
		f.Exported = time.Time{} // it can't be, and every edit would look older than the file
	}
	force := make(map[string]bool, len(overwrite))
	for _, k := range overwrite {
		force[k] = true
	}
	seen := make(map[string]bool, len(f.Units))
	var out Changes
	for _, u := range f.Units {
		if u.Text == (Forms{}) || seen[u.Key] {
			continue
		}
		seen[u.Key] = true
		e := t.reg.m[u.Key]
		c := Change{Key: u.Key, Plural: u.Plural, New: u.Text}
		if e == nil {
			c.Kind, c.Err = ChangeRefused, unknownKeyError(u.Key)
			out = append(out, c)
			continue
		}
		from := t.planTx(top, code, e, u, f.Exported, force[u.Key], &c)
		if c.Kind == "" {
			continue
		}
		out = append(out, c)
		if save && (c.Kind == ChangeAdded || c.Kind == ChangeEdited || c.Kind == ChangeConfirmed) {
			if err := t.saveTx(top, code, e, u.Text, from); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// planTx fills in what importing u does, or leaves c.Kind empty when nothing
// changes. It returns the source text to record for the translation.
func (t *Translator) planTx(top *bolt.Bucket, code string, e *entry, u Unit, exported time.Time, force bool, c *Change) (from Forms) {
	c.Plural = e.plural
	old, has := t.overrideTx(top, code, e)
	c.Old = old
	if u.NeedsWork {
		c.Kind = ChangeUnfinished
		return Forms{}
	}
	if err := t.checkText(code, e, u.Text); err != nil {
		c.Kind, c.Err = ChangeRefused, err
		return Forms{}
	}

	from = t.baseTx(top, code, e)
	// Stale as the store will have it: what may have changed can have come to the
	// same text, or never have shown here.
	if made, changed := t.madeFromTx(top, code, e, u, exported); changed && made != from {
		from, c.Stale = made, true
	}
	base, at, known := t.basedOnTx(top, code, e)
	switch {
	case !has:
		c.Kind = ChangeAdded
	case old != u.Text:
		// Both times are whole seconds, so one second is no proof of order.
		if edited := exported.IsZero() || !known || at >= exported.Unix(); edited && !force {
			c.Kind = ChangeConflict
		} else {
			c.Kind = ChangeEdited
		}
	case known && e.orCode(base) != from && !c.Stale:
		c.Kind = ChangeConfirmed
	}
	return from
}

// madeFromTx returns the source text that a file's translation was made from,
// when what the locale would show without the translation has changed since the
// export, or when the key has turned plural or back. u.Source has the forms the
// file's format has room for.
func (t *Translator) madeFromTx(top *bolt.Bucket, code string, e *entry, u Unit, exported time.Time) (Forms, bool) {
	now := e.forms
	if code != t.source.Code {
		if now = t.sourceTx(top, e); now == (Forms{}) {
			now = e.forms // as Export has it
		}
	}
	made, source := now, u.Source
	switch {
	case source == Forms{}: // a format that leaves it out
	case !e.plural:
		source = Forms{Other: source.main()}
	case !u.Plural:
		made = Forms{}
	}
	for _, x := range allForms {
		if s := source.Get(x); s != "" {
			made.Set(x, s)
		}
	}
	if made != now {
		return made, true
	}
	// A regional translation is based on its base language's text, which isn't
	// in the file: a change of that is seen by its time.
	if chain := t.chain(code); len(chain) == 3 {
		if _, at, ok := t.basedOnTx(top, chain[1], e); ok && (exported.IsZero() || at >= exported.Unix()) {
			return made, true
		}
	}
	return Forms{}, false
}
