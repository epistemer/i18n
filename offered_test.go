package i18n

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	bolt "go.etcd.io/bbolt"
)

// mutableCfg is a default locale that changes at runtime, as cfgx's does.
type mutableCfg struct{ code atomic.Value }

func (c *mutableCfg) I18nDefaultLocale() string { s, _ := c.code.Load().(string); return s }

// offeredSetup has en (source and default), de, fr and fr-CA.
func offeredSetup(t *testing.T, r *registry) (*Translator, *mutableCfg) {
	t.Helper()
	c := &mutableCfg{}
	tr := New(testDB(t), english, c, withRegistry(r))
	mustLoad(t, tr)
	for _, code := range []string{"de", "fr", "fr-CA"} {
		if err := tr.CreateLocale(Locale{Code: code, NativeName: "name of " + code}); err != nil {
			t.Fatal(err)
		}
	}
	return tr, c
}

func setOffered(t *testing.T, tr *Translator, code string, on bool) {
	t.Helper()
	if err := tr.SetOffered(code, on); err != nil {
		t.Fatalf("SetOffered(%q, %v): %v", code, on, err)
	}
}

func codes(ls []Locale) []string {
	out := []string{}
	for _, l := range ls {
		out = append(out, l.Code)
	}
	return out
}

func wantCodes(t *testing.T, what string, got []Locale, want ...string) {
	t.Helper()
	if !slices.Equal(codes(got), want) {
		t.Errorf("%s = %v, want %v", what, codes(got), want)
	}
}

// visit is the locale the middleware gives a request with this cookie and
// Accept-Language header.
func visit(t *testing.T, tr *Translator, cookie, header string, opts ...MiddlewareOption) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: "i18n-language", Value: cookie})
	}
	if header != "" {
		req.Header.Set("Accept-Language", header)
	}
	got, _ := serve(t, tr, req, opts...)
	return got
}

// marks returns the stored marks and whether their bucket exists.
func marks(t *testing.T, tr *Translator) (codes []string, exists bool) {
	t.Helper()
	err := tr.db.View(func(tx *bolt.Tx) error {
		b := sub(tr.top(tx), bktUnoffered)
		if b == nil {
			return nil
		}
		exists = true
		return b.ForEach(func(k, _ []byte) error { codes = append(codes, string(k)); return nil })
	})
	if err != nil {
		t.Fatal(err)
	}
	return codes, exists
}

func TestOffered_List(t *testing.T) {
	tr, c := offeredSetup(t, release())
	wantCodes(t, "Offered with no marks", tr.Offered(), "en", "de", "fr", "fr-CA")

	setOffered(t, tr, "FR", false) // any spelling, like every other code
	wantCodes(t, "Offered without fr", tr.Offered(), "en", "de", "fr-CA")
	setOffered(t, tr, "fr", false) // twice is fine
	wantCodes(t, "Offered without fr", tr.Offered(), "en", "de", "fr-CA")

	// The default comes first, and the rest stay sorted.
	c.code.Store("fr-CA")
	wantCodes(t, "Offered with fr-CA as the default", tr.Offered(), "fr-CA", "de", "en")

	setOffered(t, tr, "fr", true)
	setOffered(t, tr, "fr", true)
	wantCodes(t, "Offered again", tr.Offered(), "fr-CA", "de", "en", "fr")

	if got := tr.Offered()[1]; got != (Locale{Code: "de", NativeName: "name of de"}) {
		t.Errorf("Offered returned %+v, without the stored record", got)
	}

	// The source is a locale like the others when it isn't the default.
	setOffered(t, tr, "en", false)
	wantCodes(t, "Offered without the source", tr.Offered(), "fr-CA", "de", "fr")
	if got := visit(t, tr, "en", "en"); got != "fr-CA" {
		t.Errorf("a visitor asking for the unoffered source got %q", got)
	}
}

// Every way a visitor gets a locale treats one that isn't offered as missing,
// and gives it again at once when it's offered.
func TestOffered_VisitorsNeverGetTheOthers(t *testing.T) {
	tr, _ := offeredSetup(t, release())
	ways := []struct {
		name   string
		get    func() string
		on     string // with every locale offered
		noFR   string // with fr not offered
		noFRCA string // with fr-CA not offered
	}{
		{"cookie", func() string { return visit(t, tr, "fr", "") }, "fr", "en", "fr"},
		{"cookie, then the header", func() string { return visit(t, tr, "fr", "de") }, "fr", "de", "fr"},
		{"cookie, header ignored", func() string { return visit(t, tr, "fr", "de", IgnoreAcceptLanguage()) }, "fr", "en", "fr"},
		{"header, exact", func() string { return visit(t, tr, "", "fr-CA, de;q=0.5") }, "fr-CA", "fr-CA", "fr"},
		{"header, base language", func() string { return visit(t, tr, "", "fr-CH, de;q=0.5") }, "fr", "de", "fr"},
		{"ParseAcceptLanguage, exact", func() string { return tr.ParseAcceptLanguage("fr, de;q=0.5").Code }, "fr", "de", "fr"},
		{"ParseAcceptLanguage, base language", func() string { return tr.ParseAcceptLanguage("fr-CH").Code }, "fr", "en", "fr"},
		{"Match, exact", func() string { return tr.Match("fr-CA").Code }, "fr-CA", "fr-CA", "fr"},
		{"Match, base language", func() string { return tr.Match("fr-CH").Code }, "fr", "en", "fr"},
	}
	check := func(state string, want func(i int) string) {
		t.Helper()
		for i, w := range ways {
			if got := w.get(); got != want(i) {
				t.Errorf("%s: %s gave %q, want %q", state, w.name, got, want(i))
			}
		}
	}
	check("all offered", func(i int) string { return ways[i].on })
	setOffered(t, tr, "fr", false)
	check("fr not offered", func(i int) string { return ways[i].noFR })
	setOffered(t, tr, "fr", true)
	check("fr offered again", func(i int) string { return ways[i].on })
	setOffered(t, tr, "fr-CA", false)
	check("fr-CA not offered", func(i int) string { return ways[i].noFRCA })
}

// A cookie that names a locale that's no longer offered doesn't keep the
// header out of the choice, so the response varies on it.
func TestOffered_Vary(t *testing.T) {
	tr, _ := offeredSetup(t, release())
	setOffered(t, tr, "fr", false)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: "i18n-language", Value: "fr"})
	_, rec := serve(t, tr, req)
	if got := rec.Header().Get("Vary"); got != "Accept-Language" {
		t.Errorf("Vary = %q", got)
	}
}

func TestOffered_CookieRefuses(t *testing.T) {
	tr, c := offeredSetup(t, release())
	setOffered(t, tr, "fr", false)
	_, unknown := tr.Cookie("xx")
	_, err := tr.Cookie("fr")
	if !errors.Is(err, ErrUnknownLocale) {
		t.Fatalf("Cookie = %v, want ErrUnknownLocale", err)
	}
	// Exactly an unknown locale's error, with its own code.
	if got, want := err.(*pubError), unknown.(*pubError); got.K() != want.K() || got.Kind() != want.Kind() ||
		got.Error() != `i18n: unknown locale: "fr"` {
		t.Errorf("Cookie = %v (key %s), want what an unknown locale gives: %v (key %s)", got, got.K(), want, want.K())
	}
	rec := httptest.NewRecorder()
	if err := tr.SetCookie(rec, "fr"); !errors.Is(err, ErrUnknownLocale) {
		t.Errorf("SetCookie = %v, want ErrUnknownLocale", err)
	}
	if got := rec.Result().Cookies(); len(got) != 0 {
		t.Errorf("a refused SetCookie wrote %v", got)
	}
	// As the default it's offered, so it can be chosen.
	c.code.Store("fr")
	if _, err := tr.Cookie("fr"); err != nil {
		t.Errorf("Cookie for the default = %v", err)
	}
	c.code.Store("")
	setOffered(t, tr, "fr", true)
	if ck, err := tr.Cookie("FR"); err != nil || ck.Value != "fr" {
		t.Errorf("Cookie once offered = %v, %v", ck, err)
	}
}

// Staff see and edit a locale that isn't offered as any other.
func TestOffered_StaffSeeEveryLocale(t *testing.T) {
	tr, _ := offeredSetup(t, release("shop.title", "Shop"))
	setOffered(t, tr, "fr", false)

	wantCodes(t, "Locales", tr.Locales(), "de", "en", "fr", "fr-CA")
	wantCodes(t, "Codes", Codes(WithContext(context.Background(), tr, english)), "de", "en", "fr", "fr-CA")
	l, ok := tr.Locale("fr")
	if !ok || l.NativeName != "name of fr" {
		t.Errorf("Locale = %+v, %v", l, ok)
	}
	if err := tr.Set("fr", "shop.title", "Magasin"); err != nil {
		t.Fatal(err)
	}
	if got, err := tr.Search("fr", Query{}); err != nil || len(got) != 1 || got[0].Text != "Magasin" || !got[0].Override {
		t.Errorf("Search = %+v, %v", got, err)
	}
	// A page that shows the locale to staff names it in the context.
	if got := T(WithContext(context.Background(), tr, l), "shop.title"); got != "Magasin" {
		t.Errorf("T = %q", got)
	}
	// Renaming it doesn't offer it, and offering it keeps the edits.
	if err := tr.UpdateLocale(Locale{Code: "fr", NativeName: "French"}); err != nil {
		t.Fatal(err)
	}
	wantCodes(t, "Offered after UpdateLocale", tr.Offered(), "en", "de", "fr-CA")
	setOffered(t, tr, "fr", true)
	if got := T(WithContext(context.Background(), tr, tr.Match("fr")), "shop.title"); got != "Magasin" {
		t.Errorf("T once offered = %q", got)
	}
	if got, err := tr.Reset("fr", "shop.title"); err != nil || got != "Shop" {
		t.Errorf("Reset = %q, %v", got, err)
	}
}

// The mark is about which locale a visitor is given, not about where a text
// comes from: an offered regional locale still falls back to a base language,
// and to a source, that isn't offered.
func TestOffered_FallbackKeepsResolving(t *testing.T) {
	tr, c := offeredSetup(t, release("shop.title", "Shop", "shop.cart", "Cart"))
	c.code.Store("de")
	for _, set := range [][3]string{{"fr", "shop.title", "Magasin"}, {"en", "shop.cart", "Basket"}} {
		if err := tr.Set(set[0], set[1], set[2]); err != nil {
			t.Fatal(err)
		}
	}
	setOffered(t, tr, "fr", false)
	setOffered(t, tr, "en", false)

	l := tr.Match("fr-CA")
	if l.Code != "fr-CA" {
		t.Fatalf("Match = %q", l.Code)
	}
	ctx := WithContext(context.Background(), tr, l)
	if got := T(ctx, "shop.title"); got != "Magasin" {
		t.Errorf("from the base language: %q", got)
	}
	if got := T(ctx, "shop.cart"); got != "Basket" {
		t.Errorf("from the source: %q", got)
	}
	got, err := tr.Search("fr-CA", Query{Prefix: "shop.title"})
	if err != nil || len(got) != 1 || got[0].Text != "Magasin" {
		t.Errorf("Search = %+v, %v", got, err)
	}
}

func TestOffered_Errors(t *testing.T) {
	tr, c := offeredSetup(t, release())
	for _, code := range []string{"xx", "not valid", ""} {
		for _, on := range []bool{true, false} {
			if err := tr.SetOffered(code, on); !errors.Is(err, ErrUnknownLocale) {
				t.Errorf("SetOffered(%q, %v) = %v, want ErrUnknownLocale", code, on, err)
			}
		}
	}

	refused := func(code string) {
		t.Helper()
		err := tr.SetOffered(code, false)
		if !errors.Is(err, ErrDefaultLocale) || errors.Unwrap(err) != ErrDefaultLocale {
			t.Fatalf("SetOffered(%q, false) = %v, want ErrDefaultLocale", code, err)
		}
		pub := err.(*pubError)
		if pub.K() != "errors.i18n.default_locale" || pub.Kind() != "conflict" ||
			pub.T(context.Background()) != code+" is the default locale, so visitors are always given it" ||
			pub.Error() != fmt.Sprintf("i18n: the default locale is always offered: %q", code) {
			t.Errorf("the error is %v, key %s, kind %s, text %q", pub, pub.K(), pub.Kind(), pub.T(context.Background()))
		}
		if got, _ := marks(t, tr); len(got) != 0 {
			t.Errorf("a refused SetOffered left marks %v", got)
		}
	}
	refused("en") // nothing configured: the source
	setOffered(t, tr, "en", true)
	c.code.Store("fr")
	refused("fr")
	c.code.Store("xx") // names no locale: the source again
	refused("en")

	if err := tr.SetOffered("fr", false); err != nil {
		t.Errorf("fr is no longer the default: %v", err)
	}
}

// The configuration can make any locale the default, and visitors always have
// one.
func TestOffered_DefaultCountsAsOffered(t *testing.T) {
	tr, c := offeredSetup(t, release())
	setOffered(t, tr, "fr", false)
	c.code.Store("fr")

	if got := tr.Default().Code; got != "fr" {
		t.Errorf("Default = %q", got)
	}
	wantCodes(t, "Offered", tr.Offered(), "fr", "de", "en", "fr-CA")
	for name, got := range map[string]string{
		"no choice":           visit(t, tr, "", ""),
		"cookie":              visit(t, tr, "fr", "de"),
		"header":              visit(t, tr, "", "fr, de;q=0.5"),
		"Match":               tr.Match("fr").Code,
		"ParseAcceptLanguage": tr.ParseAcceptLanguage("fr-CH, de;q=0.5").Code,
	} {
		if got != "fr" {
			t.Errorf("%s: %q, want the default", name, got)
		}
	}

	// The mark counts again when the default moves on.
	c.code.Store("de")
	wantCodes(t, "Offered after the default moved", tr.Offered(), "de", "en", "fr-CA")
	if got := tr.Match("fr").Code; got != "de" {
		t.Errorf("Match = %q", got)
	}

	// Offering it while it's the default removes the mark for good.
	c.code.Store("fr")
	setOffered(t, tr, "fr", true)
	c.code.Store("de")
	wantCodes(t, "Offered", tr.Offered(), "de", "en", "fr", "fr-CA")

	// Deleting the configured default makes the source the default, so it
	// counts as offered whatever its mark says.
	setOffered(t, tr, "en", false)
	if err := tr.DeleteLocale("de"); err != nil {
		t.Fatal(err)
	}
	wantCodes(t, "Offered with the source as the default", tr.Offered(), "en", "fr", "fr-CA")
	if got := visit(t, tr, "en", "fr"); got != "en" {
		t.Errorf("cookie for the source: %q", got)
	}
}

func TestOffered_DeleteAndCreateLeavesNoMark(t *testing.T) {
	tr, _ := offeredSetup(t, release())
	setOffered(t, tr, "fr", false)
	setOffered(t, tr, "de", false)
	if err := tr.DeleteLocale("fr"); err != nil {
		t.Fatal(err)
	}
	if got, _ := marks(t, tr); !slices.Equal(got, []string{"de"}) {
		t.Errorf("marks after deleting fr = %v, want only de's", got)
	}
	if err := tr.CreateLocale(Locale{Code: "fr"}); err != nil {
		t.Fatal(err)
	}
	wantCodes(t, "Offered", tr.Offered(), "en", "fr", "fr-CA")

	// v0.5.0 deletes a locale without knowing its mark.
	err := tr.db.Update(func(tx *bolt.Tx) error {
		top := tr.top(tx)
		return errors.Join(top.Bucket(bktLocales).Delete([]byte("de")),
			top.DeleteBucket(tr.names("de").text), top.DeleteBucket(tr.names("de").base))
	})
	if err != nil {
		t.Fatal(err)
	}
	wantCodes(t, "Offered with a mark and no locale", tr.Offered(), "en", "fr", "fr-CA")
	if err := tr.CreateLocale(Locale{Code: "de"}); err != nil {
		t.Fatal(err)
	}
	wantCodes(t, "Offered", tr.Offered(), "en", "de", "fr", "fr-CA")
	if got := tr.Match("de").Code; got != "de" {
		t.Errorf("Match = %q", got)
	}
}

// Nothing is stored until a locale is held back, so a store that never uses
// this holds exactly what v0.5.0 writes, and v0.5.0's stores offer every
// locale. The layout version stays, so an older release opens a store with
// marks.
func TestOffered_Layout(t *testing.T) {
	tr, _ := offeredSetup(t, release())
	setOffered(t, tr, "fr", true)
	if _, exists := marks(t, tr); exists {
		t.Error("the bucket exists before anything was held back")
	}
	wantCodes(t, "Offered without the bucket", tr.Offered(), "en", "de", "fr", "fr-CA")

	setOffered(t, tr, "fr", false)
	_ = tr.db.View(func(tx *bolt.Tx) error {
		top := tr.top(tx)
		if v := top.Get(keyVersion); !slices.Equal(v, []byte{1}) {
			t.Errorf("version = %v, which v0.5.0 refuses to open", v)
		}
		if v := top.Bucket([]byte("unoffered")).Get([]byte("fr")); !slices.Equal(v, []byte{1}) {
			t.Errorf("unoffered/fr = %v", v)
		}
		return nil
	})

	// A restart keeps the mark.
	again := newT(t, tr.db, release())
	mustLoad(t, again)
	wantCodes(t, "Offered after a restart", again.Offered(), "en", "de", "fr-CA")
	if got := again.loadWrites.Load(); got != 0 {
		t.Errorf("Load on a store with marks wrote %d records", got)
	}
}

func TestOffered_BeforeLoad(t *testing.T) {
	tr := newT(t, testDB(t), release())
	wantCodes(t, "Offered on an empty store", tr.Offered(), "en")
	if err := tr.SetOffered("fr", false); !errors.Is(err, ErrUnknownLocale) {
		t.Errorf("SetOffered on an empty store = %v", err)
	}
	if err := tr.CreateLocale(Locale{Code: "fr"}); err != nil {
		t.Fatal(err)
	}
	wantCodes(t, "Offered", tr.Offered(), "en", "fr")
}

func TestOffered_StoreFailure(t *testing.T) {
	tr, _ := offeredSetup(t, release())
	setOffered(t, tr, "fr", false)
	tr.db.Close()
	wantCodes(t, "Offered with the store closed", tr.Offered(), "en")
	if err := tr.SetOffered("fr", true); err == nil {
		t.Error("SetOffered with the store closed reported success")
	}
}

func TestOffered_OneReadPerRequest(t *testing.T) {
	tr, _ := offeredSetup(t, release())
	setOffered(t, tr, "fr", false)
	before := tr.db.Stats().TxN
	if got := visit(t, tr, "fr", "fr-CH, fr;q=0.9"); got != "en" {
		t.Errorf("locale = %q", got)
	}
	if n := tr.db.Stats().TxN - before; n != 1 {
		t.Errorf("the middleware opened %d read transactions, want 1", n)
	}
}

// Visitors, staff and the default locale's setting all at once: every answer
// is a whole state, never half of a change.
func TestOffered_Concurrent(t *testing.T) {
	tr, c := offeredSetup(t, release())
	var writers, readers sync.WaitGroup
	done := make(chan struct{})
	writers.Go(func() {
		for i := range 40 {
			if err := tr.SetOffered("fr", i%2 == 0); err != nil {
				t.Errorf("SetOffered: %v", err)
			}
		}
	})
	writers.Go(func() {
		for i := range 40 {
			c.code.Store([]string{"", "de"}[i%2])
			if err := tr.SetOffered("de", i%2 == 0); err != nil && !errors.Is(err, ErrDefaultLocale) {
				t.Errorf("SetOffered: %v", err)
			}
		}
	})
	writers.Go(func() {
		for range 10 {
			if err := tr.DeleteLocale("fr-CA"); err != nil {
				t.Errorf("DeleteLocale: %v", err)
			}
			if err := tr.CreateLocale(Locale{Code: "fr-CA"}); err != nil {
				t.Errorf("CreateLocale: %v", err)
			}
		}
	})
	for range 4 {
		readers.Go(func() {
			for {
				select {
				case <-done:
					return
				default:
				}
				got := codes(tr.Offered())
				if len(got) == 0 || got[0] != "en" && got[0] != "de" {
					t.Errorf("Offered = %v, without the default first", got)
				}
				if rest := got[1:]; !slices.IsSorted(rest) || slices.Contains(rest, got[0]) {
					t.Errorf("Offered = %v", got)
				}
				if l := tr.Match("fr").Code; l != "fr" && l != "en" && l != "de" {
					t.Errorf("Match = %q", l)
				}
				_, _ = tr.Cookie("fr")
				tr.ParseAcceptLanguage("fr-CA, de")
			}
		})
	}
	writers.Wait()
	close(done)
	readers.Wait()
}
