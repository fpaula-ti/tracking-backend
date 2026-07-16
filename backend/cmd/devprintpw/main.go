// Dev-only helper: prints bcrypt of DevPass123! (cost 12) for scripts/dev-seed.sql.
package main

import (
	"fmt"

	"golang.org/x/crypto/bcrypt"

	"github.com/FlavioVilaca/tracking/internal/identity/domain"
)

func main() {
	h, err := bcrypt.GenerateFromPassword([]byte("DevPass123!"), domain.BcryptCost)
	if err != nil {
		panic(err)
	}
	fmt.Print(string(h))
}
