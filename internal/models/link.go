package models

import (
	"time"

	"github.com/google/uuid"
)

// Link represents a RELATIONSHIP between a SUPPLIER and a CONSUMER
type Link struct {
	ID                uuid.UUID  `json:"id" db:"id"`
	SupplierID        uuid.UUID  `json:"supplier_id" db:"supplier_id"`
	ConsumerID        uuid.UUID  `json:"consumer_id" db:"consumer_id"`
	Status            string     `json:"status" db:"status"` // pending, accepted, rejected, blocked
	RequestedByUserID uuid.UUID  `json:"requested_by_user_id" db:"requested_by_user_id"`
	RespondedByUserID *uuid.UUID `json:"responded_by_user_id,omitempty" db:"responded_by_user_id"`
	RequestedAt       time.Time  `json:"requested_at" db:"requested_at"`
	RespondedAt       *time.Time `json:"responded_at,omitempty" db:"responded_at"`
	CreatedAt         time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at" db:"updated_at"`
	IsDeleted         bool       `json:"is_deleted" db:"is_deleted"`
	DeletedAt         *time.Time `json:"deleted_at,omitempty" db:"deleted_at"`
}

// CreateLinkRequest is the request body for creating a link
type CreateLinkRequest struct {
	SupplierID uuid.UUID `json:"supplier_id"`
}

// UpdateLinkRequest is the request body for updating link status
type UpdateLinkRequest struct {
	Status string `json:"status"` // accepted, rejected, blocked
}

// LinkWithDetails is a link with supplier and consumer information
type LinkWithDetails struct {
	Link
	SupplierName string `json:"supplier_name"`
	ConsumerName string `json:"consumer_name"`
}
