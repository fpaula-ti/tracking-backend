package domain

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// RevenueContractSuggestedSequenceDigits is the fixed width of the numeric suffix in
// suggested contract codes "C-{slug}-{NNNNN}" so that the full string fits
// revenue_contracts.code (VARCHAR(40)).
const RevenueContractSuggestedSequenceDigits = 5

var slugNoisePattern = regexp.MustCompile(`[^a-z0-9]+`)

// MaxClientSlugCharsForSuggestedContractCode returns the maximum slug length in the
// suggested-code pattern C-{slug}-{N×5} so the total length never exceeds MaxContractCodeLength.
func MaxClientSlugCharsForSuggestedContractCode() int {
	const prefixLen = 2 // "C-"
	const sepLen = 1    // hyphen before the sequence
	return MaxContractCodeLength - prefixLen - sepLen - RevenueContractSuggestedSequenceDigits
}

// SlugBaseFromClientName derives a kebab-case slug prefix from the display name (option A).
// The result is truncated to maxChars runes (caller should pass MaxClientSlugCharsForSuggestedContractCode
// so suggested contract codes stay within VARCHAR(40)).
func SlugBaseFromClientName(name string, maxChars int) string {
	if maxChars < 2 {
		maxChars = 2
	}
	stripped := strings.TrimSpace(name)
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	stripped, _, _ = transform.String(t, stripped)
	var b strings.Builder
	for _, r := range stripped {
		switch {
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r - 'A' + 'a')
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	s := strings.ToLower(b.String())
	s = slugNoisePattern.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	if utf8.RuneCountInString(s) > maxChars {
		rr := []rune(s)
		if len(rr) > maxChars {
			rr = rr[:maxChars]
		}
		s = strings.TrimRight(string(rr), "-")
	}
	return s
}

// SlugBaseFromDocumentCNPJ builds a short ASCII slug from the 14-digit CNPJ when the name
// does not yield a valid base (min 2 chars). Uses prefix "c" + digits (fits maxChars).
func SlugBaseFromDocumentCNPJ(documentDigits string, maxChars int) string {
	d := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, documentDigits)
	if len(d) < 2 {
		return "client"
	}
	const prefix = "c"
	if maxChars <= len(prefix) {
		return "c"
	}
	room := maxChars - len(prefix)
	if len(d) > room {
		d = d[len(d)-room:]
	}
	return prefix + d
}
