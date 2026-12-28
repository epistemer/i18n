package i18n_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"

	"github.com/epistemer/i18n"
	bolt "go.etcd.io/bbolt"
)

// Keys are package-level variables, declared next to their use with their
// default text in the source language.
var (
	L10nWelcome = i18n.Key("example.welcome", "Welcome")
	L10nHello   = i18n.Key("example.hello", "Hello, %s!")
	L10nBooks   = i18n.Plural("example.books", i18n.Forms{One: "One book", Other: "%d books"})
)

var english = i18n.Locale{Code: "en", NativeName: "English"}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

// newTranslator opens a bbolt file and loads a Translator for the examples.
// An app passes cfgx's Store().DB() instead of opening its own file.
func newTranslator() (*i18n.Translator, func()) {
	dir, err := os.MkdirTemp("", "i18n-example")
	must(err)
	db, err := bolt.Open(filepath.Join(dir, "example.db"), 0o600, nil)
	must(err)
	tr := i18n.New(db, english, nil)
	must(tr.Load())
	return tr, func() { db.Close(); os.RemoveAll(dir) }
}

// Translations are edits stored per locale. The code's text shows wherever
// nobody wrote one.
func Example() {
	tr, done := newTranslator()
	defer done()
	must(tr.CreateLocale(i18n.Locale{Code: "fr", NativeName: "Fran\u00e7ais"}))
	must(tr.Set("fr", "example.welcome", "Bienvenue"))

	ctx := i18n.WithContext(context.Background(), tr, tr.Match("fr"))
	fmt.Println(L10nWelcome.T(ctx))
	fmt.Println(L10nHello.T(ctx, "Sara")) // not translated yet: the code's text
	// Output:
	// Bienvenue
	// Hello, Sara!
}

// A new language stays with the staff who translate it until it's ready.
func ExampleTranslator_SetOffered() {
	tr, done := newTranslator()
	defer done()
	must(tr.CreateLocale(i18n.Locale{Code: "fr", NativeName: "French"}))
	must(tr.SetOffered("fr", false))
	must(tr.Set("fr", "example.welcome", "Bienvenue"))
	fmt.Println(tr.Match("fr-CA").Code, len(tr.Offered())) // a visitor who wants French

	must(tr.SetOffered("fr", true))
	fmt.Println(tr.Match("fr-CA").Code, len(tr.Offered()))
	// Output:
	// en 1
	// fr 2
}

// A text that depends on a count has the forms its language needs. FormsOf
// tells an editor's page which ones to ask a translator for.
func ExamplePlural() {
	tr, done := newTranslator()
	defer done()
	must(tr.CreateLocale(i18n.Locale{Code: "sl", NativeName: "Slovenian"}))
	ctx := i18n.WithContext(context.Background(), tr, tr.Match("sl"))
	fmt.Println(L10nBooks.T(ctx, 1), "/", L10nBooks.T(ctx, 2)) // not translated yet

	for _, f := range i18n.FormsOf("sl") {
		fmt.Println(f.Form, f.Examples)
	}
	must(tr.SetForms("sl", "example.books", i18n.Forms{One: "%d knjiga", Two: "%d knjigi", Few: "%d knjige", Other: "%d knjig"}))
	fmt.Println(L10nBooks.T(ctx, 1), "/", L10nBooks.T(ctx, 2), "/", L10nBooks.T(ctx, 3), "/", L10nBooks.T(ctx, 101))
	// Output:
	// One book / 2 books
	// one [1 101 201]
	// two [2 102 202]
	// few [3 4 103]
	// other [0 5 6 100]
	// 1 knjiga / 2 knjigi / 3 knjige / 101 knjiga
}

// An edit to the source language beats the code too. That's what makes the
// library a white-labeling mechanism. A translation must use the same format
// verbs as the code's text.
func ExampleTranslator_Set() {
	tr, done := newTranslator()
	defer done()
	ctx := i18n.WithContext(context.Background(), tr, tr.Source())

	must(tr.Set("en", "example.welcome", "Welcome to Acme"))
	fmt.Println(L10nWelcome.T(ctx))

	err := tr.Set("en", "example.hello", "Hello, %d!")
	fmt.Println(errors.Is(err, i18n.ErrFormat))
	if pub, ok := err.(interface {
		i18n.TKer
		Kind() string
	}); ok {
		fmt.Println(pub.Kind(), pub.T(ctx))
	}
	// Output:
	// Welcome to Acme
	// true
	// invalid the translation's placeholders must match the original's: %s
}

// Reset removes an edit and returns the text that shows instead.
func ExampleTranslator_Reset() {
	tr, done := newTranslator()
	defer done()
	must(tr.Set("en", "example.welcome", "Welcome to Acme"))

	shown, err := tr.Reset("en", "example.welcome")
	must(err)
	fmt.Println(shown)
	// Output: Welcome
}

// The middleware picks each request's locale: the cookie, then
// Accept-Language, then the default.
func ExampleTranslator_Middleware() {
	tr, done := newTranslator()
	defer done()
	must(tr.CreateLocale(i18n.Locale{Code: "fr"}))
	must(tr.Set("fr", "example.welcome", "Bienvenue"))

	h := tr.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, L10nWelcome.T(r.Context()))
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Language", "fr-CA, en;q=0.5")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	fmt.Println(rec.Body.String())
	// Output: Bienvenue
}

// With records a key's arguments, so a component that takes a Ter can show
// a text that needs them. The text is looked up when the Ter renders.
func ExampleTranslatable_With() {
	tr, done := newTranslator()
	defer done()
	must(tr.CreateLocale(i18n.Locale{Code: "fr"}))
	must(tr.Set("fr", "example.hello", "Bonjour, %s !"))

	greeting := L10nHello.With("Sara") // e.g. components.Reply(w, r).Success(greeting)
	fmt.Println(greeting.T(i18n.WithContext(context.Background(), tr, tr.Source())))
	fmt.Println(greeting.T(i18n.WithContext(context.Background(), tr, tr.Match("fr"))))
	// Output:
	// Hello, Sara!
	// Bonjour, Sara !
}
