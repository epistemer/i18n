// Package fileerr lets the packages that read translation files return i18n's
// public errors. i18n sets the functions when it's initialized, which is
// before any package that imports it runs.
package fileerr

// Size returns i18n.ErrFileSize for a file larger than limit bytes.
var Size func(limit int64) error

// Plurals returns i18n.ErrFilePlurals for a file in the language code.
var Plurals func(code string) error
