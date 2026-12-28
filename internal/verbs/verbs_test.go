package verbs

import (
	"fmt"
	"strings"
	"testing"
)

func TestSplit(t *testing.T) {
	for format, want := range map[string]string{
		"":                       "",
		"plain":                  "plain",
		"%d":                     "<%d %[1]d>",
		"%s owes %d%%.":          "<%s %[1]s>| owes |<%d %[2]d>|%%.",
		"%[2]s: %[1]d":           "<%[2]s %[2]s>|: |<%[1]d %[1]d>",
		"%[2]s %s":               "<%[2]s %[2]s>| |<%s %[3]s>",
		"%-08.3f|":               "<%-08.3f %-08.3[1]f>||",
		"%+*.*f":                 "<%+*.*f %+[1]*.[2]*[3]f>",
		"%[3]*.[2]*[1]f":         "<%[3]*.[2]*[1]f %[3]*.[2]*[1]f>",
		"%.f %.*d":               "<%.f %.[1]f>| |<%.*d %.[2]*[3]d>",
		"50% off":                "50|<% o % [1]o>|ff",
		"%5%":                    "%5%",
		"100%":                   "100%",
		"%[x]d %d":               "%[x]d |<%d %[1]d>",
		"%\u00e9 \u2026":         "<%\u00e9 %[1]\u00e9>| \u2026",
		"%9999999d and %d after": "%9999999d and %d after", // fmt gives up there
	} {
		var got []string
		text := ""
		for _, p := range Split(format) {
			text += p.Text
			if p.Args == nil {
				got = append(got, p.Text)
			} else {
				got = append(got, "<"+p.Text+" "+p.Indexed()+">")
			}
		}
		if s := strings.Join(got, "|"); s != want {
			t.Errorf("Split(%q) = %s, want %s", format, s, want)
		}
		if text != format {
			t.Errorf("Split(%q) loses text: %q", format, text)
		}
	}
}

// Indexed directives print what the plain ones do, wherever they are moved.
func FuzzIndexed(f *testing.F) {
	for _, s := range []string{"%d", "%s by %d", "%*.*f %-5s", "%[2]*[1]d %v", "%+.3[2]q%%", "% x%[1]d"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, format string) {
		if Parse(format).Broken {
			return
		}
		var indexed, plain strings.Builder
		for _, p := range Split(format) {
			if p.Args == nil {
				if strings.ContainsAny(p.Text, "[*") {
					return // "%[2]%" and "%*%" print a percent sign, and move the next argument
				}
				continue
			}
			for _, a := range p.Args {
				if a > 5 {
					return
				}
			}
			indexed.WriteString(p.Indexed())
			plain.WriteString(p.Text)
		}
		args := []any{3, 4, 5, 6, 7, 8}
		if sig := Parse(indexed.String()); sig.Broken {
			t.Fatalf("%q can't be read", indexed.String())
		}
		if a, b := fmt.Sprintf(indexed.String()+"%[1]v", args...), fmt.Sprintf(plain.String()+"%[1]v", args...); a != b {
			t.Errorf("%q gives %q, %q gives %q", indexed.String(), a, plain.String(), b)
		}
	})
}
