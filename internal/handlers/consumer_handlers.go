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

// RegisterConsumerRoutes registers all consumer-related routes
func RegisterConsumerRoutes(router *mux.Router, db *sql.DB, jwtSecret string) {
	// all consumer routes require authentication
	consumerRouter := router.PathPrefix("/consumers").Subrouter()
	consumerRouter.Use(auth.AuthMiddleware(jwtSecret))

	// consumer CRUD operations
	consumerRouter.HandleFunc("", createConsumer(db)).Methods("POST")
	consumerRouter.HandleFunc("", listConsumers(db)).Methods("GET")
	consumerRouter.HandleFunc("/{id}", getConsumer(db)).Methods("GET")
	consumerRouter.HandleFunc("/{id}", updateConsumer(db)).Methods("PUT")
}

// createConsumer creates a new consumer company
// only users with role "consumer" can create consumers
func createConsumer(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// get authenticated user from context
		claims, ok := auth.GetUserFromContext(r)
		if !ok {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		// verify user has consumer role
		if claims.Role != "consumer" {
			http.Error(w, "Only consumers can create consumer companies", http.StatusForbidden)
			return
		}

		// parse request body
		var req models.CreateConsumerRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request body", http.StatusBadRequest)
			return
		}

		// validate required fields
		if req.BusinessName == "" {
			http.Error(w, "Business name is required", http.StatusBadRequest)
			return
		}

		if req.ConsumerType == "" {
			http.Error(w, "Consumer type is required", http.StatusBadRequest)
			return
		}

		// validate consumer type
		validTypes := map[string]bool{
			"restaurant": true,
			"hotel":      true,
			"other":      true,
		}
		if !validTypes[req.ConsumerType] {
			http.Error(w, "Invalid consumer type. Must be: restaurant, hotel, or other", http.StatusBadRequest)
			return
		}

		// validate email format if provided
		if req.Email != "" && !strings.Contains(req.Email, "@") {
			http.Error(w, "Invalid email format", http.StatusBadRequest)
			return
		}

		// parse user UUID
		userID, err := uuid.Parse(claims.UserID)
		if err != nil {
			http.Error(w, "Invalid user ID", http.StatusBadRequest)
			return
		}

		// check if user already owns a consumer company
		var existingConsumerID uuid.UUID
		err = db.QueryRow(`
			SELECT id FROM consumers 
			WHERE user_id = $1 AND is_deleted = false
		`, userID).Scan(&existingConsumerID)

		if err != sql.ErrNoRows {
			if err == nil {
				http.Error(w, "You already own a consumer company", http.StatusConflict)
				return
			}
			http.Error(w, "Database error", http.StatusInternalServerError)
			return
		}

		// check if business name already exists
		var existingBusinessID uuid.UUID
		err = db.QueryRow(`
			SELECT id FROM consumers 
			WHERE business_name = $1 AND is_deleted = false
		`, req.BusinessName).Scan(&existingBusinessID)

		if err != sql.ErrNoRows {
			if err == nil {
				http.Error(w, "Business name already exists", http.StatusConflict)
				return
			}
			http.Error(w, "Database error", http.StatusInternalServerError)
			return
		}

		// insert consumer into database
		var consumer models.Consumer
		err = db.QueryRow(`
			INSERT INTO consumers (
				user_id, business_name, consumer_type, business_registration_number,
				tax_id, address, city, country, postal_code, phone, email, status
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, 'active')
			RETURNING id, user_id, business_name, consumer_type, business_registration_number,
				tax_id, address, city, country, postal_code, phone, email,
				status, created_at, updated_at, is_deleted
		`,
			userID, req.BusinessName, req.ConsumerType, req.BusinessRegistrationNumber,
			req.TaxID, req.Address, req.City, req.Country, req.PostalCode,
			req.Phone, req.Email,
		).Scan(
			&consumer.ID, &consumer.UserID, &consumer.BusinessName, &consumer.ConsumerType,
			&consumer.BusinessRegistrationNumber, &consumer.TaxID, &consumer.Address,
			&consumer.City, &consumer.Country, &consumer.PostalCode, &consumer.Phone,
			&consumer.Email, &consumer.Status, &consumer.CreatedAt, &consumer.UpdatedAt,
			&consumer.IsDeleted,
		)

		if err != nil {
			http.Error(w, "Failed to create consumer", http.StatusInternalServerError)
			return
		}

		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(consumer)
	}
}

// listConsumers returns consumers based on user role
func listConsumers(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// get authenticated user
		claims, ok := auth.GetUserFromContext(r)
		if !ok {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		var rows *sql.Rows
		var err error

		// if user is consumer, show their consumer
		// if user is supplier staff, show consumers they have links with
		if claims.Role == "consumer" {
			userID, _ := uuid.Parse(claims.UserID)
			rows, err = db.Query(`
				SELECT c.id, c.user_id, c.business_name, c.consumer_type, 
					c.business_registration_number, c.tax_id, c.address, c.city,
					c.country, c.postal_code, c.phone, c.email, c.status,
					c.created_at, c.updated_at, c.is_deleted,
					u.email as user_email, u.full_name as user_full_name
				FROM consumers c
				JOIN users u ON c.user_id = u.id
				WHERE c.user_id = $1 AND c.is_deleted = false
			`, userID)
		} else if claims.Role == "supplier_owner" || claims.Role == "supplier_manager" || claims.Role == "supplier_sales" {
			// show consumers with accepted links to their supplier
			userID, _ := uuid.Parse(claims.UserID)

			// first get supplier_id
			var supplierID uuid.UUID
			if claims.Role == "supplier_owner" {
				err = db.QueryRow(`
					SELECT id FROM suppliers WHERE owner_id = $1 AND is_deleted = false
				`, userID).Scan(&supplierID)
			} else {
				err = db.QueryRow(`
					SELECT supplier_id FROM supplier_staff 
					WHERE user_id = $1 AND is_active = true
				`, userID).Scan(&supplierID)
			}

			if err != nil {
				http.Error(w, "Supplier not found", http.StatusNotFound)
				return
			}

			// get linked consumers
			rows, err = db.Query(`
				SELECT c.id, c.user_id, c.business_name, c.consumer_type,
					c.business_registration_number, c.tax_id, c.address, c.city,
					c.country, c.postal_code, c.phone, c.email, c.status,
					c.created_at, c.updated_at, c.is_deleted,
					u.email as user_email, u.full_name as user_full_name
				FROM consumers c
				JOIN users u ON c.user_id = u.id
				JOIN links l ON l.consumer_id = c.id
				WHERE l.supplier_id = $1 AND l.status = 'accepted' AND c.is_deleted = false
			`, supplierID)
		} else {
			http.Error(w, "Invalid role", http.StatusForbidden)
			return
		}

		if err != nil {
			http.Error(w, "Failed to fetch consumers", http.StatusInternalServerError)
			return
		}
		defer rows.Close()

		consumers := []models.ConsumerWithUser{}
		for rows.Next() {
			var c models.ConsumerWithUser
			err := rows.Scan(
				&c.ID, &c.UserID, &c.BusinessName, &c.ConsumerType,
				&c.BusinessRegistrationNumber, &c.TaxID, &c.Address, &c.City,
				&c.Country, &c.PostalCode, &c.Phone, &c.Email, &c.Status,
				&c.CreatedAt, &c.UpdatedAt, &c.IsDeleted,
				&c.UserEmail, &c.UserFullName,
			)
			if err != nil {
				http.Error(w, "Failed to scan consumer", http.StatusInternalServerError)
				return
			}
			consumers = append(consumers, c)
		}

		json.NewEncoder(w).Encode(consumers)
	}
}

// getConsumer returns a single consumer by ID
func getConsumer(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// get authenticated user
		claims, ok := auth.GetUserFromContext(r)
		if !ok {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		// get consumer ID from URL
		vars := mux.Vars(r)
		consumerID, err := uuid.Parse(vars["id"])
		if err != nil {
			http.Error(w, "Invalid consumer ID", http.StatusBadRequest)
			return
		}

		userID, _ := uuid.Parse(claims.UserID)

		// check if user has access to this consumer
		var hasAccess bool
		if claims.Role == "consumer" {
			// check if user owns this consumer
			err = db.QueryRow(`
				SELECT EXISTS(SELECT 1 FROM consumers WHERE id = $1 AND user_id = $2 AND is_deleted = false)
			`, consumerID, userID).Scan(&hasAccess)
		} else if claims.Role == "supplier_owner" || claims.Role == "supplier_manager" || claims.Role == "supplier_sales" {
			// check if supplier has accepted link with this consumer
			if claims.Role == "supplier_owner" {
				err = db.QueryRow(`
					SELECT EXISTS(
						SELECT 1 FROM links l
						JOIN suppliers s ON l.supplier_id = s.id
						WHERE l.consumer_id = $1 AND s.owner_id = $2 
							AND l.status = 'accepted' AND s.is_deleted = false
					)
				`, consumerID, userID).Scan(&hasAccess)
			} else {
				err = db.QueryRow(`
					SELECT EXISTS(
						SELECT 1 FROM links l
						JOIN supplier_staff ss ON l.supplier_id = ss.supplier_id
						WHERE l.consumer_id = $1 AND ss.user_id = $2 
							AND l.status = 'accepted' AND ss.is_active = true
					)
				`, consumerID, userID).Scan(&hasAccess)
			}
		}

		if err != nil {
			http.Error(w, "Database error", http.StatusInternalServerError)
			return
		}

		if !hasAccess {
			http.Error(w, "Forbidden: You don't have access to this consumer", http.StatusForbidden)
			return
		}

		// fetch consumer details
		var consumer models.ConsumerWithUser
		err = db.QueryRow(`
			SELECT c.id, c.user_id, c.business_name, c.consumer_type,
				c.business_registration_number, c.tax_id, c.address, c.city,
				c.country, c.postal_code, c.phone, c.email, c.status,
				c.created_at, c.updated_at, c.is_deleted,
				u.email as user_email, u.full_name as user_full_name
			FROM consumers c
			JOIN users u ON c.user_id = u.id
			WHERE c.id = $1 AND c.is_deleted = false
		`, consumerID).Scan(
			&consumer.ID, &consumer.UserID, &consumer.BusinessName, &consumer.ConsumerType,
			&consumer.BusinessRegistrationNumber, &consumer.TaxID, &consumer.Address,
			&consumer.City, &consumer.Country, &consumer.PostalCode, &consumer.Phone,
			&consumer.Email, &consumer.Status, &consumer.CreatedAt, &consumer.UpdatedAt,
			&consumer.IsDeleted, &consumer.UserEmail, &consumer.UserFullName,
		)

		if err == sql.ErrNoRows {
			http.Error(w, "Consumer not found", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "Database error", http.StatusInternalServerError)
			return
		}

		json.NewEncoder(w).Encode(consumer)
	}
}

// updateConsumer updates a consumer's information
// only the owner can update
func updateConsumer(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// get authenticated user
		claims, ok := auth.GetUserFromContext(r)
		if !ok {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		// only consumer can update
		if claims.Role != "consumer" {
			http.Error(w, "Only consumer owners can update consumer information", http.StatusForbidden)
			return
		}

		// get consumer ID from URL
		vars := mux.Vars(r)
		consumerID, err := uuid.Parse(vars["id"])
		if err != nil {
			http.Error(w, "Invalid consumer ID", http.StatusBadRequest)
			return
		}

		userID, _ := uuid.Parse(claims.UserID)

		// verify user owns this consumer
		var ownerUserID uuid.UUID
		err = db.QueryRow(`
			SELECT user_id FROM consumers WHERE id = $1 AND is_deleted = false
		`, consumerID).Scan(&ownerUserID)

		if err == sql.ErrNoRows {
			http.Error(w, "Consumer not found", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "Database error", http.StatusInternalServerError)
			return
		}

		if ownerUserID != userID {
			http.Error(w, "Forbidden: You don't own this consumer company", http.StatusForbidden)
			return
		}

		// parse request body
		var req models.UpdateConsumerRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request body", http.StatusBadRequest)
			return
		}

		// build dynamic UPDATE query (only update provided fields)
		sets := []string{}
		args := []interface{}{}
		i := 1

		if req.BusinessName != "" {
			sets = append(sets, fmt.Sprintf("business_name = $%d", i))
			args = append(args, req.BusinessName)
			i++
		}
		if req.ConsumerType != "" {
			// validate consumer type
			validTypes := map[string]bool{
				"restaurant": true,
				"hotel":      true,
				"other":      true,
			}
			if !validTypes[req.ConsumerType] {
				http.Error(w, "Invalid consumer type. Must be: restaurant, hotel, or other", http.StatusBadRequest)
				return
			}
			sets = append(sets, fmt.Sprintf("consumer_type = $%d", i))
			args = append(args, req.ConsumerType)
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
		query := "UPDATE consumers SET " + strings.Join(sets, ", ") + fmt.Sprintf(", updated_at = NOW() WHERE id = $%d", i)
		args = append(args, consumerID)

		// execute update
		result, err := db.Exec(query, args...)
		if err != nil {
			http.Error(w, "Failed to update consumer", http.StatusInternalServerError)
			return
		}

		rowsAffected, _ := result.RowsAffected()
		if rowsAffected == 0 {
			http.Error(w, "No changes made", http.StatusBadRequest)
			return
		}

		// fetch updated consumer
		var consumer models.ConsumerWithUser
		err = db.QueryRow(`
			SELECT c.id, c.user_id, c.business_name, c.consumer_type,
				c.business_registration_number, c.tax_id, c.address, c.city,
				c.country, c.postal_code, c.phone, c.email, c.status,
				c.created_at, c.updated_at, c.is_deleted,
				u.email as user_email, u.full_name as user_full_name
			FROM consumers c
			JOIN users u ON c.user_id = u.id
			WHERE c.id = $1
		`, consumerID).Scan(
			&consumer.ID, &consumer.UserID, &consumer.BusinessName, &consumer.ConsumerType,
			&consumer.BusinessRegistrationNumber, &consumer.TaxID, &consumer.Address,
			&consumer.City, &consumer.Country, &consumer.PostalCode, &consumer.Phone,
			&consumer.Email, &consumer.Status, &consumer.CreatedAt, &consumer.UpdatedAt,
			&consumer.IsDeleted, &consumer.UserEmail, &consumer.UserFullName,
		)

		if err != nil {
			http.Error(w, "Failed to fetch updated consumer", http.StatusInternalServerError)
			return
		}

		json.NewEncoder(w).Encode(consumer)
	}
}
