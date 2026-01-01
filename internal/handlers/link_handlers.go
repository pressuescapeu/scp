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

// RegisterLinkRoutes registers all link-related routes
func RegisterLinkRoutes(router *mux.Router, db *sql.DB, jwtSecret string) {
	// all these require authentication
	linkRouter := router.PathPrefix("").Subrouter()
	linkRouter.Use(auth.AuthMiddleware(jwtSecret))

	// Link operations
	linkRouter.HandleFunc("/consumers/{consumer_id}/links", createLink(db)).Methods("POST")
	linkRouter.HandleFunc("/consumers/{consumer_id}/links", listConsumerLinks(db)).Methods("GET")
	linkRouter.HandleFunc("/suppliers/{supplier_id}/links", listSupplierLinks(db)).Methods("GET")
	linkRouter.HandleFunc("/links/{id}", updateLink(db)).Methods("PUT")
	linkRouter.HandleFunc("/links/{id}", deleteLink(db)).Methods("DELETE")
}

// createLink allows a consumer to request a link to a supplier
func createLink(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// get authenticated user
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}

		// verify user is a consumer
		if user.Role != "consumer" {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Only consumers can request links"})
			return
		}

		// get consumer_id from URL
		vars := mux.Vars(r)
		consumerIDStr := vars["consumer_id"]
		consumerID, err := uuid.Parse(consumerIDStr)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid consumer ID"})
			return
		}

		// parse request body
		var req models.CreateLinkRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid request body"})
			return
		}

		// verify the consumer belongs to the authenticated user
		userID, err := uuid.Parse(user.UserID)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid user ID"})
			return
		}

		var consumerUserID uuid.UUID
		err = db.QueryRow("SELECT user_id FROM consumers WHERE id = $1 AND is_deleted = false", consumerID).Scan(&consumerUserID)
		if err == sql.ErrNoRows {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "Consumer not found"})
			return
		}
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Database error"})
			return
		}

		if consumerUserID != userID {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "You can only request links for your own consumer company"})
			return
		}

		// verify supplier exists
		var supplierExists bool
		err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM suppliers WHERE id = $1 AND is_deleted = false)", req.SupplierID).Scan(&supplierExists)
		if err != nil || !supplierExists {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "Supplier not found"})
			return
		}

		// check if link already exists
		var existingLinkID uuid.UUID
		var existingStatus string
		err = db.QueryRow(`
			SELECT id, status FROM links 
			WHERE supplier_id = $1 AND consumer_id = $2 AND is_deleted = false
		`, req.SupplierID, consumerID).Scan(&existingLinkID, &existingStatus)

		if err == nil {
			// link already exists
			w.WriteHeader(http.StatusConflict)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"error":  "Link already exists",
				"status": existingStatus,
			})
			return
		}

		// Handle database errors (not just ErrNoRows)
		if err != sql.ErrNoRows {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Database error checking existing link"})
			return
		}

		// create new link with status 'pending'
		var link models.Link
		err = db.QueryRow(`
			INSERT INTO links (supplier_id, consumer_id, status, requested_by_user_id, requested_at)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id, supplier_id, consumer_id, status, requested_by_user_id, requested_at, created_at, updated_at
		`, req.SupplierID, consumerID, "pending", userID, time.Now()).Scan(
			&link.ID, &link.SupplierID, &link.ConsumerID, &link.Status,
			&link.RequestedByUserID, &link.RequestedAt,
			&link.CreatedAt, &link.UpdatedAt,
		)

		if err != nil {
			// Check for specific FK or UNIQUE constraint violations
			if strings.Contains(err.Error(), "foreign key") {
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]string{"error": "Invalid supplier or consumer ID"})
				return
			}
			if strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "unique constraint") {
				w.WriteHeader(http.StatusConflict)
				json.NewEncoder(w).Encode(map[string]string{"error": "Link already exists"})
				return
			}
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to create link", "details": err.Error()})
			return
		}

		// notify supplier owner of link request
		var ownerID uuid.UUID
		if err := db.QueryRow("SELECT owner_id FROM suppliers WHERE id = $1", req.SupplierID).Scan(&ownerID); err == nil {
			relatedType := "link"
			createNotification(db, ownerID, "link_request", "Link request", "A consumer requested to link", &link.ID, &relatedType)
		}

		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(link)
	}
}

// updateLink allows supplier staff to approve/reject/block a link
func updateLink(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// get authenticated user
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}

		// verify user is supplier staff
		if user.Role != "supplier_owner" && user.Role != "supplier_manager" && user.Role != "supplier_sales" {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Only supplier staff can update links"})
			return
		}

		// get link ID from URL
		vars := mux.Vars(r)
		linkIDStr := vars["id"]
		linkID, err := uuid.Parse(linkIDStr)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid link ID"})
			return
		}

		// parse request body
		var req models.UpdateLinkRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid request body"})
			return
		}

		// validate status
		if req.Status != "accepted" && req.Status != "rejected" && req.Status != "blocked" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid status. Must be: accepted, rejected, or blocked"})
			return
		}

		// get link details
		var link models.Link
		err = db.QueryRow(`
			SELECT id, supplier_id, consumer_id, status 
			FROM links 
			WHERE id = $1 AND is_deleted = false
		`, linkID).Scan(&link.ID, &link.SupplierID, &link.ConsumerID, &link.Status)

		if err == sql.ErrNoRows {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "Link not found"})
			return
		}
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Database error"})
			return
		}

		// verify user has access to this supplier
		userID, err := uuid.Parse(user.UserID)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid user ID"})
			return
		}

		var hasAccess bool
		if user.Role == "supplier_owner" {
			// check if user owns the supplier
			err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM suppliers WHERE id = $1 AND owner_id = $2)", link.SupplierID, userID).Scan(&hasAccess)
		} else {
			// check if user is staff at this supplier
			err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM supplier_staff WHERE supplier_id = $1 AND user_id = $2)", link.SupplierID, userID).Scan(&hasAccess)
		}

		if err != nil || !hasAccess {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "You don't have access to this supplier"})
			return
		}

		// update link status
		now := time.Now()
		err = db.QueryRow(`
			UPDATE links 
			SET status = $1, responded_by_user_id = $2, responded_at = $3, updated_at = $4
			WHERE id = $5
			RETURNING id, supplier_id, consumer_id, status, 
					  requested_by_user_id, responded_by_user_id, 
					  requested_at, responded_at, created_at, updated_at
		`, req.Status, userID, now, now, linkID).Scan(
			&link.ID, &link.SupplierID, &link.ConsumerID, &link.Status,
			&link.RequestedByUserID, &link.RespondedByUserID,
			&link.RequestedAt, &link.RespondedAt, &link.CreatedAt, &link.UpdatedAt,
		)

		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to update link"})
			return
		}

		// notify consumer on response
		var consumerUser uuid.UUID
		if err := db.QueryRow("SELECT user_id FROM consumers WHERE id = $1", link.ConsumerID).Scan(&consumerUser); err == nil {
			nType := "link_accepted"
			if req.Status == "rejected" {
				nType = "link_rejected"
			}
			relatedType := "link"
			createNotification(db, consumerUser, nType, "Link update", "Supplier updated your link request", &link.ID, &relatedType)
		}

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(link)
	}
}

// listConsumerLinks returns all links for a consumer
func listConsumerLinks(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// get authenticated user
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}

		// get consumer_id from URL
		vars := mux.Vars(r)
		consumerIDStr := vars["consumer_id"]
		consumerID, err := uuid.Parse(consumerIDStr)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid consumer ID"})
			return
		}

		// verify access (consumer can view their own links)
		if user.Role == "consumer" {
			userID, _ := uuid.Parse(user.UserID)
			var consumerUserID uuid.UUID
			err = db.QueryRow("SELECT user_id FROM consumers WHERE id = $1", consumerID).Scan(&consumerUserID)
			if err != nil || consumerUserID != userID {
				w.WriteHeader(http.StatusForbidden)
				json.NewEncoder(w).Encode(map[string]string{"error": "Access denied"})
				return
			}
		}

		// get links with supplier details
		rows, err := db.Query(`
			SELECT l.id, l.supplier_id, l.consumer_id, l.status,
				   l.requested_by_user_id, l.responded_by_user_id,
				   l.requested_at, l.responded_at, l.created_at, l.updated_at,
				   s.company_name as supplier_name
			FROM links l
			JOIN suppliers s ON l.supplier_id = s.id
			WHERE l.consumer_id = $1 AND l.is_deleted = false
			ORDER BY l.created_at DESC
		`, consumerID)

		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Database error"})
			return
		}
		defer rows.Close()

		links := []models.LinkWithDetails{}
		for rows.Next() {
			var l models.LinkWithDetails
			err := rows.Scan(
				&l.ID, &l.SupplierID, &l.ConsumerID, &l.Status,
				&l.RequestedByUserID, &l.RespondedByUserID,
				&l.RequestedAt, &l.RespondedAt, &l.CreatedAt, &l.UpdatedAt,
				&l.SupplierName,
			)
			if err != nil {
				continue
			}
			links = append(links, l)
		}

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(links)
	}
}

// listSupplierLinks returns all links for a supplier
func listSupplierLinks(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// get authenticated user
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}

		// verify user is supplier staff
		if user.Role != "supplier_owner" && user.Role != "supplier_manager" && user.Role != "supplier_sales" {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Only supplier staff can view supplier links"})
			return
		}

		// get supplier_id from URL
		vars := mux.Vars(r)
		supplierIDStr := vars["supplier_id"]
		supplierID, err := uuid.Parse(supplierIDStr)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid supplier ID"})
			return
		}

		// verify user has access to this supplier
		userID, _ := uuid.Parse(user.UserID)
		var hasAccess bool
		if user.Role == "supplier_owner" {
			err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM suppliers WHERE id = $1 AND owner_id = $2)", supplierID, userID).Scan(&hasAccess)
		} else {
			err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM supplier_staff WHERE supplier_id = $1 AND user_id = $2)", supplierID, userID).Scan(&hasAccess)
		}

		if err != nil || !hasAccess {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Access denied"})
			return
		}

		// get links with consumer details
		rows, err := db.Query(`
			SELECT l.id, l.supplier_id, l.consumer_id, l.status,
				   l.requested_by_user_id, l.responded_by_user_id,
				   l.requested_at, l.responded_at, l.created_at, l.updated_at,
				   c.business_name as consumer_name
			FROM links l
			JOIN consumers c ON l.consumer_id = c.id
			WHERE l.supplier_id = $1 AND l.is_deleted = false
			ORDER BY l.created_at DESC
		`, supplierID)

		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Database error"})
			return
		}
		defer rows.Close()

		links := []models.LinkWithDetails{}
		for rows.Next() {
			var l models.LinkWithDetails
			err := rows.Scan(
				&l.ID, &l.SupplierID, &l.ConsumerID, &l.Status,
				&l.RequestedByUserID, &l.RespondedByUserID,
				&l.RequestedAt, &l.RespondedAt, &l.CreatedAt, &l.UpdatedAt,
				&l.ConsumerName,
			)
			if err != nil {
				continue
			}
			links = append(links, l)
		}

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(links)
	}
}

// deleteLink soft-deletes a link (owner or manager only)
func deleteLink(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// get authenticated user
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}

		// only supplier owner/manager can delete links
		if user.Role != "supplier_owner" && user.Role != "supplier_manager" {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Only supplier owner or manager can delete links"})
			return
		}

		// get link ID from URL
		vars := mux.Vars(r)
		linkIDStr := vars["id"]
		linkID, err := uuid.Parse(linkIDStr)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid link ID"})
			return
		}

		// get link details
		var supplierID uuid.UUID
		err = db.QueryRow("SELECT supplier_id FROM links WHERE id = $1 AND is_deleted = false", linkID).Scan(&supplierID)
		if err == sql.ErrNoRows {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "Link not found"})
			return
		}
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Database error"})
			return
		}

		// verify user has access
		userID, _ := uuid.Parse(user.UserID)
		var hasAccess bool
		if user.Role == "supplier_owner" {
			err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM suppliers WHERE id = $1 AND owner_id = $2)", supplierID, userID).Scan(&hasAccess)
		} else {
			err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM supplier_staff WHERE supplier_id = $1 AND user_id = $2 AND role = 'supplier_manager')", supplierID, userID).Scan(&hasAccess)
		}

		if err != nil || !hasAccess {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Access denied"})
			return
		}

		// soft delete the link
		now := time.Now()
		_, err = db.Exec("UPDATE links SET is_deleted = true, deleted_at = $1 WHERE id = $2", now, linkID)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to delete link"})
			return
		}

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{"message": "Link deleted successfully"})
	}
}
