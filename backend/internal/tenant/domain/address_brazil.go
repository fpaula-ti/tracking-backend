package domain

import (
	"strings"
	"unicode"
)

// AddressFieldError describes a single address validation failure for HTTP mapping.
type AddressFieldError struct {
	Field   string
	Message string
}

// BrazilUFSet is the set of valid Brazilian state acronyms (27 UFs).
var BrazilUFSet = map[string]struct{}{
	"AC": {}, "AL": {}, "AP": {}, "AM": {}, "BA": {}, "CE": {}, "DF": {}, "ES": {},
	"GO": {}, "MA": {}, "MT": {}, "MS": {}, "MG": {}, "PA": {}, "PB": {}, "PR": {},
	"PE": {}, "PI": {}, "RJ": {}, "RN": {}, "RS": {}, "RO": {}, "RR": {}, "SC": {},
	"SP": {}, "SE": {}, "TO": {},
}

// ValidateTenantAddress validates city + UF for create/update (ambos obrigatórios).
func ValidateTenantAddress(cityRaw, ufRaw string) []AddressFieldError {
	city := strings.TrimSpace(cityRaw)
	uf := strings.ToUpper(strings.TrimSpace(ufRaw))

	var out []AddressFieldError

	if city == "" {
		out = append(out, AddressFieldError{Field: "address_city", Message: "cidade é obrigatória"})
	} else {
		runes := []rune(city)
		if len(runes) < 2 {
			out = append(out, AddressFieldError{Field: "address_city", Message: "cidade deve ter pelo menos 2 caracteres"})
		} else if len(runes) > 100 {
			out = append(out, AddressFieldError{Field: "address_city", Message: "cidade não pode exceder 100 caracteres"})
		} else {
			hasLetter := false
			for _, r := range runes {
				if unicode.IsLetter(r) {
					hasLetter = true
					break
				}
			}
			if !hasLetter {
				out = append(out, AddressFieldError{Field: "address_city", Message: "indique um nome de cidade válido"})
			}
		}
	}

	if uf == "" {
		out = append(out, AddressFieldError{Field: "address_state", Message: "UF é obrigatória"})
	} else if len(uf) != 2 {
		out = append(out, AddressFieldError{Field: "address_state", Message: "UF deve ter exatamente 2 letras"})
	} else {
		allAZ := true
		for _, r := range uf {
			if r < 'A' || r > 'Z' {
				allAZ = false
				break
			}
		}
		if !allAZ {
			out = append(out, AddressFieldError{Field: "address_state", Message: "UF deve conter apenas letras A–Z"})
		} else if _, ok := BrazilUFSet[uf]; !ok {
			out = append(out, AddressFieldError{Field: "address_state", Message: "UF inválida para o Brasil"})
		}
	}

	return out
}

// IsValidBrazilUF reports whether uf is one of the 27 Brazilian federative units (after trim + upper).
func IsValidBrazilUF(uf string) bool {
	u := strings.ToUpper(strings.TrimSpace(uf))
	if len(u) != 2 {
		return false
	}
	_, ok := BrazilUFSet[u]
	return ok
}
