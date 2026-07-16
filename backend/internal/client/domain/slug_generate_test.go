package domain

import (
	"strings"
	"testing"
)

func TestMaxClientSlugCharsForSuggestedContractCode(t *testing.T) {
	const prefix = "C-"
	const sep = "-"
	const digits = RevenueContractSuggestedSequenceDigits
	max := MaxClientSlugCharsForSuggestedContractCode()
	slug := strings.Repeat("a", max)
	code := prefix + slug + sep + "99999"
	if len(code) != MaxContractCodeLength {
		t.Fatalf("expected suggested code length %d, got %d for code %q", MaxContractCodeLength, len(code), code)
	}
}

func TestSlugBaseFromClientName_accentAndKebab(t *testing.T) {
	max := MaxClientSlugCharsForSuggestedContractCode()
	got := SlugBaseFromClientName("Fábrica São Paulo", max)
	want := "fabrica-sao-paulo"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestSlugBaseFromClientName_truncatesToMax(t *testing.T) {
	max := MaxClientSlugCharsForSuggestedContractCode()
	long := strings.Repeat("Word", 20) // long ASCII name
	got := SlugBaseFromClientName(long, max)
	if len(got) > max {
		t.Fatalf("len %d > max %d", len(got), max)
	}
}

func TestSlugBaseFromDocumentCNPJ(t *testing.T) {
	max := MaxClientSlugCharsForSuggestedContractCode()
	got := SlugBaseFromDocumentCNPJ("11.222.333/0001-81", max)
	if !strings.HasPrefix(got, "c") {
		t.Fatalf("got %q", got)
	}
}
