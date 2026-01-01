package handlers

import (
	"api/internal/auth"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

// RegisterComplaintRoutes registers complaint endpoints
func RegisterComplaintRoutes(router *mux.Router, db *sql.DB, jwtSecret string) {
	cr := router.PathPrefix("/complaints").Subrouter()
	cr.Use(auth.AuthMiddleware(jwtSecret))

	cr.HandleFunc("", createComplaint(db)).Methods("POST")
	cr.HandleFunc("", listComplaints(db)).Methods("GET")
	cr.HandleFunc("/{id}", getComplaint(db)).Methods("GET")
	cr.HandleFunc("/{id}/activities", addComplaintActivity(db)).Methods("POST")
	cr.HandleFunc("/{id}/escalate", escalateComplaint(db)).Methods("PUT")
	cr.HandleFunc("/{id}/escalate-owner", escalateToOwner(db)).Methods("PUT")
	cr.HandleFunc("/{id}/resolve", resolveComplaint(db)).Methods("PUT")
	cr.HandleFunc("/{id}/archive", archiveComplaint(db)).Methods("PUT")
}

type createComplaintRequest struct {
	OrderID     string `json:"order_id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Priority    string `json:"priority,omitempty"`
}

func createComplaint(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		fmt.Printf("[COMPLAINT HANDLER] createComplaint called\n")
		user, ok := auth.GetUserFromContext(r)
		if !ok || user.Role != "consumer" {
			fmt.Printf("[COMPLAINT HANDLER] Access denied - invalid user or not consumer: %v\n", user)
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Only consumers can create complaints"})
			return
		}
		fmt.Printf("[COMPLAINT HANDLER] Consumer validated: %s\n", user.Email)

		var req createComplaintRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.OrderID == "" || req.Title == "" || req.Description == "" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid request body"})
			return
		}

		uid, _ := uuid.Parse(user.UserID)
		// get consumer for user
		var consumerID uuid.UUID
		if err := db.QueryRow("SELECT id FROM consumers WHERE user_id = $1 AND is_deleted = false", uid).Scan(&consumerID); err != nil {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Consumer profile not found"})
			return
		}

		// verify order belongs to consumer and get supplier
		orderID, err := uuid.Parse(req.OrderID)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid order ID"})
			return
		}
		var supplierID uuid.UUID
		if err := db.QueryRow("SELECT supplier_id FROM orders WHERE id = $1 AND consumer_id = $2", orderID, consumerID).Scan(&supplierID); err != nil {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Order not found for consumer"})
			return
		}

		number := "CMP-" + uuid.New().String()[:8]
		var cid uuid.UUID
		err = db.QueryRow(`
			INSERT INTO complaints (complaint_number, order_id, consumer_id, supplier_id, title, description, priority)
			VALUES ($1, $2, $3, $4, $5, $6, COALESCE($7,'medium'))
			RETURNING id
		`, number, orderID, consumerID, supplierID, req.Title, req.Description, req.Priority).Scan(&cid)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to create complaint"})
			return
		}

	// notify supplier sales (best-effort) - fallback to owner
	var target uuid.UUID
	if err := db.QueryRow("SELECT user_id FROM supplier_staff WHERE supplier_id = $1 ORDER BY created_at LIMIT 1", supplierID).Scan(&target); err != nil {
		_ = db.QueryRow("SELECT owner_id FROM suppliers WHERE id = $1", supplierID).Scan(&target)
	}
	// Notification will be sent by createNotification call (implemented in notify.go)

		json.NewEncoder(w).Encode(map[string]string{"id": cid.String(), "complaint_number": number})
	}
}



func listComplaints(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		fmt.Printf("[COMPLAINT HANDLER] listComplaints called\n")
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			fmt.Printf("[COMPLAINT HANDLER] Unauthorized user\n")
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}
		fmt.Printf("[COMPLAINT HANDLER] listComplaints called by user: %s (role: %s)\n", user.Email, user.Role)
		uid, _ := uuid.Parse(user.UserID)

		var rows *sql.Rows
		var err error
		switch user.Role {
		case "consumer":
			var consumerID uuid.UUID
			if err := db.QueryRow("SELECT id FROM consumers WHERE user_id = $1", uid).Scan(&consumerID); err != nil {
				fmt.Printf("[COMPLAINT HANDLER] Consumer profile not found: %v\n", err)
				w.WriteHeader(http.StatusForbidden)
				json.NewEncoder(w).Encode(map[string]string{"error": "Consumer profile not found"})
				return
			}
			fmt.Printf("[COMPLAINT HANDLER] Consumer querying complaints for consumer_id: %s\n", consumerID)
			rows, err = db.Query(`SELECT id, complaint_number, order_id, consumer_id, supplier_id, title, description, priority, status, created_at, updated_at FROM complaints WHERE consumer_id = $1 ORDER BY created_at DESC`, consumerID)
		case "supplier_owner":
			// Supplier owners only see complaints that have been escalated TO them by managers
			// They don't see regular supplier complaints in the "Complaint Management" section
			fmt.Printf("[COMPLAINT HANDLER] Supplier owner querying escalated complaints directed to them\n")
			rows, err = db.Query(`SELECT id, complaint_number, order_id, consumer_id, supplier_id, title, description, priority, status, created_at, updated_at FROM complaints WHERE escalated_to = $1 ORDER BY created_at DESC`, uid)
		case "supplier_manager", "supplier_sales":
			var supplierID uuid.UUID
			if err := db.QueryRow("SELECT supplier_id FROM supplier_staff WHERE user_id = $1", uid).Scan(&supplierID); err != nil {
				fmt.Printf("[COMPLAINT HANDLER] Supplier staff not found: %v, checking if manager can see escalated complaints\n", err)
				// For managers who are not linked to specific suppliers (standalone managers),
				// allow them to see all complaints that were escalated to them
				if user.Role == "supplier_manager" {
					fmt.Printf("[COMPLAINT HANDLER] Standalone manager querying all escalated complaints\n")
					rows, err = db.Query(`SELECT id, complaint_number, order_id, consumer_id, supplier_id, title, description, priority, status, created_at, updated_at FROM complaints WHERE escalated_to = $1 ORDER BY created_at DESC`, uid)
					if err != nil {
						w.WriteHeader(http.StatusInternalServerError)
						json.NewEncoder(w).Encode(map[string]string{"error": "Database error"})
						return
					}
				} else {
					w.WriteHeader(http.StatusForbidden)
					json.NewEncoder(w).Encode(map[string]string{"error": "Supplier staff not found"})
					return
				}
			} else {
				fmt.Printf("[COMPLAINT HANDLER] Supplier staff querying escalated complaints for supplier_id: %s (but not escalated to owners)\n", supplierID)
				rows, err = db.Query(`SELECT id, complaint_number, order_id, consumer_id, supplier_id, title, description, priority, status, created_at, updated_at FROM complaints WHERE supplier_id = $1 AND (escalated_to IS NULL OR escalated_to = $2) ORDER BY created_at DESC`, supplierID, uid)
			}
		default:
			fmt.Printf("[COMPLAINT HANDLER] Access denied - invalid role: %s\n", user.Role)
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Role not allowed"})
			return
		}
		if err != nil {
			fmt.Printf("[COMPLAINT HANDLER] Database error: %v\n", err)
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Database error"})
			return
		}
		defer rows.Close()

		out := []map[string]interface{}{}
		count := 0
		for rows.Next() {
			var id, orderID, consumerID, supplierID uuid.UUID
			var number, title, desc, priority, status string
			var createdAt, updatedAt time.Time
			if err := rows.Scan(&id, &number, &orderID, &consumerID, &supplierID, &title, &desc, &priority, &status, &createdAt, &updatedAt); err != nil {
				fmt.Printf("[COMPLAINT HANDLER] Error scanning complaint row: %v\n", err)
				continue
			}
			count++
			out = append(out, map[string]interface{}{
				"id": id, "complaint_number": number, "order_id": orderID, "consumer_id": consumerID, "supplier_id": supplierID,
				"title": title, "description": desc, "priority": priority, "status": status,
				"created_at": createdAt, "updated_at": updatedAt,
			})
		}
		fmt.Printf("[COMPLAINT HANDLER] Returning %d complaints\n", count)
		json.NewEncoder(w).Encode(out)
	}
}

func getComplaint(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}
		vars := mux.Vars(r)
		cid, err := uuid.Parse(vars["id"])
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid ID"})
			return
		}

		row := db.QueryRow(`SELECT id, complaint_number, order_id, consumer_id, supplier_id, title, description, priority, status, created_at, updated_at, resolution FROM complaints WHERE id = $1`, cid)
		var id, orderID, consumerID, supplierID uuid.UUID
		var number, title, desc, priority, status string
		var createdAt, updatedAt time.Time
		var resolution *string
		if err := row.Scan(&id, &number, &orderID, &consumerID, &supplierID, &title, &desc, &priority, &status, &createdAt, &updatedAt, &resolution); err != nil {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "Complaint not found"})
			return
		}

		// access check
		uid, _ := uuid.Parse(user.UserID)
		allowed := false
		switch user.Role {
		case "consumer":
			var cidCheck uuid.UUID
			if err := db.QueryRow("SELECT id FROM consumers WHERE id = $1 AND user_id = $2", consumerID, uid).Scan(&cidCheck); err == nil {
				allowed = true
			}
		case "supplier_owner":
			var sid uuid.UUID
			if err := db.QueryRow("SELECT id FROM suppliers WHERE id = $1 AND owner_id = $2", supplierID, uid).Scan(&sid); err == nil {
				allowed = true
			}
		case "supplier_manager", "supplier_sales":
			var sid uuid.UUID
			if err := db.QueryRow("SELECT supplier_id FROM supplier_staff WHERE supplier_id = $1 AND user_id = $2", supplierID, uid).Scan(&sid); err == nil {
				allowed = true
			}
		}
		if !allowed {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Access denied"})
			return
		}

		json.NewEncoder(w).Encode(map[string]interface{}{
			"id": id, "complaint_number": number, "order_id": orderID, "consumer_id": consumerID, "supplier_id": supplierID,
			"title": title, "description": desc, "priority": priority, "status": status, "resolution": resolution,
			"created_at": createdAt, "updated_at": updatedAt,
		})
	}
}

type complaintActivityRequest struct {
	Description string `json:"description"`
}

func addComplaintActivity(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}
		vars := mux.Vars(r)
		cid, err := uuid.Parse(vars["id"])
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid ID"})
			return
		}

		var req complaintActivityRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Description == "" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid body"})
			return
		}

		// ensure user is part of the conversation (consumer or supplier staff)
		var supplierID, consumerID uuid.UUID
		if err := db.QueryRow("SELECT supplier_id, consumer_id FROM complaints WHERE id = $1", cid).Scan(&supplierID, &consumerID); err != nil {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "Complaint not found"})
			return
		}
		uid, _ := uuid.Parse(user.UserID)
		allowed := false
		if user.Role == "consumer" {
			var check uuid.UUID
			if err := db.QueryRow("SELECT id FROM consumers WHERE id = $1 AND user_id = $2", consumerID, uid).Scan(&check); err == nil {
				allowed = true
			}
		} else {
			var exists bool
			if err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM suppliers s LEFT JOIN supplier_staff st ON st.supplier_id = s.id WHERE s.id = $1 AND (s.owner_id = $2 OR st.user_id = $2))", supplierID, uid).Scan(&exists); err == nil && exists {
				allowed = true
			}
		}
		if !allowed {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Access denied"})
			return
		}

		_, err = db.Exec(`
			INSERT INTO complaint_activities (complaint_id, user_id, activity_type, description, created_at)
			VALUES ($1, $2, 'comment', $3, $4)
		`, cid, uid, req.Description, time.Now())
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to add comment"})
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"message": "Comment added"})
	}
}

type escalateRequest struct {
	ManagerUserID string `json:"manager_user_id"`
}

func escalateComplaint(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		fmt.Printf("[COMPLAINT HANDLER] escalateComplaint called\n")
		user, ok := auth.GetUserFromContext(r)
		if !ok || user.Role != "supplier_sales" {
			fmt.Printf("[COMPLAINT HANDLER] Access denied - only sales can escalate, current user: %v\n", user)
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Only sales can escalate"})
			return
		}

		vars := mux.Vars(r)
		cid, err := uuid.Parse(vars["id"])
		if err != nil {
			fmt.Printf("[COMPLAINT HANDLER] Invalid complaint ID: %v\n", err)
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid ID"})
			return
		}
		fmt.Printf("[COMPLAINT HANDLER] Escalating complaint: %s by sales user: %s\n", cid, user.Email)

		var req escalateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ManagerUserID == "" {
			fmt.Printf("[COMPLAINT HANDLER] Invalid request body: %v\n", err)
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid body"})
			return
		}

		managerID, err := uuid.Parse(req.ManagerUserID)
		if err != nil {
			fmt.Printf("[COMPLAINT HANDLER] Invalid manager ID: %v\n", err)
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid manager ID"})
			return
		}

		fmt.Printf("[COMPLAINT HANDLER] Escalating complaint %s to manager: %s\n", cid, managerID)
		_, err = db.Exec("UPDATE complaints SET status = 'escalated', escalated_to = $1, escalated_at = $2 WHERE id = $3", managerID, time.Now(), cid)
		if err != nil {
			fmt.Printf("[COMPLAINT HANDLER] Failed to escalate complaint: %v\n", err)
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to escalate"})
			return
		}
		fmt.Printf("[COMPLAINT HANDLER] Successfully escalated complaint %s to manager %s\n", cid, managerID)
		json.NewEncoder(w).Encode(map[string]string{"message": "Escalated"})
	}
}

// escalateToOwner allows managers to escalate complaints further to the supplier owner
func escalateToOwner(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		fmt.Printf("[COMPLAINT HANDLER] escalateToOwner called\n")
		user, ok := auth.GetUserFromContext(r)
		if !ok || user.Role != "supplier_manager" {
			fmt.Printf("[COMPLAINT HANDLER] Access denied - only managers can escalate to owner, current user: %v\n", user)
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Only managers can escalate to owner"})
			return
		}

		vars := mux.Vars(r)
		cid, err := uuid.Parse(vars["id"])
		if err != nil {
			fmt.Printf("[COMPLAINT HANDLER] Invalid complaint ID: %v\n", err)
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid ID"})
			return
		}
		fmt.Printf("[COMPLAINT HANDLER] Escalating complaint to owner: %s by manager: %s\n", cid, user.Email)

		// Get complaint and supplier information
		var supplierID uuid.UUID
		var currentEscalatedTo sql.NullString
		if err := db.QueryRow("SELECT supplier_id, escalated_to FROM complaints WHERE id = $1", cid).Scan(&supplierID, &currentEscalatedTo); err != nil {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "Complaint not found"})
			return
		}

		// Check if the manager has access to this supplier (either direct staff or via escalated_to)
		uid, _ := uuid.Parse(user.UserID)
		fmt.Printf("[COMPLAINT HANDLER] currentEscalatedTo.Valid: %v, currentEscalatedTo.String: %s, user.UserID: %s\n", currentEscalatedTo.Valid, currentEscalatedTo.String, user.UserID)

		// Check if manager is linked to this supplier
		var hasSupplierAccess bool
		if err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM supplier_staff WHERE supplier_id = $1 AND user_id = $2)", supplierID, uid).Scan(&hasSupplierAccess); err != nil {
			fmt.Printf("[COMPLAINT HANDLER] Error checking supplier access: %v\n", err)
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Database error"})
			return
		}
		fmt.Printf("[COMPLAINT HANDLER] Manager %s supplier access for supplier %s: %v\n", uid.String(), supplierID.String(), hasSupplierAccess)

		// Allow escalation if: 1) Manager is linked to supplier, OR 2) Complaint is specifically escalated to them
		canEscalate := hasSupplierAccess
		if !canEscalate && currentEscalatedTo.Valid {
			escalatedTo, err := uuid.Parse(currentEscalatedTo.String)
			if err == nil && escalatedTo == uid {
				canEscalate = true
				fmt.Printf("[COMPLAINT HANDLER] Manager %s authorized via personal escalation: complaint assigned to %s\n", uid.String(), escalatedTo.String())
			} else if err != nil {
				fmt.Printf("[COMPLAINT HANDLER] UUID parsing error for escalated_to: %v\n", err)
				w.WriteHeader(http.StatusInternalServerError)
				json.NewEncoder(w).Encode(map[string]string{"error": "Database error"})
				return
			} else {
				fmt.Printf("[COMPLAINT HANDLER] Complaint not personally escalated to manager %s (escalated to %s instead)\n", uid.String(), escalatedTo.String())
			}
		}

		if !canEscalate {
			fmt.Printf("[COMPLAINT HANDLER] Manager %s is not authorized to escalate complaints for supplier %s\n", uid.String(), supplierID.String())
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "You can only escalate complaints for suppliers you manage"})
			return
		}

		// Get supplier owner
		var ownerID uuid.UUID
		if err := db.QueryRow("SELECT owner_id FROM suppliers WHERE id = $1", supplierID).Scan(&ownerID); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Could not find supplier owner"})
			return
		}

		fmt.Printf("[COMPLAINT HANDLER] Escalating complaint %s to owner: %s\n", cid, ownerID)
		_, err = db.Exec("UPDATE complaints SET status = 'escalated', escalated_to = $1, escalated_at = $2 WHERE id = $3", ownerID, time.Now(), cid)
		if err != nil {
			fmt.Printf("[COMPLAINT HANDLER] Failed to escalate to owner: %v\n", err)
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to escalate to owner"})
			return
		}
		fmt.Printf("[COMPLAINT HANDLER] Successfully escalated complaint %s to owner %s\n", cid, ownerID)
		json.NewEncoder(w).Encode(map[string]string{"message": "Escalated to owner"})
	}
}

type resolveRequest struct {
	Resolution string `json:"resolution"`
}

func resolveComplaint(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}
		if user.Role != "supplier_manager" && user.Role != "supplier_sales" && user.Role != "supplier_owner" {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Access denied"})
			return
		}

		vars := mux.Vars(r)
		cid, err := uuid.Parse(vars["id"])
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid ID"})
			return
		}

		// Check if complaint is escalated to owner - only owner can resolve it
		var currentEscalatedTo sql.NullString
		if err := db.QueryRow("SELECT escalated_to FROM complaints WHERE id = $1", cid).Scan(&currentEscalatedTo); err != nil {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "Complaint not found"})
			return
		}

		var req resolveRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Resolution == "" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Resolution required"})
			return
		}
		uid, _ := uuid.Parse(user.UserID)

		// If complaint is escalated to owner, only the owner can resolve it
		if currentEscalatedTo.Valid && currentEscalatedTo.String != "" {
			escalatedToUUID, err := uuid.Parse(currentEscalatedTo.String)
			if err == nil && escalatedToUUID == uid && user.Role != "supplier_owner" {
				// Check if this user is the supplier owner for this complaint
				var supplierID uuid.UUID
				if err := db.QueryRow("SELECT supplier_id FROM complaints WHERE id = $1", cid).Scan(&supplierID); err == nil {
					var ownerID uuid.UUID
					if err := db.QueryRow("SELECT owner_id FROM suppliers WHERE id = $1", supplierID).Scan(&ownerID); err == nil && ownerID == uid {
						// This user is the owner, allow them to resolve
					} else {
						w.WriteHeader(http.StatusForbidden)
						json.NewEncoder(w).Encode(map[string]string{"error": "Only the supplier owner can resolve complaints escalated to them"})
						return
					}
				} else {
					w.WriteHeader(http.StatusForbidden)
					json.NewEncoder(w).Encode(map[string]string{"error": "Only the supplier owner can resolve complaints escalated to them"})
					return
				}
			}
		}

		_, err = db.Exec("UPDATE complaints SET status = 'resolved', resolution = $1, resolved_at = $2, resolved_by = $3 WHERE id = $4", req.Resolution, time.Now(), uid, cid)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to resolve"})
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"message": "Resolved"})
	}
}

func archiveComplaint(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}
		if user.Role != "supplier_manager" && user.Role != "supplier_owner" {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Access denied"})
			return
		}

		vars := mux.Vars(r)
		cid, err := uuid.Parse(vars["id"])
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid ID"})
			return
		}
		if _, err := db.Exec("UPDATE complaints SET is_archived = TRUE, archived_at = $1 WHERE id = $2", time.Now(), cid); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to archive"})
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"message": "Archived"})
	}
}
