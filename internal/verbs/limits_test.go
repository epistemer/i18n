package verbs

import (
	"strings"
	"testing"
)

// An index without its end takes time by the text's size, not by its square.
func TestParse_ManyOpenBrackets(t *testing.T) {
	for _, s := range []string{strings.Repeat("%[", 2_000_000), "%[1]d" + strings.Repeat("%.[", 2_000_000)} {
		if !Parse(s).Reordered {
			t.Error("an index went unseen")
		}
	}
}
