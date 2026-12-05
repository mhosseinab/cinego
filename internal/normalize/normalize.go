// Package normalize folds text for diacritic- and case-insensitive search.
package normalize

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Fold lower-cases s, strips combining marks (Latin accents, Arabic harakat,
// hamza/madda carriers), unifies Arabic and Persian letter variants, and
// collapses every run of non-letter/digit characters into one space.
func Fold(s string) string {
	if f, ok := foldASCII(s); ok {
		return f
	}
	return foldUnicode(s)
}

// foldASCII is the common case: no decomposition is needed, so it is a single
// pass that lower-cases letters and turns anything else into one space. It
// reports false if s has a non-ASCII byte.
func foldASCII(s string) (string, bool) {
	b := make([]byte, 0, len(s))
	space := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 0x80:
			return "", false
		case c >= 'A' && c <= 'Z':
			c += 'a' - 'A'
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
		default:
			space = true
			continue
		}
		if space && len(b) > 0 {
			b = append(b, ' ')
		}
		space = false
		b = append(b, c)
	}
	return string(b), true
}

func foldUnicode(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	space := false
	for _, r := range norm.NFKD.String(s) {
		if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || r == 'ـ' { // tatweel
			continue
		}
		switch r {
		case 'ي', 'ى': // Arabic yeh, alef maksura -> Persian yeh
			r = 'ی'
		case 'ك': // Arabic kaf -> Persian keheh
			r = 'ک'
		case 'ة':
			r = 'ه'
		}
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteRune(unicode.ToLower(r))
			continue
		}
		space = true
	}
	return b.String()
}

// Tokens returns the folded words of s.
func Tokens(s string) []string {
	f := Fold(s)
	if f == "" {
		return nil
	}
	return strings.Split(f, " ")
}
