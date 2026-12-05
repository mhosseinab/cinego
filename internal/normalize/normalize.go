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
