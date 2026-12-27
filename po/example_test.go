package po_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/epistemer/i18n"
	"github.com/epistemer/i18n/po"
	bolt "go.etcd.io/bbolt"
)

var _ = i18n.Key("example.orders", "Orders")

// An app downloads the texts nobody has translated, and previews the file that
// comes back before it saves it.
func Example() {
	dir, _ := os.MkdirTemp("", "po-example")
	defer os.RemoveAll(dir)
	db, _ := bolt.Open(filepath.Join(dir, "example.db"), 0o600, nil)
	defer db.Close()
	tr := i18n.New(db, i18n.Locale{Code: "en"}, nil)
	_ = tr.Load()
	_ = tr.CreateLocale(i18n.Locale{Code: "fr"})

	f, _ := tr.Export("fr", i18n.Query{Prefix: "example.", Match: i18n.Untranslated})
	f.Exported = time.Time{} // so that this example always prints the same
	var file strings.Builder
	_ = po.Write(&file, f)
	fmt.Println(file.String())

	translated := strings.Replace(file.String(), "msgid \"Orders\"\nmsgstr \"\"", "msgid \"Orders\"\nmsgstr \"Commandes\"", 1)
	back, _ := po.Read(strings.NewReader(translated), 0)
	changes, _ := tr.Preview("fr", back)
	for _, c := range changes {
		fmt.Println(c.Key, c.Kind, c.New.Other)
	}
	// Output:
	// msgid ""
	// msgstr ""
	// "Language: fr\n"
	// "MIME-Version: 1.0\n"
	// "Content-Type: text/plain; charset=UTF-8\n"
	// "Content-Transfer-Encoding: 8bit\n"
	// "Plural-Forms: nplurals=2; plural=(n<=1 ? 0 : 1);\n"
	// "X-Source-Language: en\n"
	//
	// msgctxt "example.orders"
	// msgid "Orders"
	// msgstr ""
	//
	// example.orders added Commandes
}
