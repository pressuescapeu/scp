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

// RegisterNotificationRoutes registers endpoints to fetch and mark notifications
func RegisterNotificationRoutes(router *mux.Router, db *sql.DB, jwtSecret string) {
	nr := router.PathPrefix("/notifications").Subrouter()
	nr.Use(auth.AuthMiddleware(jwtSecret))
	nr.HandleFunc("", listNotifications(db)).Methods("GET")
	nr.HandleFunc("/{id}/read", markNotificationRead(db)).Methods("PUT")
}

func listNotifications(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}
		uid, _ := uuid.Parse(user.UserID)
		onlyUnread := r.URL.Query().Get("unread") == "true"
		query := `SELECT id, notification_type, title, message, related_entity_id, related_entity_type, is_read, created_at, read_at FROM notifications WHERE user_id = $1`
		if onlyUnread {
			query += " AND is_read = false"
		}
		query += " ORDER BY created_at DESC LIMIT 200"
		rows, err := db.Query(query, uid)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Database error"})
			return
		}
		defer rows.Close()
		out := []map[string]interface{}{}
		for rows.Next() {
			var id uuid.UUID
			var ntype, title, message string
			var rid *uuid.UUID
			var rtype *string
			var isRead bool
			var createdAt time.Time
			var readAt *time.Time
			if err := rows.Scan(&id, &ntype, &title, &message, &rid, &rtype, &isRead, &createdAt, &readAt); err != nil {
				continue
			}
			out = append(out, map[string]interface{}{
				"id": id, "notification_type": ntype, "title": title, "message": message,
				"related_entity_id": rid, "related_entity_type": rtype,
				"is_read": isRead, "created_at": createdAt, "read_at": readAt,
			})
		}
		json.NewEncoder(w).Encode(out)
	}
}

func markNotificationRead(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}
		uid, _ := uuid.Parse(user.UserID)
		vars := mux.Vars(r)
		nid, err := uuid.Parse(vars["id"])
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid ID"})
			return
		}
		// Only allow marking own notifications
		if _, err := db.Exec("UPDATE notifications SET is_read = TRUE, read_at = $1 WHERE id = $2 AND user_id = $3", time.Now(), nid, uid); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to mark read"})
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"message": "Marked as read"})
	}
}
