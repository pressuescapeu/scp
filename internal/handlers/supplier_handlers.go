package handlers

import (
	"api/internal/auth"
	"api/internal/models"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

// RegisterSupplierRoutes registers all supplier-related routes
func RegisterSupplierRoutes(router *mux.Router, db *sql.DB, jwtSecret string) {
	supplierRouter := router.PathPrefix("/suppliers").Subrouter()

	// CORS middleware for handling OPTIONS requests globally
	corsMiddleware := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == "OPTIONS" {
				origin := r.Header.Get("Origin")
				if origin == "" {
					origin = "http://localhost:5174" // fallback for missing Origin header
				}
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.WriteHeader(http.StatusOK)
				return
			}
			next.ServeHTTP(w, r)
		})
	}

	// Apply CORS middleware before authentication
	supplierRouter.Use(corsMiddleware)

	// all routes below require authentication
	supplierRouter.Use(auth.AuthMiddleware(jwtSecret))

	// Supplier CRUD operations
	supplierRouter.HandleFunc("", createSupplier(db)).Methods("POST")
	supplierRouter.HandleFunc("", listSuppliers(db)).Methods("GET")
	supplierRouter.HandleFunc("/{id}", getSupplier(db)).Methods("GET")
	supplierRouter.HandleFunc("/{id}", updateSupplier(db)).Methods("PUT")
	supplierRouter.HandleFunc("/{id}", deleteSupplier(db)).Methods("DELETE")

	// Staff management
	supplierRouter.HandleFunc("/{id}/staff", addStaff(db)).Methods("POST")
	supplierRouter.HandleFunc("/{id}/staff", listStaff(db)).Methods("GET")
	supplierRouter.HandleFunc("/{id}/staff/{user_id}", removeStaff(db)).Methods("DELETE")
}

// createSupplier creates a new supplier company
// Only users with role "supplier_owner" can create suppliers
func createSupplier(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Get authenticated user from context
		claims, ok := auth.GetUserFromContext(r)
		if !ok {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		// Verify user has supplier_owner role
		if claims.Role != "supplier_owner" {
			http.Error(w, "Only supplier owners can create suppliers", http.StatusForbidden)
			return
		}

		// Parse request body
		var req models.CreateSupplierRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request body", http.StatusBadRequest)
			return
		}

		// Validate required fields
		if req.CompanyName == "" {
			http.Error(w, "Company name is required", http.StatusBadRequest)
			return
		}

		// Validate email format if provided
		if req.Email != "" && !strings.Contains(req.Email, "@") {
			http.Error(w, "Invalid email format", http.StatusBadRequest)
			return
		}

		// Parse owner UUID
		ownerID, err := uuid.Parse(claims.UserID)
		if err != nil {
			http.Error(w, "Invalid user ID", http.StatusBadRequest)
			return
		}

		// Check if user already owns a supplier
		var existingSupplierID uuid.UUID
		err = db.QueryRow(`
            SELECT id FROM suppliers 
            WHERE owner_id = $1 AND is_deleted = false
        `, ownerID).Scan(&existingSupplierID)

		if err != sql.ErrNoRows {
			if err == nil {
				http.Error(w, "You already own a supplier company", http.StatusConflict)
				return
			}
			http.Error(w, "Database error", http.StatusInternalServerError)
			return
		}

		// Check if company name already exists
		var existingCompanyID uuid.UUID
		err = db.QueryRow(`
            SELECT id FROM suppliers 
            WHERE company_name = $1 AND is_deleted = false
        `, req.CompanyName).Scan(&existingCompanyID)

		if err != sql.ErrNoRows {
			if err == nil {
				http.Error(w, "Company name already exists", http.StatusConflict)
				return
			}
			http.Error(w, "Database error", http.StatusInternalServerError)
			return
		}

		// Insert supplier into database
		var supplier models.Supplier
		err = db.QueryRow(`
            INSERT INTO suppliers (
                owner_id, company_name, business_registration_number, tax_id,
                address, city, country, postal_code, phone, email, website, description, status
            ) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, 'active')
            RETURNING id, owner_id, company_name, business_registration_number, tax_id,
                address, city, country, postal_code, phone, email, website, description,
                status, created_at, updated_at, is_deleted
        `,
			ownerID, req.CompanyName, req.BusinessRegistrationNumber, req.TaxID,
			req.Address, req.City, req.Country, req.PostalCode, req.Phone,
			req.Email, req.Website, req.Description,
		).Scan(
			&supplier.ID, &supplier.OwnerID, &supplier.CompanyName, &supplier.BusinessRegistrationNumber,
			&supplier.TaxID, &supplier.Address, &supplier.City, &supplier.Country, &supplier.PostalCode,
			&supplier.Phone, &supplier.Email, &supplier.Website, &supplier.Description,
			&supplier.Status, &supplier.CreatedAt, &supplier.UpdatedAt, &supplier.IsDeleted,
		)

		if err != nil {
			http.Error(w, "Failed to create supplier", http.StatusInternalServerError)
			return
		}

		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(supplier)
	}
}

	func listSuppliers(db *sql.DB) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			// Get authenticated user
			claims, ok := auth.GetUserFromContext(r)
			if !ok {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}

			fmt.Printf("[BACKEND DEBUG] listSuppliers called by user: %s (role: %s)\n", claims.Email, claims.Role)

			var rows *sql.Rows
			var err error

			// If user is supplier_owner, show their supplier
			// If user is staff, show their supplier
			// If user is consumer, show suppliers they have links with
			if claims.Role == "supplier_owner" {
				ownerID, _ := uuid.Parse(claims.UserID)
				fmt.Printf("[BACKEND DEBUG] Querying for supplier_owner with owner_id: %s\n", ownerID)
				rows, err = db.Query(`
	                SELECT s.id, s.owner_id, s.company_name, COALESCE(s.business_registration_number, ''),
	                    COALESCE(s.tax_id, ''), COALESCE(s.address, ''), COALESCE(s.city, ''),
	                    COALESCE(s.country, ''), COALESCE(s.postal_code, ''), COALESCE(s.phone, ''),
	                    COALESCE(s.email, ''), COALESCE(s.website, ''), COALESCE(s.description, ''),
	                    s.status, s.created_at, s.updated_at, s.is_deleted, s.deleted_at,
	                    u.email as owner_email, u.full_name as owner_full_name
	                FROM suppliers s
	                JOIN users u ON s.owner_id = u.id
	                WHERE s.owner_id = $1 AND s.is_deleted = false
	            `, ownerID)
			} else if claims.Role == "supplier_manager" || claims.Role == "supplier_sales" {
				userID, _ := uuid.Parse(claims.UserID)
				fmt.Printf("[BACKEND DEBUG] Querying for supplier staff with user_id: %s\n", userID)
				rows, err = db.Query(`
	                SELECT s.id, s.owner_id, s.company_name, COALESCE(s.business_registration_number, ''),
	                    COALESCE(s.tax_id, ''), COALESCE(s.address, ''), COALESCE(s.city, ''),
	                    COALESCE(s.country, ''), COALESCE(s.postal_code, ''), COALESCE(s.phone, ''),
	                    COALESCE(s.email, ''), COALESCE(s.website, ''), COALESCE(s.description, ''),
	                    s.status, s.created_at, s.updated_at, s.is_deleted, s.deleted_at,
	                    u.email as owner_email, u.full_name as owner_full_name
	                FROM suppliers s
	                JOIN users u ON s.owner_id = u.id
	                JOIN supplier_staff ss ON ss.supplier_id = s.id
	                WHERE ss.user_id = $1 AND ss.is_active = true AND s.is_deleted = false
	            `, userID)
			} else {
				// Consumer - show suppliers with accepted links
				userID, _ := uuid.Parse(claims.UserID)
				fmt.Printf("[BACKEND DEBUG] Querying for consumer with user_id: %s\n", userID)
				rows, err = db.Query(`
	                SELECT s.id, s.owner_id, s.company_name, COALESCE(s.business_registration_number, ''),
	                    COALESCE(s.tax_id, ''), COALESCE(s.address, ''), COALESCE(s.city, ''),
	                    COALESCE(s.country, ''), COALESCE(s.postal_code, ''), COALESCE(s.phone, ''),
	                    COALESCE(s.email, ''), COALESCE(s.website, ''), COALESCE(s.description, ''),
	                    s.status, s.created_at, s.updated_at, s.is_deleted, s.deleted_at,
	                    u.email as owner_email, u.full_name as owner_full_name
	                FROM suppliers s
	                JOIN users u ON s.owner_id = u.id
	                JOIN consumers c ON c.user_id = $1
	                JOIN links l ON l.supplier_id = s.id AND l.consumer_id = c.id
	                WHERE l.status = 'accepted' AND s.is_deleted = false
	            `, userID)
			}

			if err != nil {
				fmt.Printf("[BACKEND DEBUG] Database query error: %v\n", err)
				http.Error(w, "Failed to fetch suppliers", http.StatusInternalServerError)
				return
			}
			defer rows.Close()

			suppliers := []models.SupplierWithOwner{}
			for rows.Next() {
				var s models.SupplierWithOwner
				err := rows.Scan(
					&s.ID, &s.OwnerID, &s.CompanyName, &s.BusinessRegistrationNumber, &s.TaxID,
					&s.Address, &s.City, &s.Country, &s.PostalCode, &s.Phone, &s.Email,
					&s.Website, &s.Description, &s.Status, &s.CreatedAt, &s.UpdatedAt,
					&s.IsDeleted, &s.DeletedAt, &s.OwnerEmail, &s.OwnerFullName,
				)
				if err != nil {
					fmt.Printf("[BACKEND DEBUG] Row scan error: %v\n", err)
					http.Error(w, "Failed to scan supplier", http.StatusInternalServerError)
					return
				}
				suppliers = append(suppliers, s)
			}

			fmt.Printf("[BACKEND DEBUG] Returning %d suppliers\n", len(suppliers))
			json.NewEncoder(w).Encode(suppliers)
		}
	}

// getSupplier returns a single supplier by ID
func getSupplier(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Get authenticated user
		claims, ok := auth.GetUserFromContext(r)
		if !ok {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		// Get supplier ID from URL
		vars := mux.Vars(r)
		supplierID, err := uuid.Parse(vars["id"])
		if err != nil {
			http.Error(w, "Invalid supplier ID", http.StatusBadRequest)
			return
		}

		userID, _ := uuid.Parse(claims.UserID)

		// Check if user has access to this supplier
		var hasAccess bool
		if claims.Role == "supplier_owner" {
			// Check if user owns this supplier
			err = db.QueryRow(`
                SELECT EXISTS(SELECT 1 FROM suppliers WHERE id = $1 AND owner_id = $2 AND is_deleted = false)
            `, supplierID, userID).Scan(&hasAccess)
		} else if claims.Role == "supplier_manager" || claims.Role == "supplier_sales" {
			// Check if user is staff at this supplier
			err = db.QueryRow(`
                SELECT EXISTS(
                    SELECT 1 FROM supplier_staff 
                    WHERE supplier_id = $1 AND user_id = $2 AND is_active = true
                )
            `, supplierID, userID).Scan(&hasAccess)
		} else if claims.Role == "consumer" {
			// Check if consumer has accepted link with this supplier
			err = db.QueryRow(`
                SELECT EXISTS(
                    SELECT 1 FROM links l
                    JOIN consumers c ON l.consumer_id = c.id
                    WHERE l.supplier_id = $1 AND c.user_id = $2 AND l.status = 'accepted'
                )
            `, supplierID, userID).Scan(&hasAccess)
		}

		if err != nil {
			http.Error(w, "Database error", http.StatusInternalServerError)
			return
		}

		if !hasAccess {
			http.Error(w, "Forbidden: You don't have access to this supplier", http.StatusForbidden)
			return
		}

		// Fetch supplier details
		var supplier models.SupplierWithOwner
		err = db.QueryRow(`
            SELECT s.id, s.owner_id, s.company_name, COALESCE(s.business_registration_number, ''),
                COALESCE(s.tax_id, ''), COALESCE(s.address, ''), COALESCE(s.city, ''),
                COALESCE(s.country, ''), COALESCE(s.postal_code, ''), COALESCE(s.phone, ''),
                COALESCE(s.email, ''), COALESCE(s.website, ''), COALESCE(s.description, ''),
                s.status, s.created_at, s.updated_at, s.is_deleted, s.deleted_at,
                u.email as owner_email, u.full_name as owner_full_name
            FROM suppliers s
            JOIN users u ON s.owner_id = u.id
            WHERE s.id = $1 AND s.is_deleted = false
        `, supplierID).Scan(
			&supplier.ID, &supplier.OwnerID, &supplier.CompanyName, &supplier.BusinessRegistrationNumber,
			&supplier.TaxID, &supplier.Address, &supplier.City, &supplier.Country, &supplier.PostalCode,
			&supplier.Phone, &supplier.Email, &supplier.Website, &supplier.Description,
			&supplier.Status, &supplier.CreatedAt, &supplier.UpdatedAt, &supplier.IsDeleted, &supplier.DeletedAt,
			&supplier.OwnerEmail, &supplier.OwnerFullName,
		)

		if err == sql.ErrNoRows {
			http.Error(w, "Supplier not found", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "Database error", http.StatusInternalServerError)
			return
		}

		json.NewEncoder(w).Encode(supplier)
	}
}

// updateSupplier updates a supplier's information
// Only the owner can update
func updateSupplier(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// get authenticated user
		claims, ok := auth.GetUserFromContext(r)
		if !ok {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		// only supplier_owner can update
		if claims.Role != "supplier_owner" {
			http.Error(w, "Only supplier owners can update supplier information", http.StatusForbidden)
			return
		}

		// get supplier ID from URL
		vars := mux.Vars(r)
		supplierID, err := uuid.Parse(vars["id"])
		if err != nil {
			http.Error(w, "Invalid supplier ID", http.StatusBadRequest)
			return
		}

		userID, _ := uuid.Parse(claims.UserID)

		// verify user owns this supplier
		var ownerID uuid.UUID
		err = db.QueryRow(`
            SELECT owner_id FROM suppliers WHERE id = $1 AND is_deleted = false
        `, supplierID).Scan(&ownerID)

		if err == sql.ErrNoRows {
			http.Error(w, "Supplier not found", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "Database error", http.StatusInternalServerError)
			return
		}

		if ownerID != userID {
			http.Error(w, "Forbidden: You don't own this supplier", http.StatusForbidden)
			return
		}

		// parse request body
		var req models.UpdateSupplierRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request body", http.StatusBadRequest)
			return
		}

		// build dynamic UPDATE query (only update provided fields)
		sets := []string{}
		args := []interface{}{}
		i := 1

		if req.CompanyName != "" {
			sets = append(sets, fmt.Sprintf("company_name = $%d", i))
			args = append(args, req.CompanyName)
			i++
		}
		if req.BusinessRegistrationNumber != "" {
			sets = append(sets, fmt.Sprintf("business_registration_number = $%d", i))
			args = append(args, req.BusinessRegistrationNumber)
			i++
		}
		if req.TaxID != "" {
			sets = append(sets, fmt.Sprintf("tax_id = $%d", i))
			args = append(args, req.TaxID)
			i++
		}
		if req.Address != "" {
			sets = append(sets, fmt.Sprintf("address = $%d", i))
			args = append(args, req.Address)
			i++
		}
		if req.City != "" {
			sets = append(sets, fmt.Sprintf("city = $%d", i))
			args = append(args, req.City)
			i++
		}
		if req.Country != "" {
			sets = append(sets, fmt.Sprintf("country = $%d", i))
			args = append(args, req.Country)
			i++
		}
		if req.PostalCode != "" {
			sets = append(sets, fmt.Sprintf("postal_code = $%d", i))
			args = append(args, req.PostalCode)
			i++
		}
		if req.Phone != "" {
			sets = append(sets, fmt.Sprintf("phone = $%d", i))
			args = append(args, req.Phone)
			i++
		}
		if req.Email != "" {
			sets = append(sets, fmt.Sprintf("email = $%d", i))
			args = append(args, req.Email)
			i++
		}
		if req.Website != "" {
			sets = append(sets, fmt.Sprintf("website = $%d", i))
			args = append(args, req.Website)
			i++
		}
		if req.Description != "" {
			sets = append(sets, fmt.Sprintf("description = $%d", i))
			args = append(args, req.Description)
			i++
		}
		if req.Status != "" {
			sets = append(sets, fmt.Sprintf("status = $%d", i))
			args = append(args, req.Status)
			i++
		}

		// check if there are any fields to update
		if len(sets) == 0 {
			http.Error(w, "No fields to update", http.StatusBadRequest)
			return
		}

		// construct final query with WHERE clause
		query := "UPDATE suppliers SET " + strings.Join(sets, ", ") + fmt.Sprintf(", updated_at = NOW() WHERE id = $%d", i)
		args = append(args, supplierID)

		// execute update
		result, err := db.Exec(query, args...)
		if err != nil {
			http.Error(w, "Failed to update supplier", http.StatusInternalServerError)
			return
		}

		rowsAffected, _ := result.RowsAffected()
		if rowsAffected == 0 {
			http.Error(w, "No changes made", http.StatusBadRequest)
			return
		}

		// fetch updated supplier
		var supplier models.SupplierWithOwner
		err = db.QueryRow(`
            SELECT s.id, s.owner_id, s.company_name, COALESCE(s.business_registration_number, ''),
                COALESCE(s.tax_id, ''), COALESCE(s.address, ''), COALESCE(s.city, ''),
                COALESCE(s.country, ''), COALESCE(s.postal_code, ''), COALESCE(s.phone, ''),
                COALESCE(s.email, ''), COALESCE(s.website, ''), COALESCE(s.description, ''),
                s.status, s.created_at, s.updated_at, s.is_deleted, s.deleted_at,
                u.email as owner_email, u.full_name as owner_full_name
            FROM suppliers s
            JOIN users u ON s.owner_id = u.id
            WHERE s.id = $1
        `, supplierID).Scan(
			&supplier.ID, &supplier.OwnerID, &supplier.CompanyName, &supplier.BusinessRegistrationNumber,
			&supplier.TaxID, &supplier.Address, &supplier.City, &supplier.Country, &supplier.PostalCode,
			&supplier.Phone, &supplier.Email, &supplier.Website, &supplier.Description,
			&supplier.Status, &supplier.CreatedAt, &supplier.UpdatedAt, &supplier.IsDeleted, &supplier.DeletedAt,
			&supplier.OwnerEmail, &supplier.OwnerFullName,
		)

		if err != nil {
			http.Error(w, "Failed to fetch updated supplier", http.StatusInternalServerError)
			return
		}

		json.NewEncoder(w).Encode(supplier)
	}
}

// deleteSupplier soft-deletes a supplier (deactivates account)
// Only owner can delete
func deleteSupplier(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Get authenticated user
		claims, ok := auth.GetUserFromContext(r)
		if !ok {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		// Only supplier_owner can delete
		if claims.Role != "supplier_owner" {
			http.Error(w, "Only supplier owners can delete suppliers", http.StatusForbidden)
			return
		}

		// Get supplier ID from URL
		vars := mux.Vars(r)
		supplierID, err := uuid.Parse(vars["id"])
		if err != nil {
			http.Error(w, "Invalid supplier ID", http.StatusBadRequest)
			return
		}

		userID, _ := uuid.Parse(claims.UserID)

		// Verify user owns this supplier
		var ownerID uuid.UUID
		err = db.QueryRow(`
            SELECT owner_id FROM suppliers WHERE id = $1 AND is_deleted = false
        `, supplierID).Scan(&ownerID)

		if err == sql.ErrNoRows {
			http.Error(w, "Supplier not found", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "Database error", http.StatusInternalServerError)
			return
		}

		if ownerID != userID {
			http.Error(w, "Forbidden: You don't own this supplier", http.StatusForbidden)
			return
		}

		// Soft delete: set is_deleted = true, deleted_at = now, status = inactive
		result, err := db.Exec(`
            UPDATE suppliers 
            SET is_deleted = true, deleted_at = CURRENT_TIMESTAMP, status = 'inactive'
            WHERE id = $1
        `, supplierID)

		if err != nil {
			http.Error(w, "Failed to delete supplier", http.StatusInternalServerError)
			return
		}

		rowsAffected, _ := result.RowsAffected()
		if rowsAffected == 0 {
			http.Error(w, "Supplier not found", http.StatusNotFound)
			return
		}

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Supplier account deactivated successfully",
		})
	}
}

// addStaff adds a manager or sales rep to a supplier
// Only owner can add staff
func addStaff(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Get authenticated user
		claims, ok := auth.GetUserFromContext(r)
		if !ok {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		// Only supplier_owner can add staff
		if claims.Role != "supplier_owner" {
			http.Error(w, "Only supplier owners can add staff", http.StatusForbidden)
			return
		}

		// Get supplier ID from URL
		vars := mux.Vars(r)
		supplierID, err := uuid.Parse(vars["id"])
		if err != nil {
			http.Error(w, "Invalid supplier ID", http.StatusBadRequest)
			return
		}

		ownerID, _ := uuid.Parse(claims.UserID)

		// Verify user owns this supplier
		var dbOwnerID uuid.UUID
		err = db.QueryRow(`
            SELECT owner_id FROM suppliers WHERE id = $1 AND is_deleted = false
        `, supplierID).Scan(&dbOwnerID)

		if err == sql.ErrNoRows {
			http.Error(w, "Supplier not found", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "Database error", http.StatusInternalServerError)
			return
		}

		if dbOwnerID != ownerID {
			http.Error(w, "Forbidden: You don't own this supplier", http.StatusForbidden)
			return
		}

		// Parse request body
		var req models.AddStaffRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request body", http.StatusBadRequest)
			return
		}

		if req.UserEmail == "" {
			http.Error(w, "User email is required", http.StatusBadRequest)
			return
		}

		// Find user by email
		var staffUser struct {
			ID     uuid.UUID
			Role   string
			Status string
		}
		err = db.QueryRow(`
            SELECT id, role, status FROM users 
            WHERE email = $1 AND is_deleted = false
        `, req.UserEmail).Scan(&staffUser.ID, &staffUser.Role, &staffUser.Status)

		if err == sql.ErrNoRows {
			http.Error(w, "User not found", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "Database error", http.StatusInternalServerError)
			return
		}

		// Verify user has appropriate role
		if staffUser.Role != "supplier_manager" && staffUser.Role != "supplier_sales" {
			http.Error(w, "User must have supplier_manager or supplier_sales role", http.StatusBadRequest)
			return
		}

		// Verify user is active
		if staffUser.Status != "active" {
			http.Error(w, "User account is not active", http.StatusBadRequest)
			return
		}

		// Check if user is already staff at this supplier
		var existingStaffID uuid.UUID
		err = db.QueryRow(`
            SELECT id FROM supplier_staff 
            WHERE supplier_id = $1 AND user_id = $2
        `, supplierID, staffUser.ID).Scan(&existingStaffID)

		if err != sql.ErrNoRows {
			if err == nil {
				http.Error(w, "User is already staff at this supplier", http.StatusConflict)
				return
			}
			http.Error(w, "Database error", http.StatusInternalServerError)
			return
		}

		// Add staff member
		var staffMember models.SupplierStaff
		err = db.QueryRow(`
            INSERT INTO supplier_staff (supplier_id, user_id, created_by, is_active)
            VALUES ($1, $2, $3, true)
            RETURNING id, supplier_id, user_id, created_by, created_at, is_active
        `, supplierID, staffUser.ID, ownerID).Scan(
			&staffMember.ID, &staffMember.SupplierID, &staffMember.UserID,
			&staffMember.CreatedBy, &staffMember.CreatedAt, &staffMember.IsActive,
		)

		if err != nil {
			http.Error(w, "Failed to add staff member", http.StatusInternalServerError)
			return
		}

		// Fetch user details to include in response
		staffMember.UserEmail = req.UserEmail
		err = db.QueryRow(`
            SELECT full_name, role FROM users WHERE id = $1
        `, staffUser.ID).Scan(&staffMember.UserFullName, &staffMember.UserRole)

		if err != nil {
			// Still return success even if we can't fetch details
			staffMember.UserFullName = ""
			staffMember.UserRole = staffUser.Role
		}

		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(staffMember)
	}
}

	func listStaff(db *sql.DB) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			// Get authenticated user
			claims, ok := auth.GetUserFromContext(r)
			if !ok {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}

			// Get supplier ID from URL
			vars := mux.Vars(r)
			supplierID, err := uuid.Parse(vars["id"])
			fmt.Printf("[BACKEND DEBUG] listStaff called by user: %s (role: %s) for supplier: %s\n", claims.Email, claims.Role, supplierID.String())
			if err != nil {
				http.Error(w, "Invalid supplier ID", http.StatusBadRequest)
				return
			}

			userID, _ := uuid.Parse(claims.UserID)

			// Check if user has access to view staff
			var hasAccess bool
			if claims.Role == "supplier_owner" {
				// Check if user owns this supplier
				err = db.QueryRow(`
	                SELECT EXISTS(SELECT 1 FROM suppliers WHERE id = $1 AND owner_id = $2)
	            `, supplierID, userID).Scan(&hasAccess)
			} else if claims.Role == "supplier_manager" || claims.Role == "supplier_sales" {
				// Check if user is staff at this supplier
				err = db.QueryRow(`
	                SELECT EXISTS(
	                    SELECT 1 FROM supplier_staff
	                    WHERE supplier_id = $1 AND user_id = $2 AND is_active = true
	                )
	            `, supplierID, userID).Scan(&hasAccess)
			}

			if err != nil {
				fmt.Printf("[BACKEND DEBUG] Access check error: %v\n", err)
				http.Error(w, "Database error", http.StatusInternalServerError)
				return
			}

			fmt.Printf("[BACKEND DEBUG] User has access: %t\n", hasAccess)
			if !hasAccess {
				http.Error(w, "Forbidden: You don't have access to this supplier's staff", http.StatusForbidden)
				return
			}

			// Fetch all staff members
			fmt.Printf("[BACKEND DEBUG] Fetching staff for supplier: %s\n", supplierID.String())
			rows, err := db.Query(`
	            SELECT ss.id, ss.supplier_id, ss.user_id, ss.created_by, ss.created_at, ss.is_active,
	                u.email, u.full_name, u.role
	            FROM supplier_staff ss
	            JOIN users u ON ss.user_id = u.id
	            WHERE ss.supplier_id = $1
	            ORDER BY ss.created_at DESC
	        `, supplierID)

			if err != nil {
				fmt.Printf("[BACKEND DEBUG] Staff query error: %v\n", err)
				http.Error(w, "Failed to fetch staff", http.StatusInternalServerError)
				return
			}
			defer rows.Close()

			staff := []models.SupplierStaff{}
			for rows.Next() {
				var s models.SupplierStaff
				err := rows.Scan(
					&s.ID, &s.SupplierID, &s.UserID, &s.CreatedBy, &s.CreatedAt, &s.IsActive,
					&s.UserEmail, &s.UserFullName, &s.UserRole,
				)
				if err != nil {
					fmt.Printf("[BACKEND DEBUG] Staff scan error: %v\n", err)
					http.Error(w, "Failed to scan staff member", http.StatusInternalServerError)
					return
				}
				staff = append(staff, s)
			}

			fmt.Printf("[BACKEND DEBUG] Returning %d staff members\n", len(staff))
			json.NewEncoder(w).Encode(staff)
		}
	}

// removeStaff removes a staff member from a supplier
// Only owner can remove staff
func removeStaff(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Get authenticated user
		claims, ok := auth.GetUserFromContext(r)
		if !ok {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		// Only supplier_owner can remove staff
		if claims.Role != "supplier_owner" {
			http.Error(w, "Only supplier owners can remove staff", http.StatusForbidden)
			return
		}

		// Get supplier ID and user ID from URL
		vars := mux.Vars(r)
		supplierID, err := uuid.Parse(vars["id"])
		if err != nil {
			http.Error(w, "Invalid supplier ID", http.StatusBadRequest)
			return
		}

		staffUserID, err := uuid.Parse(vars["user_id"])
		if err != nil {
			http.Error(w, "Invalid user ID", http.StatusBadRequest)
			return
		}

		ownerID, _ := uuid.Parse(claims.UserID)

		// Verify user owns this supplier
		var dbOwnerID uuid.UUID
		err = db.QueryRow(`
            SELECT owner_id FROM suppliers WHERE id = $1 AND is_deleted = false
        `, supplierID).Scan(&dbOwnerID)

		if err == sql.ErrNoRows {
			http.Error(w, "Supplier not found", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "Database error", http.StatusInternalServerError)
			return
		}

		if dbOwnerID != ownerID {
			http.Error(w, "Forbidden: You don't own this supplier", http.StatusForbidden)
			return
		}

		// Delete staff member
		result, err := db.Exec(`
            DELETE FROM supplier_staff 
            WHERE supplier_id = $1 AND user_id = $2
        `, supplierID, staffUserID)

		if err != nil {
			http.Error(w, "Failed to remove staff member", http.StatusInternalServerError)
			return
		}

		rowsAffected, _ := result.RowsAffected()
		if rowsAffected == 0 {
			http.Error(w, "Staff member not found", http.StatusNotFound)
			return
		}

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Staff member removed successfully",
		})
	}
}
