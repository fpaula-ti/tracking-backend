package application

import (
	"crypto/rand"

	identitydomain "github.com/FlavioVilaca/tracking/internal/identity/domain"
)

const personalCodeCharset = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// GeneratePersonalCode returns a 6-char code excluding O/0/I/1 (RN-06.5).
func GeneratePersonalCode() (string, error) {
	b := make([]byte, identitydomain.PersonalCodeLength)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	out := make([]byte, identitydomain.PersonalCodeLength)
	for i := range b {
		out[i] = personalCodeCharset[int(b[i])%len(personalCodeCharset)]
	}
	return string(out), nil
}
