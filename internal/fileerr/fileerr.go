// Package fileerr is what the packages that read translation files share: the
// limit on a file's size, and i18n's public errors. i18n sets the functions
// that make those when it's initialized, which is before any package that
// imports it runs.
package fileerr

import (
	"bytes"
	"fmt"
	"io"
	"math"
)

// Size returns i18n.ErrFileSize for a file larger than limit bytes.
var Size func(limit int64) error

// Plurals returns i18n.ErrFilePlurals for a file in the language code.
var Plurals func(code string) error

const defaultLimit = 16 << 20

// ReadAll reads a file of at most limit bytes, or 16 MiB when limit is 0, and
// leaves out the byte order mark it may start with. It never reads more than
// one byte past the limit.
func ReadAll(r io.Reader, limit int64) ([]byte, error) {
	if limit <= 0 {
		limit = defaultLimit
	}
	limit = min(limit, math.MaxInt64-1)
	raw, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, fmt.Errorf("i18n: read the translation file: %w", err)
	}
	if int64(len(raw)) > limit {
		return nil, Size(limit)
	}
	return bytes.TrimPrefix(raw, []byte("\ufeff")), nil
}
