package models

import (
	"time"

	"github.com/google/uuid"
)

// Consumer represents a consumer company
type Consumer struct {
	ID                         uuid.UUID  `json:"id" db:"id"`
	UserID                     uuid.UUID  `json:"user_id" db:"user_id"`
	BusinessName               string     `json:"business_name" db:"business_name"`
	ConsumerType               string     `json:"consumer_type" db:"consumer_type"` // restaurant, hotel, other
	BusinessRegistrationNumber string     `json:"business_registration_number,omitempty" db:"business_registration_number"`
	TaxID                      string     `json:"tax_id,omitempty" db:"tax_id"`
	Address                    string     `json:"address,omitempty" db:"address"`
	City                       string     `json:"city,omitempty" db:"city"`
	Country                    string     `json:"country,omitempty" db:"country"`
	PostalCode                 string     `json:"postal_code,omitempty" db:"postal_code"`
	Phone                      string     `json:"phone,omitempty" db:"phone"`
	Email                      string     `json:"email,omitempty" db:"email"`
	Status                     string     `json:"status" db:"status"` // active, inactive, suspended
	CreatedAt                  time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt                  time.Time  `json:"updated_at" db:"updated_at"`
	IsDeleted                  bool       `json:"is_deleted" db:"is_deleted"`
	DeletedAt                  *time.Time `json:"deleted_at,omitempty" db:"deleted_at"`
}

// CreateConsumerRequest represents the request body for creating a consumer
type CreateConsumerRequest struct {
	BusinessName               string `json:"business_name"`
	ConsumerType               string `json:"consumer_type"` // restaurant, hotel, other
	BusinessRegistrationNumber string `json:"business_registration_number,omitempty"`
	TaxID                      string `json:"tax_id,omitempty"`
	Address                    string `json:"address,omitempty"`
	City                       string `json:"city,omitempty"`
	Country                    string `json:"country,omitempty"`
	PostalCode                 string `json:"postal_code,omitempty"`
	Phone                      string `json:"phone,omitempty"`
	Email                      string `json:"email,omitempty"`
}

// UpdateConsumerRequest represents the request body for updating a consumer
type UpdateConsumerRequest struct {
	BusinessName               string `json:"business_name,omitempty"`
	ConsumerType               string `json:"consumer_type,omitempty"`
	BusinessRegistrationNumber string `json:"business_registration_number,omitempty"`
	TaxID                      string `json:"tax_id,omitempty"`
	Address                    string `json:"address,omitempty"`
	City                       string `json:"city,omitempty"`
	Country                    string `json:"country,omitempty"`
	PostalCode                 string `json:"postal_code,omitempty"`
	Phone                      string `json:"phone,omitempty"`
	Email                      string `json:"email,omitempty"`
	Status                     string `json:"status,omitempty"`
}

// ConsumerWithUser represents a consumer with user information
type ConsumerWithUser struct {
	Consumer
	UserEmail    string `json:"user_email" db:"user_email"`
	UserFullName string `json:"user_full_name" db:"user_full_name"`
}
