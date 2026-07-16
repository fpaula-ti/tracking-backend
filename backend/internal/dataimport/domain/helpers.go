package domain

import "unicode"

const MaxRowsPerRequest = 200

// DigitsOnly normalizes document/plate duplicate checks.
func DigitsOnly(in string) string {
	buf := make([]rune, 0, len(in))
	for _, r := range in {
		if unicode.IsDigit(r) {
			buf = append(buf, r)
		}
	}
	return string(buf)
}
