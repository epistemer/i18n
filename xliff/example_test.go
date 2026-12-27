package xliff_test

import (
	"fmt"
	"os"
	"strings"

	"github.com/epistemer/i18n"
	"github.com/epistemer/i18n/xliff"
)

// A translator moves a placeholder, and the text that comes back says which
// argument it stands for.
func Example() {
	_ = xliff.Write(os.Stdout, i18n.Translations{Source: "en", Locale: "de", Units: []i18n.Unit{
		{Key: "page.order.delivered", Source: i18n.Forms{Other: "Delivered to %s on %s"}},
	}})

	f, err := xliff.Read(strings.NewReader(`<?xml version="1.0" encoding="UTF-8"?>
<xliff xmlns="urn:oasis:names:tc:xliff:document:2.0" version="2.0" srcLang="en" trgLang="de">
  <file id="i18n">
    <unit id="u1" name="page.order.delivered">
      <segment state="translated">
        <source>Delivered to <ph id="1" equiv="%s" disp="%s"/> on <ph id="2" equiv="%s" disp="%s"/></source>
        <target>Am <ph id="2" equiv="%s" disp="%s"/> an <ph id="1" equiv="%s" disp="%s"/> geliefert</target>
      </segment>
    </unit>
  </file>
</xliff>`), 0)
	fmt.Println(f.Units[0].Text.Other, err)
	// Output:
	// <?xml version="1.0" encoding="UTF-8"?>
	// <xliff xmlns="urn:oasis:names:tc:xliff:document:2.0" version="2.0" srcLang="en" trgLang="de">
	//   <file id="i18n" xml:space="preserve">
	//     <unit id="u1" name="page.order.delivered">
	//       <segment>
	//         <source>Delivered to <ph id="1" equiv="%s" disp="%s"/> on <ph id="2" equiv="%s" disp="%s"/></source>
	//       </segment>
	//     </unit>
	//   </file>
	// </xliff>
	// Am %[2]s an %[1]s geliefert <nil>
}
