package core

import (
	"errors"
	"fmt"
	"unicode/utf8"
)

// ErrNotText is returned for input that is not human-readable text.
var ErrNotText = errors.New("not text")

// CheckText reports whether s looks like text that is safe to index. It
// rejects NUL bytes, invalid UTF-8, and text where more than 5% of the
// characters are control characters or U+FFFD (what JSON decoding turns
// invalid bytes into). Without this, a binary file saved as .md was indexed
// and came back as a search result full of garbage.
func CheckText(s string) error {
	if !utf8.ValidString(s) {
		return fmt.Errorf("%w: invalid UTF-8", ErrNotText)
	}
	bad, n := 0, 0
	for _, r := range s {
		n++
		switch {
		case r == 0:
			return fmt.Errorf("%w: contains NUL bytes", ErrNotText)
		case r == utf8.RuneError:
			bad++
		case r < 0x20 && r != '\n' && r != '\r' && r != '\t' && r != '\f' && r != '\v':
			bad++
		case r == 0x7f:
			bad++
		}
	}
	if n > 0 && float64(bad)/float64(n) > 0.05 {
		return fmt.Errorf("%w: %d of %d characters are control or replacement characters", ErrNotText, bad, n)
	}
	return nil
}
