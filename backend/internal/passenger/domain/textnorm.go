package domain

import "unicode"

// DigitsOnly strips non-digit characters (CPF/matrícula normalisation for dedup and search).
func DigitsOnly(s string) string {
	var b []rune
	for _, r := range s {
		if unicode.IsDigit(r) {
			b = append(b, r)
		}
	}
	return string(b)
}
