package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// define the st4ructure of our JWT token payload - Claims
type Claims struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
	Role   string `json:"role"`
	jwt.RegisteredClaims
}

// we just used jwt.RegisteredClaims
// those are some standard fields like ExpiresAt, IssuedAt, etc.
// we use those in JWT token generation and validation

// GenerateToken creates a new JWT token for a given user
// jwtSecret will be used to cryptographically sign the token
func GenerateToken(userID, email, role, jwtSecret string) (string, error) {
	// expiration time - 24 hours
	// user will be logged out after 24 hours automatically
	expirationTime := time.Now().Add(24 * time.Hour)

	claims := &Claims{
		UserID: userID,
		Email:  email,
		Role:   role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expirationTime),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}

	// create token with claims
	// use HS256 signing method
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	// sign the token with secret key
	tokenString, err := token.SignedString([]byte(jwtSecret))
	// []byte(jwtSecret) is used because the signing method hmac algorithm requires a byte slice as the key
	if err != nil {
		return "", err
	}

	return tokenString, nil
}

// ValidateToken parses and validates a JWT token string
func ValidateToken(tokenString, jwtSecret string) (*Claims, error) {
	// parse the token, we tell JWT what structs the claims should be mapped to
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		// validate the signing method
		// prevent attackers from sending tokens signed with a different algorithm
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("invalid signing method")
		}
		// we provide the secret key for validation
		return []byte(jwtSecret), nil
	})

	if err != nil {
		return nil, err
	}

	// extract claims in case of valid token
	if claims, ok := token.Claims.(*Claims); ok && token.Valid {
		return claims, nil
	}

	return nil, errors.New("invalid token")
}
