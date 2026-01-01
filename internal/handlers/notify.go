package handlers

import (
	"database/sql"
	"time"

	"github.com/google/uuid"
)

// createNotification inserts a notification for a target user
func createNotification(db *sql.DB, userID uuid.UUID, ntype, title, message string, relatedID *uuid.UUID, relatedType *string) {
	// best-effort; ignore errors to not block main flows
	_, _ = db.Exec(`
        INSERT INTO notifications (user_id, notification_type, title, message, related_entity_id, related_entity_type, created_at)
        VALUES ($1, $2, $3, $4, $5, $6, $7)
    `, userID, ntype, title, message, relatedID, relatedType, time.Now())
}
