package models

import (
    "time"

    "github.com/google/uuid"
)

//
// PRODUCT MODEL (matches DB schema)
// ---------------------------------
// Table: products
// Fields from migration:
// - name, description, sku
// - unit (enum), unit_price, minimum_order_quantity
// - stock_quantity, discount_percentage
// - status (enum), category
// - created_at, updated_at
//

// Product represents a supplier product
type Product struct {
    ID                     uuid.UUID  `json:"id" db:"id"`
    SupplierID             uuid.UUID  `json:"supplier_id" db:"supplier_id"`
    Name                   string     `json:"name" db:"name"`
    Description            string     `json:"description" db:"description"`
    SKU                    string     `json:"sku" db:"sku"`
    Unit                   string     `json:"unit" db:"unit"` // enum: kg, g, l, ml, pcs, box, pack
    UnitPrice              float64    `json:"unit_price" db:"unit_price"`
    MinimumOrderQuantity   float64    `json:"minimum_order_quantity" db:"minimum_order_quantity"`
    StockQuantity          float64    `json:"stock_quantity" db:"stock_quantity"`
    DiscountPercentage     float64    `json:"discount_percentage" db:"discount_percentage"`
    Status                 string     `json:"status" db:"status"` // active, inactive, out_of_stock
    Category               string     `json:"category" db:"category"`
    ImageURL               string     `json:"image_url" db:"image_url"`
    LeadTimeDays           int        `json:"lead_time_days" db:"lead_time_days"`
    CreatedAt              time.Time  `json:"created_at" db:"created_at"`
    UpdatedAt              time.Time  `json:"updated_at" db:"updated_at"`
    IsDeleted              bool       `json:"is_deleted" db:"is_deleted"`
    DeletedAt              *time.Time `json:"deleted_at,omitempty" db:"deleted_at"`
}

//
// REQUEST MODELS
// ---------------------------------
// These structs are used for JSON input validation
// in POST (Create) and PUT/PATCH (Update) handlers.
//

// CreateProductRequest represents incoming request body when creating a product
type CreateProductRequest struct {
    Name                 string  `json:"name"`
    Description          string  `json:"description,omitempty"`
    SKU                  string  `json:"sku,omitempty"`
    Unit                 string  `json:"unit"` // required: kg, g, l, ml, pcs, box, pack
    UnitPrice            float64 `json:"unit_price"`
    MinimumOrderQuantity float64 `json:"minimum_order_quantity,omitempty"`
    StockQuantity        float64 `json:"stock_quantity,omitempty"`
    DiscountPercentage   float64 `json:"discount_percentage,omitempty"`
    Status               string  `json:"status,omitempty"`    // active, inactive, out_of_stock
    Category             string  `json:"category,omitempty"` // vegetables, meat, dairy, etc.
    ImageURL             string  `json:"image_url,omitempty"`
    LeadTimeDays         int     `json:"lead_time_days,omitempty"`
}

// UpdateProductRequest allows partial updates (PATCH/PUT)
type UpdateProductRequest struct {
    Name                 *string  `json:"name,omitempty"`
    Description          *string  `json:"description,omitempty"`
    SKU                  *string  `json:"sku,omitempty"`
    Unit                 *string  `json:"unit,omitempty"`
    UnitPrice            *float64 `json:"unit_price,omitempty"`
    MinimumOrderQuantity *float64 `json:"minimum_order_quantity,omitempty"`
    StockQuantity        *float64 `json:"stock_quantity,omitempty"`
    DiscountPercentage   *float64 `json:"discount_percentage,omitempty"`
    Status               *string  `json:"status,omitempty"`
    Category             *string  `json:"category,omitempty"`
    ImageURL             *string  `json:"image_url,omitempty"`
    LeadTimeDays         *int     `json:"lead_time_days,omitempty"`
}
