# CLDR's plural rules

`plurals.json` is `supplemental/plurals.json` of Unicode's `cldr-core`
[49.1.0](https://www.npmjs.com/package/cldr-core/v/49.1.0), unchanged. `LICENSE`
is that package's license, the Unicode License v3.

To move to a newer CLDR, replace both files with the new release's, name it
here, and run `go generate ./...`. The tests compare the generated rules with
the file's own sample numbers. A language that gains a form makes the
translations saved for it incomplete: they show `Other` for the new form until
someone adds it (ADR 0004), so say so in the changelog.
