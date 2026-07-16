package domain

import (
	"context"
	"regexp"
	"strings"

	"github.com/google/uuid"
)

// MaxContractCodeLength mirrors revenue_contracts.code (VARCHAR(40)).
const MaxContractCodeLength = 40

// contractCodePattern accepts uppercase/lowercase letters, digits, hyphen and underscore.
// Tenants already using legacy numbering (e.g. "CTR/2026/001") would need to pick a
// simpler format; this pattern prevents characters that don't render safely in PDFs,
// URLs and CSV exports.
var contractCodePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

// NormalizeContractCode trims whitespace and uppercases the alphabetic portion to
// reduce accidental duplicates that differ only by case. Digits, hyphens and
// underscores pass through. The normalised form is what ends up in the database.
func NormalizeContractCode(raw string) string {
	return strings.ToUpper(strings.TrimSpace(raw))
}

// ValidateContractCode enforces the invariants listed in RN-03.16:
//   - non-empty (NOT NULL at the DB level)
//   - length 1..40
//   - characters from [A-Za-z0-9][A-Za-z0-9_-]*
//
// Uniqueness per (tenant_id, code) is enforced by the DB and surfaced as
// DuplicateContractCodeError by the repository.
func ValidateContractCode(raw string) (string, error) {
	code := NormalizeContractCode(raw)
	if code == "" {
		return "", &ValidationError{Field: "code", Rule: "required", Message: "code is required"}
	}
	if len(code) > MaxContractCodeLength {
		return "", &ValidationError{Field: "code", Rule: "length", Message: "code must have at most 40 characters"}
	}
	if !contractCodePattern.MatchString(code) {
		return "", &ValidationError{Field: "code", Rule: "format", Message: "code must start with a letter or digit and contain only letters, digits, hyphen or underscore"}
	}
	return code, nil
}

// RevenueContractCodeSequencer suggests a unique, deterministic code for a new
// contract within (tenant_id, client_id). The repository implementation uses a
// SELECT ... FOR UPDATE on revenue_contract_code_counters to increment next_seq
// atomically; the resulting code follows the pattern:
//
//	C-<client_slug>-<NNNNN>   (e.g. C-fabrica-sp-00001); five-digit suffix so total length fits VARCHAR(40).
//
// The caller (use case) passes the raw client slug and receives a code that is
// already uppercased+normalised — it can be used as-is (RN-03.16 suggestion flow).
// The operator may overwrite the suggestion on the UI; duplicate writes hit the
// DB unique constraint and surface as DuplicateContractCodeError.
type RevenueContractCodeSequencer interface {
	NextCode(ctx context.Context, tenantID, clientID uuid.UUID, clientSlug string) (string, error)
}
