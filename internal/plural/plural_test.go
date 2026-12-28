package plural

import (
	"encoding/json"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
)

// cldr reads the numbers CLDR lists as samples of each category: language →
// category → whole numbers. The generator doesn't use them.
func cldr(t *testing.T) map[string]map[string][]uint64 {
	t.Helper()
	raw, err := os.ReadFile("cldr/plurals.json")
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		Supplemental struct {
			Cardinal map[string]map[string]string `json:"plurals-type-cardinal"`
		} `json:"supplemental"`
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string][]uint64{}
	for code, cats := range d.Supplemental.Cardinal {
		out[code] = map[string][]uint64{}
		for key, rule := range cats {
			_, samples, _ := strings.Cut(rule, "@integer")
			samples, _, _ = strings.Cut(samples, "@decimal")
			var ns []uint64
			for _, s := range strings.Split(samples, ",") {
				s = strings.TrimSpace(s)
				// "1c6" is a compact number, such as "1M": not a count's digits.
				if s == "" || s == "\u2026" || strings.Contains(s, "c") {
					continue
				}
				lo, hi, ranged := strings.Cut(s, "~")
				if !ranged {
					hi = lo
				}
				a, err1 := strconv.ParseUint(lo, 10, 64)
				b, err2 := strconv.ParseUint(hi, 10, 64)
				if err1 != nil || err2 != nil {
					t.Fatalf("%s %s: sample %q", code, key, s)
				}
				for n := a; n <= b; n++ {
					ns = append(ns, n)
				}
			}
			out[code][strings.TrimPrefix(key, "pluralRule-count-")] = ns
		}
	}
	return out
}

func TestCLDRSamples(t *testing.T) {
	langs := cldr(t)
	if len(langs) != len(languages) {
		t.Errorf("CLDR has %d languages, the table %d", len(langs), len(languages))
	}
	checked := 0
	for code, cats := range langs {
		r := For(code)
		for cat, ns := range cats {
			// ADR 0004: a form that whole numbers use only at exact millions is
			// part of Other.
			folded := len(ns) > 0
			for _, n := range ns {
				folded = folded && n > 0 && n%1_000_000 == 0
			}
			want := cat
			if folded {
				want = "other"
			}
			for _, n := range ns {
				checked++
				if got := r.Form(n).String(); got != want {
					t.Errorf("%s: %d is %q, want %q", code, n, got, want)
				}
			}
		}
	}
	if checked < 5000 {
		t.Errorf("only %d samples were checked", checked)
	}
}

// Uses is what an editor asks a translator for, so it has to list exactly the
// forms that numbers get, with examples that are right.
func TestUses(t *testing.T) {
	for code := range languages {
		r := For(code)
		seen := map[Form]int{}
		for n := range uint64(1200) {
			seen[r.Form(n)]++
		}
		for _, n := range []uint64{10_000, 20_000, 100_000, 1_000_000, 2_000_000, math.MaxUint64} {
			seen[r.Form(n)] += 2
		}
		if len(seen) != len(r.Uses) {
			t.Errorf("%s: numbers use %v, Uses lists %v", code, seen, r.Uses)
		}
		last := -1
		for _, u := range r.Uses {
			if int(u.Form) <= last {
				t.Errorf("%s: Uses is out of order: %v", code, r.Uses)
			}
			last = int(u.Form)
			if got := seen[u.Form] == 1; got != u.Single {
				t.Errorf("%s %s: Single is %v, and %d numbers use it", code, u.Form, u.Single, seen[u.Form])
			}
			if len(u.Examples) == 0 || len(u.Examples) > 4 {
				t.Errorf("%s %s: examples %v", code, u.Form, u.Examples)
			}
			for _, n := range u.Examples {
				if r.Form(uint64(n)) != u.Form {
					t.Errorf("%s: %d is an example of %s and gets %s", code, n, u.Form, r.Form(uint64(n)))
				}
			}
		}
	}
}

func TestFor(t *testing.T) {
	for code, want := range map[string]string{
		"en-GB":      "en",
		"ar-EG":      "ar",
		"zh-Hant-TW": "zh",
		"pt-BR":      "pt",
		"pt-PT":      "pt-PT",
		"xx":         "und",
		"x-acme":     "und",
		"":           "und",
	} {
		if For(code) != languages[want] {
			t.Errorf("For(%q) isn't %s's", code, want)
		}
	}
	// Brazil counts 0 as one, Portugal doesn't.
	if For("pt-BR").Form(0) != One || For("pt-PT").Form(0) != Other {
		t.Error("pt-BR and pt-PT must differ at 0")
	}
}
