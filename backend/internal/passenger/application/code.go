package application

import (
	"crypto/rand"
	"math/big"
)

// Charset from module 07 skill (RN-07.8) — excludes O, I, 0, 1.
const passengerActivationCharset = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func generatePassengerActivationRawCode(length int) (string, error) {
	n := big.NewInt(int64(len(passengerActivationCharset)))
	b := make([]byte, length)
	for i := range b {
		v, err := rand.Int(rand.Reader, n)
		if err != nil {
			return "", err
		}
		b[i] = passengerActivationCharset[v.Int64()]
	}
	return string(b), nil
}
