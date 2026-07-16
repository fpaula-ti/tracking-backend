package domain

import "unicode"

// ValidateCNPJ validates that s is a properly formatted CNPJ (14 digits, valid check-digits).
// Returns nil if valid, *InvalidCNPJError otherwise.
//
// Algorithm per RN-01.2 and Receita Federal specification:
//   - Must be exactly 14 numeric characters (no formatting characters).
//   - All-identical digits (e.g. "00000000000000") are invalid.
//   - Two check digits verified with the standard weights.
func ValidateCNPJ(s string) error {
	digits, ok := cnpjDigits(s)
	if !ok {
		return &InvalidCNPJError{Value: s}
	}

	// All-same digits are invalid.
	allSame := true
	for i := 1; i < 14; i++ {
		if digits[i] != digits[0] {
			allSame = false
			break
		}
	}
	if allSame {
		return &InvalidCNPJError{Value: s}
	}

	// First check digit.
	w1 := []int{5, 4, 3, 2, 9, 8, 7, 6, 5, 4, 3, 2}
	if !cnpjCheckDigit(digits[:12], w1, digits[12]) {
		return &InvalidCNPJError{Value: s}
	}

	// Second check digit.
	w2 := []int{6, 5, 4, 3, 2, 9, 8, 7, 6, 5, 4, 3, 2}
	if !cnpjCheckDigit(digits[:13], w2, digits[13]) {
		return &InvalidCNPJError{Value: s}
	}

	return nil
}

// cnpjDigits converts s into a slice of 14 digit values [0–9].
// Returns (nil, false) if s is not exactly 14 numeric characters.
func cnpjDigits(s string) ([]int, bool) {
	if len(s) != 14 {
		return nil, false
	}
	d := make([]int, 14)
	for i, r := range s {
		if !unicode.IsDigit(r) {
			return nil, false
		}
		d[i] = int(r - '0')
	}
	return d, true
}

// cnpjCheckDigit verifies that the check digit computed from base using weights equals expected.
func cnpjCheckDigit(base []int, weights []int, expected int) bool {
	sum := 0
	for i, d := range base {
		sum += d * weights[i]
	}
	rem := sum % 11
	var check int
	if rem < 2 {
		check = 0
	} else {
		check = 11 - rem
	}
	return check == expected
}
