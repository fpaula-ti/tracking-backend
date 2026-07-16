package domain

import "strings"

// ParseRequiredBrazilPhone validates a non-empty Brazil contact number and returns
// digits-only storage with country code 55 (e.g. "5511972346639"). Mirrors tenant
// rules (VARCHAR(20)).
func ParseRequiredBrazilPhone(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", &ValidationError{Field: "phone", Rule: "required", Message: "phone is required"}
	}
	d := digitsOnly(raw)
	if len(d) > 15 {
		return "", &ValidationError{Field: "phone", Rule: "invalid", Message: "telefone com demasiados dígitos"}
	}

	var national string
	switch {
	case strings.HasPrefix(d, "55") && (len(d) == 12 || len(d) == 13):
		national = d[2:]
	case len(d) == 10 || len(d) == 11:
		national = d
	default:
		return "", &ValidationError{Field: "phone", Rule: "invalid", Message: "telefone inválido: use DDD + número (10 ou 11 dígitos) ou prefixo 55"}
	}

	if national[0] == '0' || national[1] == '0' {
		return "", &ValidationError{Field: "phone", Rule: "invalid", Message: "telefone inválido: DDD incorreto"}
	}

	switch len(national) {
	case 11:
		if national[2] != '9' {
			return "", &ValidationError{Field: "phone", Rule: "invalid", Message: "telefone inválido: celular deve ter 9 após o DDD"}
		}
	case 10:
		// fixo
	default:
		return "", &ValidationError{Field: "phone", Rule: "invalid", Message: "telefone inválido"}
	}

	out := "55" + national
	if len(out) > 20 {
		return "", &ValidationError{Field: "phone", Rule: "invalid", Message: "telefone excede o limite armazenado"}
	}
	return out, nil
}
