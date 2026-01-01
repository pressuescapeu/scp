package handlers

import (
	"api/internal/auth"
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

// RegisterIncidentRoutes registers incident endpoints
func RegisterIncidentRoutes(router *mux.Router, db *sql.DB, jwtSecret string) {
	ir := router.PathPrefix("/incidents").Subrouter()
	ir.Use(auth.AuthMiddleware(jwtSecret))
	ir.HandleFunc("", createIncident(db)).Methods("POST")
	ir.HandleFunc("", listIncidents(db)).Methods("GET")
	ir.HandleFunc("/{id}/status", updateIncidentStatus(db)).Methods("PUT")
}

type createIncidentRequest struct {
	SupplierID   *string `json:"supplier_id,omitempty"`
	ConsumerID   *string `json:"consumer_id,omitempty"`
	OrderID      *string `json:"order_id,omitempty"`
	IncidentType string  `json:"incident_type"`
	Title        string  `json:"title"`
	Description  string  `json:"description"`
}

func createIncident(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}
		var req createIncidentRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Title == "" || req.Description == "" || req.IncidentType == "" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid request body"})
			return
		}

		uid, _ := uuid.Parse(user.UserID)
		var sid, cid, oid *uuid.UUID
		if req.SupplierID != nil && *req.SupplierID != "" {
			if v, err := uuid.Parse(*req.SupplierID); err == nil {
				sid = &v
			}
		}
		if req.ConsumerID != nil && *req.ConsumerID != "" {
			if v, err := uuid.Parse(*req.ConsumerID); err == nil {
				cid = &v
			}
		}
		if req.OrderID != nil && *req.OrderID != "" {
			if v, err := uuid.Parse(*req.OrderID); err == nil {
				oid = &v
			}
		}

		var id uuid.UUID
		err := db.QueryRow(`
            INSERT INTO incidents (incident_number, reporter_id, supplier_id, consumer_id, order_id, incident_type, title, description)
            VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
            RETURNING id
        `, "INC-"+uuid.New().String()[:8], uid, sid, cid, oid, req.IncidentType, req.Title, req.Description).Scan(&id)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to create incident"})
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"id": id.String()})
	}
}

func listIncidents(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}
		uid, _ := uuid.Parse(user.UserID)
		var rows *sql.Rows
		var err error
		switch user.Role {
		case "consumer":
			var consumerID uuid.UUID
			if err := db.QueryRow("SELECT id FROM consumers WHERE user_id = $1", uid).Scan(&consumerID); err != nil {
				w.WriteHeader(http.StatusForbidden)
				json.NewEncoder(w).Encode(map[string]string{"error": "Consumer not found"})
				return
			}
			rows, err = db.Query(`SELECT id, incident_number, reporter_id, supplier_id, consumer_id, order_id, incident_type, title, description, status, created_at, updated_at FROM incidents WHERE consumer_id = $1 ORDER BY created_at DESC`, consumerID)
		case "supplier_owner":
			var supplierID uuid.UUID
			if err := db.QueryRow("SELECT id FROM suppliers WHERE owner_id = $1", uid).Scan(&supplierID); err != nil {
				w.WriteHeader(http.StatusForbidden)
				json.NewEncoder(w).Encode(map[string]string{"error": "Supplier not found"})
				return
			}
			rows, err = db.Query(`SELECT id, incident_number, reporter_id, supplier_id, consumer_id, order_id, incident_type, title, description, status, created_at, updated_at FROM incidents WHERE supplier_id = $1 ORDER BY created_at DESC`, supplierID)
		case "supplier_manager", "supplier_sales":
			var supplierID uuid.UUID
			if err := db.QueryRow("SELECT supplier_id FROM supplier_staff WHERE user_id = $1", uid).Scan(&supplierID); err != nil {
				w.WriteHeader(http.StatusForbidden)
				json.NewEncoder(w).Encode(map[string]string{"error": "Supplier staff not found"})
				return
			}
			rows, err = db.Query(`SELECT id, incident_number, reporter_id, supplier_id, consumer_id, order_id, incident_type, title, description, status, created_at, updated_at FROM incidents WHERE supplier_id = $1 ORDER BY created_at DESC`, supplierID)
		default:
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Role not allowed"})
			return
		}
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Database error"})
			return
		}
		defer rows.Close()
		out := []map[string]interface{}{}
		for rows.Next() {
			var id, reporter, supplier, consumer, order *uuid.UUID
			var number, itype, title, desc, status string
			var createdAt, updatedAt time.Time
			// Some may be NULL: use pointers for scan
			var idv uuid.UUID
			var rep uuid.UUID
			var sup, con, ord *uuid.UUID
			if err := rows.Scan(&idv, &number, &rep, &sup, &con, &ord, &itype, &title, &desc, &status, &createdAt, &updatedAt); err != nil {
				continue
			}
			id = &idv
			reporter = &rep
			supplier = sup
			consumer = con
			order = ord
			out = append(out, map[string]interface{}{
				"id": id, "incident_number": number, "reporter_id": reporter, "supplier_id": supplier, "consumer_id": consumer, "order_id": order,
				"incident_type": itype, "title": title, "description": desc, "status": status, "created_at": createdAt, "updated_at": updatedAt,
			})
		}
		json.NewEncoder(w).Encode(out)
	}
}

type updateIncidentStatusRequest struct {
	Status string `json:"status"`
}

func updateIncidentStatus(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}
		vars := mux.Vars(r)
		iid, err := uuid.Parse(vars["id"])
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid ID"})
			return
		}
		var req updateIncidentStatusRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Status == "" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid body"})
			return
		}

		// Access: owner/manager/sales of supplier; reporter can also update
		uid, _ := uuid.Parse(user.UserID)
		var supplierID, reporterID uuid.UUID
		if err := db.QueryRow("SELECT COALESCE(supplier_id, '00000000-0000-0000-0000-000000000000')::uuid, reporter_id FROM incidents WHERE id = $1", iid).Scan(&supplierID, &reporterID); err != nil {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "Incident not found"})
			return
		}
		allowed := false
		if reporterID == uid {
			allowed = true
		}
		if !allowed {
			switch user.Role {
			case "supplier_owner":
				var exists bool
				_ = db.QueryRow("SELECT EXISTS(SELECT 1 FROM suppliers WHERE id = $1 AND owner_id = $2)", supplierID, uid).Scan(&exists)
				allowed = exists
			case "supplier_manager", "supplier_sales":
				var exists bool
				_ = db.QueryRow("SELECT EXISTS(SELECT 1 FROM supplier_staff WHERE supplier_id = $1 AND user_id = $2)", supplierID, uid).Scan(&exists)
				allowed = exists
			}
		}
		if !allowed {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Access denied"})
			return
		}

		if _, err := db.Exec("UPDATE incidents SET status = $1, updated_at = $2 WHERE id = $3", req.Status, time.Now(), iid); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to update status"})
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"message": "Status updated"})
	}
}
