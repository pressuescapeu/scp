package handlers

import (
	"api/internal/auth"
	"api/internal/models"
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

// RegisterAuthRoutes registers all authentication routes
func RegisterAuthRoutes(router *mux.Router, db *sql.DB, jwtSecret string) {
	// CORS options handler
	corsOptionsHandler := func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "" {
			origin = "http://localhost:5174" // fallback for missing Origin header
		}
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.WriteHeader(http.StatusOK)
	}

	// set up all authentication endpoints
	// PUBLIC ROUTES - no auth required
	router.HandleFunc("/auth/register", register(db)).Methods("POST")
	router.HandleFunc("/auth/login", login(db, jwtSecret)).Methods("POST")

	// OPTIONS for preflight
	router.HandleFunc("/auth/register", corsOptionsHandler).Methods("OPTIONS")
	router.HandleFunc("/auth/login", corsOptionsHandler).Methods("OPTIONS")

	// PROTECTED ROUTES - requires valid JWT token
	// attach handlers and middleware to routes
	authRouter := router.PathPrefix("/auth").Subrouter()            // so anything under this
	authRouter.Use(auth.AuthMiddleware(jwtSecret))                  // first run middleware to validate token
	authRouter.HandleFunc("/me", getCurrentUser(db)).Methods("GET") // then handle the request
	authRouter.HandleFunc("/create-manager", createManager(db)).Methods("POST") // create manager account

	// OPTIONS for protected routes (before auth middleware)
	authRouter.HandleFunc("/me", corsOptionsHandler).Methods("OPTIONS")
	authRouter.HandleFunc("/create-manager", corsOptionsHandler).Methods("OPTIONS")
}

// register creates a new user account
func register(db *sql.DB) http.HandlerFunc { // for the /auth/register endpoint
	return func(w http.ResponseWriter, r *http.Request) {
		// Set CORS headers for all responses
		w.Header().Set("Access-Control-Allow-Origin", "http://localhost:5174")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Allow-Credentials", "true")

		var req models.RegisterRequest // that's where we parse JSON body
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid request body"})
			return
		}

		// validate input
		if req.Email == "" || req.Password == "" || req.FullName == "" || req.Role == "" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Email, password, full_name, and role are required"})
			return
		}

		// validate email format (basic check)
		if !strings.Contains(req.Email, "@") {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid email format"})
			return
		}

		// Validate password strength - just more than 8 is fine for now
		if len(req.Password) < 8 {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Password must be at least 8 characters"})
			return
		}

		// Validate role
		validRoles := map[string]bool{
			"supplier_owner":   true,
			"supplier_manager": true,
			"supplier_sales":   true,
			"consumer":         true,
		}
		if !validRoles[req.Role] {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid role"})
			return
		}

		// check if email already exists
		var exists bool
		// $1 is the placeholder for req.Email to prevent SQL injection
		err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM users WHERE email = $1)", req.Email).Scan(&exists)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Database error"})
			return
		}
		if exists {
			w.WriteHeader(http.StatusConflict)
			json.NewEncoder(w).Encode(map[string]string{"error": "Email already registered"})
			return
		}

		// hash the password
		hashedPassword, err := auth.HashPassword(req.Password)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Error hashing password"})
			return
		}

		// insert user into database
		var user models.User
		// insert and return the created user (excluding password hash)
		err = db.QueryRow(`
            INSERT INTO users (email, password_hash, full_name, phone, role, status)
            VALUES ($1, $2, $3, $4, $5, 'active')
            RETURNING id, email, full_name, phone, role, status, created_at, updated_at
        `, req.Email, hashedPassword, req.FullName, req.Phone, req.Role).Scan(
			&user.ID, &user.Email, &user.FullName, &user.Phone,
			&user.Role, &user.Status, &user.CreatedAt, &user.UpdatedAt,
		)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to create user"})
			return
		}

		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(user)
	}
}

// login authenticates a user and returns a JWT token
func login(db *sql.DB, jwtSecret string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Set CORS headers for all responses
		w.Header().Set("Access-Control-Allow-Origin", "http://localhost:5174")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Allow-Credentials", "true")

		var req models.LoginRequest // that's where we parse JSON body
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request body", http.StatusBadRequest)
			return
		}

		// validate input
		if req.Email == "" || req.Password == "" {
			http.Error(w, "Email and password are required", http.StatusBadRequest)
			return
		}

		// find user by email
		var user models.User
		// fetch user including password hash from DB
		err := db.QueryRow(`
            SELECT id, email, password_hash, full_name, phone, role, status, created_at, updated_at
            FROM users
            WHERE email = $1 AND is_deleted = false
        `, req.Email).Scan(
			&user.ID, &user.Email, &user.PasswordHash, &user.FullName,
			&user.Phone, &user.Role, &user.Status, &user.CreatedAt, &user.UpdatedAt,
		)
		if err == sql.ErrNoRows {
			http.Error(w, "Invalid email or password", http.StatusUnauthorized)
			return
		}
		if err != nil {
			http.Error(w, "Database error", http.StatusInternalServerError)
			return
		}

		// check if user is active
		if user.Status != "active" {
			http.Error(w, "User account is not active", http.StatusForbidden)
			return
		}

		// verify password
		if !auth.VerifyPassword(user.PasswordHash, req.Password) {
			http.Error(w, "Invalid email or password", http.StatusUnauthorized)
			return
		}
		// update last login time (optional)
		_, err = db.Exec("UPDATE users SET last_login_at = $1 WHERE id = $2", time.Now(), user.ID)
		if err != nil {
			// Log error but don't fail the login
			// In production, use proper logging
		}

		// Generate JWT token
		token, err := auth.GenerateToken(user.ID.String(), user.Email, user.Role, jwtSecret)
		if err != nil {
			http.Error(w, "Failed to generate token", http.StatusInternalServerError)
			return
		}

		// Return token and user info
		response := models.AuthResponse{
			Token: token,
			User:  user,
		}

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(response)
	}
}

// getCurrentUser returns the authenticate user's info
func getCurrentUser(db *sql.DB) http.HandlerFunc { // this is for /auth/me endpoint
	return func(w http.ResponseWriter, r *http.Request) {
		// get user claims from context set by AuthMiddleware
		claims, ok := auth.GetUserFromContext(r)
		if !ok {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		// parse UUID
		userID, err := uuid.Parse(claims.UserID)
		if err != nil {
			http.Error(w, "Invalid user ID", http.StatusBadRequest)
			return
		}

		// fetch user from database
		var user models.User
		err = db.QueryRow(`
            SELECT id, email, full_name, phone, role, status, created_at, updated_at, last_login_at
            FROM users
            WHERE id = $1 AND is_deleted = false
        `, userID).Scan(
			&user.ID, &user.Email, &user.FullName, &user.Phone,
			&user.Role, &user.Status, &user.CreatedAt, &user.UpdatedAt, &user.LastLoginAt,
		)
		if err == sql.ErrNoRows {
			http.Error(w, "User not found", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "Database error", http.StatusInternalServerError)
			return
		}
		// return user info
		json.NewEncoder(w).Encode(user)
	}
}

// createManager creates a new manager account (supplier_owner only)
// Also adds the manager as staff to the owner's supplier
func createManager(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Set CORS headers for all responses
		w.Header().Set("Access-Control-Allow-Origin", "http://localhost:5174")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Allow-Credentials", "true")

		// Get authenticated user
		claims, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}

		// Only supplier_owner can create manager accounts
		if claims.Role != "supplier_owner" {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Only supplier owners can create manager accounts"})
			return
		}

		// Parse request body
		var req models.RegisterRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid request body"})
			return
		}

		// Validate required fields
		if req.Email == "" || req.Password == "" || req.FullName == "" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Email, password, and full_name are required"})
			return
		}

		// Validate email format
		if !strings.Contains(req.Email, "@") {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid email format"})
			return
		}

		// Password strength validation
		if len(req.Password) < 8 {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Password must be at least 8 characters"})
			return
		}

		// Force role to supplier_manager
		req.Role = "supplier_manager"

		// Check if email already exists
		var exists bool
		err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM users WHERE email = $1)", req.Email).Scan(&exists)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Database error"})
			return
		}
		if exists {
			w.WriteHeader(http.StatusConflict)
			json.NewEncoder(w).Encode(map[string]string{"error": "Email already registered"})
			return
		}

		// Get owner's user ID
		ownerID, err := uuid.Parse(claims.UserID)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid user ID"})
			return
		}

		// Get owner's supplier ID
		var supplierID uuid.UUID
		err = db.QueryRow(`
            SELECT id FROM suppliers
            WHERE owner_id = $1 AND is_deleted = false
            LIMIT 1
        `, ownerID).Scan(&supplierID)

		if err != nil {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "You must own a supplier to create manager accounts"})
			return
		}

		// Hash the password
		hashedPassword, err := auth.HashPassword(req.Password)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Error hashing password"})
			return
		}

		// Create manager user account
		var manager models.User
		err = db.QueryRow(`
            INSERT INTO users (email, password_hash, full_name, phone, role, status)
            VALUES ($1, $2, $3, $4, $5, 'active')
            RETURNING id, email, full_name, phone, role, status, created_at, updated_at
        `, req.Email, hashedPassword, req.FullName, req.Phone, req.Role).Scan(
			&manager.ID, &manager.Email, &manager.FullName, &manager.Phone,
			&manager.Role, &manager.Status, &manager.CreatedAt, &manager.UpdatedAt,
		)

		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to create manager account"})
			return
		}

		// Add manager as staff to the owner's supplier
		_, err = db.Exec(`
            INSERT INTO supplier_staff (supplier_id, user_id, created_by, is_active)
            VALUES ($1, $2, $3, true)
        `, supplierID, manager.ID, ownerID)

		if err != nil {
			// If adding staff fails, we should delete the created user to maintain consistency
			db.Exec("DELETE FROM users WHERE id = $1", manager.ID)
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to assign manager to supplier"})
			return
		}

		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(manager)
	}
;}
