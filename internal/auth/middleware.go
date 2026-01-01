package auth

import (
	"context"
	"net/http"
	"strings"
)

// type ContextKey is a custom type for context keys to avoid collisions
// context package in Go uses interface{} as a key type
// so other packages could accidentally use the same key and cause conflicts
type ContextKey string

const UserContextKey ContextKey = "user"

// AuthMiddleware validates JWT token and attaches user info to request context
func AuthMiddleware(jwtSecret string) func(http.Handler) http.Handler {
	// this returns a middleware function - basically a wrapper around http.Handler
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// get token from Authorization header
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" { // if header is missing then reject
				http.Error(w, "Authorization header missing", http.StatusUnauthorized)
				return
			}

			// expected format: "Bearer <token>"
			parts := strings.Split(authHeader, " ")
			if len(parts) != 2 || parts[0] != "Bearer" { // parts[1] is the token
				http.Error(w, "Invalid Authorization header format", http.StatusUnauthorized)
				return // enforce a proper format - reject otherwise
			}

			tokenString := parts[1]

			// validate the token
			claims, err := ValidateToken(tokenString, jwtSecret) // here we get the claims!!
			if err != nil {
				http.Error(w, "Invalid or expired token", http.StatusUnauthorized)
				return
			}

			// attach user info to context
			ctx := context.WithValue(r.Context(), UserContextKey, claims)
			next.ServeHTTP(w, r.WithContext(ctx))
			// here, the key idea is storing user inside the request context
			// entire request lifecycle can access user info from context
			// any handler or middleware after auth can retrieve user from context
		})
	}
}

// RequireRole checks if the authenticated user has one of the required roles
func RequireRole(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// get user from context that is set by AuthMiddleware
			claims, ok := r.Context().Value(UserContextKey).(*Claims)
			if !ok { // if no user data attached then user was not authenticated
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}

			// check if user has required role
			hasRole := false
			for _, role := range roles {
				if claims.Role == role {
					hasRole = true
					break
				}
			}

			if !hasRole { // forbid access if role not sufficient
				http.Error(w, "Forbidden: insufficient permissions", http.StatusForbidden)
				return
			}

			next.ServeHTTP(w, r) // pass to the next handler
		})
	}
}

// GetUserFromContext extracts user claims from request context
func GetUserFromContext(r *http.Request) (*Claims, bool) {
	claims, ok := r.Context().Value(UserContextKey).(*Claims)
	return claims, ok
}

// here, we build a typical auth middleware
// client sends request -> includes JWT token in the header, like Authorization: Bearer <token>
// AuthMiddleware checks the token, validates, decodes claims, stores claims in the request context
// RequireRole checks if user has the required role(s) to access the endpoint
// so inside handlers, I can always call GetUserFromContext - helper type of thing
