package auth

import (
	"golang.org/x/crypto/bcrypt"
)

// HashPassword takes a plaintext password and returns the bcrypt hash of the password
func HashPassword(password string) (string, error) {
	// bcrypt.DefaultCost = 10 (balance of security and performance)
	hashedBytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hashedBytes), nil
}

// VerifyPassword compares a plaintext password with a bcrypt hashed password
// Returns true if they match, false otherwise
func VerifyPassword(hashedPassword, plainPassword string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hashedPassword), []byte(plainPassword))
	return err == nil
}

// we use bcrypt bc computation is expensive, so brute-force are less feasible
// we don't store real passwords, only hashes
