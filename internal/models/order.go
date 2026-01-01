package models

import (
	"time"

	"github.com/google/uuid"
)

// OrderStatus constants
const (
	OrderStatusPending   = "pending"
	OrderStatusAccepted  = "accepted"
	OrderStatusRejected  = "rejected"
	OrderStatusPreparing = "preparing"
	OrderStatusShipped   = "shipped"
	OrderStatusDelivered = "delivered"
	OrderStatusCancelled = "cancelled"
)

// Order represents an order placed by a consumer to a supplier
type Order struct {
	ID             uuid.UUID  `json:"id" db:"id"`
	OrderNumber    string     `json:"order_number" db:"order_number"`
	SupplierID     uuid.UUID  `json:"supplier_id" db:"supplier_id"`
	ConsumerID     uuid.UUID  `json:"consumer_id" db:"consumer_id"`
	CreatedByUser  uuid.UUID  `json:"created_by_user" db:"created_by_user"` // user who created the order
	Status         string     `json:"status" db:"status"`
	DeliveryMethod string     `json:"delivery_method" db:"delivery_method"`
	DeliveryAddress string    `json:"delivery_address" db:"delivery_address"`
	DeliveryDate   *time.Time `json:"delivery_date,omitempty" db:"delivery_date"`
	Subtotal       float64    `json:"subtotal" db:"subtotal"`
	DiscountAmount float64    `json:"discount_amount" db:"discount_amount"`
	TotalAmount    float64    `json:"total_amount" db:"total_amount"`
	Comment        string     `json:"comment,omitempty" db:"comment"`
	CreatedAt      time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at" db:"updated_at"`
	IsDeleted      bool       `json:"is_deleted" db:"is_deleted"`
	DeletedAt      *time.Time `json:"deleted_at,omitempty" db:"deleted_at"`
}

// OrderItem represents a single line in an order.
// It stores snapshot info (product name, unit) to retain history even if product changes later.
type OrderItem struct {
	ID         uuid.UUID `json:"id" db:"id"`
	OrderID    uuid.UUID `json:"order_id" db:"order_id"`
	ProductID  uuid.UUID `json:"product_id" db:"product_id"`
	ProductName string   `json:"product_name" db:"product_name"` // snapshot
	Unit       string    `json:"unit" db:"unit"`
	Quantity   float64   `json:"quantity" db:"quantity"`
	UnitPrice  float64   `json:"unit_price" db:"unit_price"`
	LineTotal  float64   `json:"line_total" db:"line_total"` // quantity * unit_price
	CreatedAt  time.Time `json:"created_at" db:"created_at"`
}

// OrderWithItems is a convenience struct when returning order + its items in a response.
type OrderWithItems struct {
	Order
	Items []OrderItem `json:"items"`
}

// CreateOrderRequest is the payload expected when a consumer places an order.
type CreateOrderRequest struct {
	ConsumerID     uuid.UUID `json:"consumer_id"`
	DeliveryMethod string    `json:"delivery_method,omitempty"`
	DeliveryAddress string   `json:"delivery_address,omitempty"`
	DeliveryDate   *time.Time `json:"delivery_date,omitempty"`
	Comment        string    `json:"comment,omitempty"`
	Items          []struct {
		ProductID uuid.UUID `json:"product_id"`
		Quantity  float64   `json:"quantity"`
	} `json:"items"`
}

// UpdateOrderRequest allows partial updates to order metadata or status by supplier/manager.
type UpdateOrderRequest struct {
	Status         *string    `json:"status,omitempty"`          // use OrderStatus* constants
	DeliveryMethod *string    `json:"delivery_method,omitempty"`
	DeliveryAddress *string   `json:"delivery_address,omitempty"`
	DeliveryDate   **time.Time `json:"delivery_date,omitempty"` // pointer-to-pointer to allow null
	Comment        *string    `json:"comment,omitempty"`
	// Note: changing items typically not allowed; if you need to support it, implement separate endpoints
}

// AcceptRejectRequest is used by supplier to accept or reject with optional reason
type AcceptRejectRequest struct {
	Reason string `json:"reason,omitempty"`
}
