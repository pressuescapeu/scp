package models

import (
	"time"

	"github.com/google/uuid"
)

// Supplier represents a supplier company
type Supplier struct {
	ID                         uuid.UUID  `json:"id" db:"id"`
	OwnerID                    uuid.UUID  `json:"owner_id" db:"owner_id"`
	CompanyName                string     `json:"company_name" db:"company_name"`
	BusinessRegistrationNumber string     `json:"business_registration_number,omitempty" db:"business_registration_number"`
	TaxID                      string     `json:"tax_id,omitempty" db:"tax_id"`
	Address                    string     `json:"address,omitempty" db:"address"`
	City                       string     `json:"city,omitempty" db:"city"`
	Country                    string     `json:"country,omitempty" db:"country"`
	PostalCode                 string     `json:"postal_code,omitempty" db:"postal_code"`
	Phone                      string     `json:"phone,omitempty" db:"phone"`
	Email                      string     `json:"email,omitempty" db:"email"`
	Website                    string     `json:"website,omitempty" db:"website"`
	Description                string     `json:"description,omitempty" db:"description"`
	Status                     string     `json:"status" db:"status"` // active, inactive, suspended
	CreatedAt                  time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt                  time.Time  `json:"updated_at" db:"updated_at"`
	IsDeleted                  bool       `json:"is_deleted" db:"is_deleted"`
	DeletedAt                  *time.Time `json:"deleted_at,omitempty" db:"deleted_at"`
}

// CreateSupplierRequest represents the request body for creating a supplier
type CreateSupplierRequest struct {
	CompanyName                string `json:"company_name"`
	BusinessRegistrationNumber string `json:"business_registration_number,omitempty"`
	TaxID                      string `json:"tax_id,omitempty"`
	Address                    string `json:"address,omitempty"`
	City                       string `json:"city,omitempty"`
	Country                    string `json:"country,omitempty"`
	PostalCode                 string `json:"postal_code,omitempty"`
	Phone                      string `json:"phone,omitempty"`
	Email                      string `json:"email,omitempty"`
	Website                    string `json:"website,omitempty"`
	Description                string `json:"description,omitempty"`
}

// UpdateSupplierRequest represents the request body for updating a supplier
type UpdateSupplierRequest struct {
	CompanyName                string `json:"company_name,omitempty"`
	BusinessRegistrationNumber string `json:"business_registration_number,omitempty"`
	TaxID                      string `json:"tax_id,omitempty"`
	Address                    string `json:"address,omitempty"`
	City                       string `json:"city,omitempty"`
	Country                    string `json:"country,omitempty"`
	PostalCode                 string `json:"postal_code,omitempty"`
	Phone                      string `json:"phone,omitempty"`
	Email                      string `json:"email,omitempty"`
	Website                    string `json:"website,omitempty"`
	Description                string `json:"description,omitempty"`
	Status                     string `json:"status,omitempty"`
}

// SupplierStaff represents a staff member linked to a supplier
type SupplierStaff struct {
	ID         uuid.UUID `json:"id" db:"id"`
	SupplierID uuid.UUID `json:"supplier_id" db:"supplier_id"`
	UserID     uuid.UUID `json:"user_id" db:"user_id"`
	CreatedBy  uuid.UUID `json:"created_by" db:"created_by"`
	CreatedAt  time.Time `json:"created_at" db:"created_at"`
	IsActive   bool      `json:"is_active" db:"is_active"`

	// Joined fields from users table
	UserEmail    string `json:"user_email,omitempty" db:"user_email"`
	UserFullName string `json:"user_full_name,omitempty" db:"user_full_name"`
	UserRole     string `json:"user_role,omitempty" db:"user_role"`
}

// AddStaffRequest represents the request body for adding staff to a supplier
type AddStaffRequest struct {
	UserEmail string `json:"user_email"` // Email of the user to add
}

// SupplierWithOwner represents a supplier with owner information
type SupplierWithOwner struct {
	Supplier
	OwnerEmail    string `json:"owner_email" db:"owner_email"`
	OwnerFullName string `json:"owner_full_name" db:"owner_full_name"`
}
