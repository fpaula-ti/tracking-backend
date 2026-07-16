package domain

import (
	"fmt"
	"strings"
	"unicode"
)

// NormalizeBrazilPhone validates an optional Brazil contact number and returns
// digits-only storage with country code 55 (e.g. "5511972346639"). Empty input
// returns ("", nil). Aligns with VARCHAR(20) on tenants.phone.
func NormalizeBrazilPhone(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	d := digitsOnly(raw)
	if len(d) > 15 {
		return "", fmt.Errorf("telefone com demasiados dígitos")
	}

	var national string
	switch {
	case strings.HasPrefix(d, "55") && (len(d) == 12 || len(d) == 13):
		national = d[2:]
	case len(d) == 10 || len(d) == 11:
		national = d
	default:
		return "", fmt.Errorf("telefone inválido: use DDD + número (10 ou 11 dígitos) ou prefixo 55")
	}

	if national[0] == '0' || national[1] == '0' {
		return "", fmt.Errorf("telefone inválido: DDD incorreto")
	}

	switch len(national) {
	case 11:
		if national[2] != '9' {
			return "", fmt.Errorf("telefone inválido: celular deve ter 9 após o DDD")
		}
	case 10:
		// fixo: DDD + 8 dígitos
	default:
		return "", fmt.Errorf("telefone inválido")
	}

	out := "55" + national
	if len(out) > 20 {
		return "", fmt.Errorf("telefone excede o limite armazenado")
	}
	return out, nil
}

func digitsOnly(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
