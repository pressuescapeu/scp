package handlers

import (
	"api/internal/auth"
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

// RegisterChatRoutes registers messaging endpoints
func RegisterChatRoutes(router *mux.Router, db *sql.DB, jwtSecret string) {
	chat := router.PathPrefix("/chats").Subrouter()
	chat.Use(auth.AuthMiddleware(jwtSecret))

	// send a message between a supplier and consumer
	chat.HandleFunc("/{supplier_id}/{consumer_id}/messages", sendMessage(db)).Methods("POST")
	// list messages in conversation
	chat.HandleFunc("/{supplier_id}/{consumer_id}/messages", listMessages(db)).Methods("GET")
	// mark messages as read up to a specific message
	chat.HandleFunc("/{supplier_id}/{consumer_id}/read", markRead(db)).Methods("PUT")
}

type sendMessageRequest struct {
	MessageType string  `json:"message_type"`
	Content     *string `json:"content,omitempty"`
	FileURL     *string `json:"file_url,omitempty"`
	ProductID   *string `json:"product_id,omitempty"`
}

// sendMessage inserts a new message. Recipient is inferred by role:
// - consumer -> recipient is supplier owner
// - supplier staff/owner -> recipient is consumer's user
func sendMessage(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}

		vars := mux.Vars(r)
		supplierID, err := uuid.Parse(vars["supplier_id"])
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid supplier ID"})
			return
		}
		consumerID, err := uuid.Parse(vars["consumer_id"])
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid consumer ID"})
			return
		}

		// verify link exists and is accepted
		var linkAccepted bool
		if err := db.QueryRow(
			"SELECT EXISTS(SELECT 1 FROM links WHERE supplier_id = $1 AND consumer_id = $2 AND status = 'accepted')",
			supplierID, consumerID,
		).Scan(&linkAccepted); err != nil || !linkAccepted {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "No accepted link between supplier and consumer"})
			return
		}

		// access control and recipient resolution
		senderID, _ := uuid.Parse(user.UserID)
		var recipientID uuid.UUID

		switch user.Role {
		case "consumer":
			// ensure this consumer belongs to user
			var ownedConsumer uuid.UUID
			if err := db.QueryRow("SELECT id FROM consumers WHERE id = $1 AND user_id = $2 AND is_deleted = false", consumerID, senderID).Scan(&ownedConsumer); err != nil {
				w.WriteHeader(http.StatusForbidden)
				json.NewEncoder(w).Encode(map[string]string{"error": "Access denied"})
				return
			}
			// recipient is supplier owner
			if err := db.QueryRow("SELECT owner_id FROM suppliers WHERE id = $1 AND is_deleted = false", supplierID).Scan(&recipientID); err != nil {
				w.WriteHeader(http.StatusNotFound)
				json.NewEncoder(w).Encode(map[string]string{"error": "Supplier not found"})
				return
			}
		case "supplier_owner", "supplier_manager", "supplier_sales":
			// verify staff belongs to supplier (owner or staff)
			var hasAccess bool
			if user.Role == "supplier_owner" {
				if err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM suppliers WHERE id = $1 AND owner_id = $2)", supplierID, senderID).Scan(&hasAccess); err != nil || !hasAccess {
					w.WriteHeader(http.StatusForbidden)
					json.NewEncoder(w).Encode(map[string]string{"error": "Access denied"})
					return
				}
			} else {
				if err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM supplier_staff WHERE supplier_id = $1 AND user_id = $2)", supplierID, senderID).Scan(&hasAccess); err != nil || !hasAccess {
					w.WriteHeader(http.StatusForbidden)
					json.NewEncoder(w).Encode(map[string]string{"error": "Access denied"})
					return
				}
			}
			// recipient is consumer's user
			if err := db.QueryRow("SELECT user_id FROM consumers WHERE id = $1 AND is_deleted = false", consumerID).Scan(&recipientID); err != nil {
				w.WriteHeader(http.StatusNotFound)
				json.NewEncoder(w).Encode(map[string]string{"error": "Consumer not found"})
				return
			}
		default:
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Role not allowed to send messages"})
			return
		}

		var req sendMessageRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid request body"})
			return
		}

		msgType := req.MessageType
		if msgType == "" {
			msgType = "text"
		}

		var productID *uuid.UUID
		if req.ProductID != nil && *req.ProductID != "" {
			if pid, err := uuid.Parse(*req.ProductID); err == nil {
				productID = &pid
			}
		}

		// insert message
		var (
			messageID uuid.UUID
			createdAt time.Time
			status    string
		)

		err = db.QueryRow(`
            INSERT INTO messages (
                sender_id, recipient_id, supplier_id, consumer_id,
                message_type, content, file_url, product_id
            ) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
            RETURNING id, created_at, status
        `,
			senderID, recipientID, supplierID, consumerID,
			msgType, req.Content, req.FileURL, productID,
		).Scan(&messageID, &createdAt, &status)

		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to send message"})
			return
		}

		// create notification for recipient
		nType := "new_message"
		title := "New message"
		msg := "You have received a new message"
		relatedType := "message"
		createNotification(db, recipientID, nType, title, msg, &messageID, &relatedType)

		json.NewEncoder(w).Encode(map[string]interface{}{
			"id":           messageID,
			"sender_id":    senderID,
			"recipient_id": recipientID,
			"supplier_id":  supplierID,
			"consumer_id":  consumerID,
			"message_type": msgType,
			"content":      req.Content,
			"file_url":     req.FileURL,
			"product_id":   productID,
			"status":       status,
			"created_at":   createdAt,
		})
	}
}

// listMessages returns paginated messages for a supplier-consumer conversation
func listMessages(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}

		vars := mux.Vars(r)
		supplierID, err := uuid.Parse(vars["supplier_id"])
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid supplier ID"})
			return
		}
		consumerID, err := uuid.Parse(vars["consumer_id"])
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid consumer ID"})
			return
		}

		// access control similar to sendMessage
		uid, _ := uuid.Parse(user.UserID)
		switch user.Role {
		case "consumer":
			if err := db.QueryRow("SELECT 1 FROM consumers WHERE id = $1 AND user_id = $2 AND is_deleted = false", consumerID, uid).Scan(new(int)); err != nil {
				w.WriteHeader(http.StatusForbidden)
				json.NewEncoder(w).Encode(map[string]string{"error": "Access denied"})
				return
			}
		case "supplier_owner":
			if err := db.QueryRow("SELECT 1 FROM suppliers WHERE id = $1 AND owner_id = $2 AND is_deleted = false", supplierID, uid).Scan(new(int)); err != nil {
				w.WriteHeader(http.StatusForbidden)
				json.NewEncoder(w).Encode(map[string]string{"error": "Access denied"})
				return
			}
		case "supplier_manager", "supplier_sales":
			if err := db.QueryRow("SELECT 1 FROM supplier_staff WHERE supplier_id = $1 AND user_id = $2", supplierID, uid).Scan(new(int)); err != nil {
				w.WriteHeader(http.StatusForbidden)
				json.NewEncoder(w).Encode(map[string]string{"error": "Access denied"})
				return
			}
		default:
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Role not allowed"})
			return
		}

		// pagination
		limit := 50
		if qs := r.URL.Query().Get("page_size"); qs != "" {
			if n, err := strconv.Atoi(qs); err == nil && n > 0 && n <= 200 {
				limit = n
			}
		}
		beforeID := r.URL.Query().Get("before_id")

		var rows *sql.Rows
		if beforeID != "" {
			// fetch created_at of beforeID for cursor
			var cutoff time.Time
			if err := db.QueryRow("SELECT created_at FROM messages WHERE id = $1", beforeID).Scan(&cutoff); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]string{"error": "Invalid before_id"})
				return
			}
			rows, err = db.Query(`
                SELECT id, sender_id, recipient_id, supplier_id, consumer_id,
                       message_type, content, file_url, product_id, status, created_at, read_at
                FROM messages
                WHERE supplier_id = $1 AND consumer_id = $2 AND created_at < $3
                ORDER BY created_at DESC
                LIMIT $4
            `, supplierID, consumerID, cutoff, limit)
		} else {
			rows, err = db.Query(`
                SELECT id, sender_id, recipient_id, supplier_id, consumer_id,
                       message_type, content, file_url, product_id, status, created_at, read_at
                FROM messages
                WHERE supplier_id = $1 AND consumer_id = $2
                ORDER BY created_at DESC
                LIMIT $3
            `, supplierID, consumerID, limit)
		}
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to list messages"})
			return
		}
		defer rows.Close()

		out := []map[string]interface{}{}
		for rows.Next() {
			var (
				id        uuid.UUID
				sid       uuid.UUID
				rid       uuid.UUID
				sup       uuid.UUID
				con       uuid.UUID
				mtype     string
				content   *string
				fileURL   *string
				productID *uuid.UUID
				status    string
				createdAt time.Time
				readAt    *time.Time
			)
			if err := rows.Scan(&id, &sid, &rid, &sup, &con, &mtype, &content, &fileURL, &productID, &status, &createdAt, &readAt); err != nil {
				continue
			}
			out = append(out, map[string]interface{}{
				"id": id, "sender_id": sid, "recipient_id": rid,
				"supplier_id": sup, "consumer_id": con,
				"message_type": mtype, "content": content, "file_url": fileURL,
				"product_id": productID, "status": status,
				"created_at": createdAt, "read_at": readAt,
			})
		}

		json.NewEncoder(w).Encode(out)
	}
}

type markReadRequest struct {
	UpToMessageID string `json:"up_to_message_id"`
}

// markRead marks messages addressed to the current user as read up to a given message
func markRead(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}

		vars := mux.Vars(r)
		supplierID, err := uuid.Parse(vars["supplier_id"])
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid supplier ID"})
			return
		}
		consumerID, err := uuid.Parse(vars["consumer_id"])
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid consumer ID"})
			return
		}

		// access control: user must be part of conversation
		uid, _ := uuid.Parse(user.UserID)
		allowed := false
		switch user.Role {
		case "consumer":
			var exists bool
			if err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM consumers WHERE id = $1 AND user_id = $2)", consumerID, uid).Scan(&exists); err == nil && exists {
				allowed = true
			}
		case "supplier_owner":
			var exists bool
			if err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM suppliers WHERE id = $1 AND owner_id = $2)", supplierID, uid).Scan(&exists); err == nil && exists {
				allowed = true
			}
		case "supplier_manager", "supplier_sales":
			var exists bool
			if err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM supplier_staff WHERE supplier_id = $1 AND user_id = $2)", supplierID, uid).Scan(&exists); err == nil && exists {
				allowed = true
			}
		}
		if !allowed {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Access denied"})
			return
		}

		var req markReadRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.UpToMessageID == "" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid request body"})
			return
		}

		// cutoff by timestamp of the provided message
		var cutoff time.Time
		if err := db.QueryRow("SELECT created_at FROM messages WHERE id = $1", req.UpToMessageID).Scan(&cutoff); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "up_to_message_id not found"})
			return
		}

		// mark as read only messages addressed to this user in the conversation
		if _, err := db.Exec(`
            UPDATE messages
            SET status = 'read', read_at = $1
            WHERE supplier_id = $2 AND consumer_id = $3 AND recipient_id = $4 AND created_at <= $5 AND status <> 'read'
        `, time.Now(), supplierID, consumerID, uid, cutoff); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to mark read"})
			return
		}

		json.NewEncoder(w).Encode(map[string]string{"message": "Messages marked as read"})
	}
}
