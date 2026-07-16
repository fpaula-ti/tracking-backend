package application

import (
	"crypto/rand"
	"math/big"
)

const activationAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// generateRawCode returns a cryptographically random uppercase alphanumeric code
// of the specified length (used for driver personal_code and passenger activation_code).
func generateRawCode(length int) (string, error) {
	alphabetLen := big.NewInt(int64(len(activationAlphabet)))
	b := make([]byte, length)
	for i := range b {
		n, err := rand.Int(rand.Reader, alphabetLen)
		if err != nil {
			return "", err
		}
		b[i] = activationAlphabet[n.Int64()]
	}
	return string(b), nil
}
