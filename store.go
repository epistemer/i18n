package i18n

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/epistemer/i18n/internal/plural"
	"github.com/epistemer/i18n/internal/storepb"
	bolt "go.etcd.io/bbolt"
	berrors "go.etcd.io/bbolt/errors"
	"google.golang.org/protobuf/proto"
)

// The store's layout is in docs/implementation.md, section 2.
var (
	keyVersion   = []byte("version")
	bktLocales   = []byte("locales")
	bktCatalog   = []byte("catalog")
	bktUnoffered = []byte("unoffered")
)

// unofferedMark is the value of unoffered/<code>. Only its presence counts.
var unofferedMark = []byte{1}

// storeVersion is the layout this code reads and writes. The unoffered
// bucket, added after v0.5.0, didn't change it: a store without the bucket
// offers every locale, and a release that doesn't know the bucket ignores
// it, while a higher version would keep that release from opening the store.
// The p:<code> buckets, added after v0.7.1, are the same.
const storeVersion = 1

// bucketNames are the per-locale bucket names, computed once per code.
type bucketNames struct {
	text, base, plural []byte
}

func (t *Translator) names(code string) *bucketNames {
	if n, ok := t.bucketNames.Load(code); ok {
		return n.(*bucketNames)
	}
	n := &bucketNames{text: []byte("t:" + code), base: []byte("b:" + code), plural: []byte("p:" + code)}
	actual, _ := t.bucketNames.LoadOrStore(code, n)
	return actual.(*bucketNames)
}

// top returns the library's top-level bucket, or nil before the first Load.
func (t *Translator) top(tx *bolt.Tx) *bolt.Bucket {
	return tx.Bucket(t.bucket)
}

// sub returns a bucket inside the top one, or nil if either is missing.
func sub(top *bolt.Bucket, name []byte) *bolt.Bucket {
	if top == nil {
		return nil
	}
	return top.Bucket(name)
}

// get reads k from b, which may be nil.
func get(b *bolt.Bucket, k []byte) []byte {
	if b == nil {
		return nil
	}
	return b.Get(k)
}

// localeTx reads the record of an existing locale. A locale exists exactly
// when its t:<code> bucket does.
func (t *Translator) localeTx(tx *bolt.Tx, code string) (Locale, bool) {
	top := t.top(tx)
	if sub(top, t.names(code).text) == nil {
		return Locale{}, false
	}
	l := Locale{Code: code}
	if v := get(sub(top, bktLocales), []byte(code)); v != nil {
		var rec storepb.LocaleRecord
		if err := proto.Unmarshal(v, &rec); err == nil {
			l.NativeName, l.FlagCode, l.RTL = rec.GetNativeName(), rec.GetFlagCode(), rec.GetRtl()
		}
	}
	return l, true
}

// offeredTx reads the record of a locale that visitors are given: one that
// exists and is offered, which the default locale always is (interface §6.4).
func (t *Translator) offeredTx(tx *bolt.Tx, code string) (Locale, bool) {
	l, ok := t.localeTx(tx, code)
	if !ok || (get(sub(t.top(tx), bktUnoffered), []byte(code)) != nil && code != t.defaultTx(tx).Code) {
		return Locale{}, false
	}
	return l, true
}

// clearUnoffered removes a locale's mark, if it has one.
func clearUnoffered(top *bolt.Bucket, code string) error {
	marks := sub(top, bktUnoffered)
	if marks == nil {
		return nil
	}
	return marks.Delete([]byte(code))
}

// clearPlurals removes a locale's translations of plural texts, if it has any.
func (t *Translator) clearPlurals(top *bolt.Bucket, code string) error {
	if err := top.DeleteBucket(t.names(code).plural); err != nil && !errors.Is(err, berrors.ErrBucketNotFound) {
		return err
	}
	return nil
}

// overrideTx reads what people saved for the key of e in a locale, in the
// forms that show there. A plural text without forms of its own shows the
// single text saved while its key was a plain one.
func (t *Translator) overrideTx(top *bolt.Bucket, code string, e *entry) (Forms, bool) {
	n, k := t.names(code), []byte(e.key)
	if !e.plural {
		v := get(sub(top, n.text), k)
		return Forms{Other: string(v)}, v != nil
	}
	// A record that can't be read counts as missing, like a locale's.
	if v := get(sub(top, n.plural), k); v != nil {
		var rec storepb.Forms
		if proto.Unmarshal(v, &rec) == nil {
			return formsOf(&rec).in(plural.For(code)), true
		}
	}
	if v := get(sub(top, n.text), k); v != nil {
		return single(string(v), plural.For(code)), true
	}
	return Forms{}, false
}

// putLocale writes a locale's record and makes sure its buckets exist.
func (t *Translator) putLocale(top *bolt.Bucket, l Locale) error {
	locales, err := top.CreateBucketIfNotExists(bktLocales)
	if err != nil {
		return err
	}
	rec, err := marshal(&storepb.LocaleRecord{NativeName: l.NativeName, FlagCode: l.FlagCode, Rtl: l.RTL})
	if err != nil {
		return err
	}
	if err := locales.Put([]byte(l.Code), rec); err != nil {
		return err
	}
	n := t.names(l.Code)
	if _, err := top.CreateBucketIfNotExists(n.text); err != nil {
		return err
	}
	_, err = top.CreateBucketIfNotExists(n.base)
	return err
}

// catalogEntry decodes catalog/<key>, or returns nil if it's absent or
// unreadable.
func catalogEntry(top *bolt.Bucket, k string) *storepb.CatalogEntry {
	v := get(sub(top, bktCatalog), []byte(k))
	if v == nil {
		return nil
	}
	var ce storepb.CatalogEntry
	if proto.Unmarshal(v, &ce) != nil {
		return nil
	}
	ce.Meta = bytes.Clone(ce.Meta) // never let bytes outlive the transaction
	return &ce
}

// entryTx returns what the code says about a key: the registered entry, else
// the catalog's last record of a key that's gone from the code, else nil.
func (t *Translator) entryTx(top *bolt.Bucket, key string) *entry {
	if e := t.reg.m[key]; e != nil {
		return e
	}
	ce := catalogEntry(top, key)
	if ce == nil {
		return nil
	}
	if ce.Forms != nil {
		return newEntry(key, formsOf(ce.Forms), true, ce.Meta)
	}
	return newEntry(key, Forms{Other: ce.GetText()}, false, ce.Meta)
}

func marshal(m proto.Message) ([]byte, error) {
	b, err := proto.MarshalOptions{Deterministic: true}.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("i18n: encode record: %w", err)
	}
	return b, nil
}
