package handlers

import (
	"api/internal/auth"
	"api/internal/models"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

// RegisterOrderRoutes registers all order-related routes
func RegisterOrderRoutes(router *mux.Router, db *sql.DB, jwtSecret string) {
	// all order routes require authentication
	orderRouter := router.PathPrefix("/orders").Subrouter()
	orderRouter.Use(auth.AuthMiddleware(jwtSecret))

	// Order operations
	orderRouter.HandleFunc("", createOrder(db)).Methods("POST")
	orderRouter.HandleFunc("", listOrders(db)).Methods("GET")
	orderRouter.HandleFunc("/history", getOrderHistory(db)).Methods("GET")
	orderRouter.HandleFunc("/{id}", getOrder(db)).Methods("GET")
	orderRouter.HandleFunc("/{id}/accept", acceptOrder(db)).Methods("PUT")
	orderRouter.HandleFunc("/{id}/reject", rejectOrder(db)).Methods("PUT")
	orderRouter.HandleFunc("/{id}/status", updateOrderStatus(db)).Methods("PUT")
}

// createOrder allows a consumer to place an order
func createOrder(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// get authenticated user
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}

		// only consumers can create orders
		if user.Role != "consumer" {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Only consumers can place orders"})
			return
		}

		// parse request body
		var req models.CreateOrderRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid request body"})
			return
		}

		// validate required fields
		if len(req.Items) == 0 {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Order must have at least one item"})
			return
		}

		// get consumer_id for this user
		userID, _ := uuid.Parse(user.UserID)
		var consumerID uuid.UUID
		err := db.QueryRow("SELECT id FROM consumers WHERE user_id = $1 AND is_deleted = false", userID).Scan(&consumerID)
		if err == sql.ErrNoRows {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "Consumer profile not found"})
			return
		}
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Database error"})
			return
		}

		// determine supplier from the first product, ensure all items belong to same supplier
		var supplierID uuid.UUID
		{
			var firstSupplierID uuid.UUID
			err = db.QueryRow("SELECT supplier_id FROM products WHERE id = $1 AND is_deleted = false", req.Items[0].ProductID).Scan(&firstSupplierID)
			if err == sql.ErrNoRows {
				w.WriteHeader(http.StatusNotFound)
				json.NewEncoder(w).Encode(map[string]string{"error": fmt.Sprintf("Product %s not found", req.Items[0].ProductID)})
				return
			}
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				json.NewEncoder(w).Encode(map[string]string{"error": "Database error"})
				return
			}
			supplierID = firstSupplierID
		}

		// verify link exists and is accepted between consumer and derived supplier
		var linkStatus string
		err = db.QueryRow("SELECT status FROM links WHERE supplier_id = $1 AND consumer_id = $2 AND is_deleted = false", supplierID, consumerID).Scan(&linkStatus)
		if err == sql.ErrNoRows || linkStatus != "accepted" {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "You must have an accepted link with this supplier to place orders"})
			return
		}

		// verify all products belong to the same supplier and are available
		for _, item := range req.Items {
			var productSupplierID uuid.UUID
			var stockQuantity float64
			var productStatus string
			err = db.QueryRow(`
				SELECT supplier_id, stock_quantity, status 
				FROM products 
				WHERE id = $1 AND is_deleted = false
			`, item.ProductID).Scan(&productSupplierID, &stockQuantity, &productStatus)

			if err == sql.ErrNoRows {
				w.WriteHeader(http.StatusNotFound)
				json.NewEncoder(w).Encode(map[string]string{"error": fmt.Sprintf("Product %s not found", item.ProductID)})
				return
			}
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				json.NewEncoder(w).Encode(map[string]string{"error": "Database error"})
				return
			}

			if productSupplierID != supplierID {
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]string{"error": fmt.Sprintf("Product %s does not belong to the same supplier", item.ProductID)})
				return
			}

			if productStatus != "active" {
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]string{"error": fmt.Sprintf("Product %s is not available", item.ProductID)})
				return
			}

			if stockQuantity < item.Quantity {
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]string{"error": fmt.Sprintf("Insufficient stock for product %s", item.ProductID)})
				return
			}
		}

		// generate order number (simple: timestamp + random)
		orderNumber := fmt.Sprintf("ORD-%d-%s", time.Now().Unix(), uuid.New().String()[:8])

		// calculate totals
		subtotal := 0.0
		for _, item := range req.Items {
			var unitPrice, discountPercentage float64
			err = db.QueryRow("SELECT unit_price, discount_percentage FROM products WHERE id = $1", item.ProductID).Scan(&unitPrice, &discountPercentage)
			if err != nil {
				continue
			}
			itemTotal := unitPrice * item.Quantity
			itemTotal -= itemTotal * (discountPercentage / 100)
			subtotal += itemTotal
		}

		// no request-level discount in model; default to 0
		discountAmount := 0.0
		totalAmount := subtotal

		// start transaction
		tx, err := db.Begin()
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to start transaction"})
			return
		}
		defer tx.Rollback()

		// create order
		var orderID uuid.UUID
		err = tx.QueryRow(`
			INSERT INTO orders (
				order_number, supplier_id, consumer_id, created_by_user,
				status, delivery_method, delivery_address, delivery_date,
				subtotal, discount_amount, total_amount, comment
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
			RETURNING id
		`, orderNumber, supplierID, consumerID, userID,
			models.OrderStatusPending, req.DeliveryMethod, req.DeliveryAddress, req.DeliveryDate,
			subtotal, discountAmount, totalAmount, req.Comment).Scan(&orderID)

		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to create order"})
			return
		}

		// create order items
		for _, item := range req.Items {
			var productName, productUnit string
			var unitPrice, discountPercentage float64
			err = tx.QueryRow(`
				SELECT name, unit, unit_price, discount_percentage 
				FROM products WHERE id = $1
			`, item.ProductID).Scan(&productName, &productUnit, &unitPrice, &discountPercentage)

			if err != nil {
				continue
			}

			discountedPrice := unitPrice * (1 - discountPercentage/100)
			itemTotal := discountedPrice * item.Quantity

			_, err = tx.Exec(`
				INSERT INTO order_items (
					order_id, product_id, quantity, unit_price, 
					discount_percentage, line_total, product_name, product_unit
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			`, orderID, item.ProductID, item.Quantity, unitPrice,
				discountPercentage, itemTotal, productName, productUnit)

			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				json.NewEncoder(w).Encode(map[string]string{"error": "Failed to create order items"})
				return
			}
		}

		// commit transaction
		if err = tx.Commit(); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to commit transaction"})
			return
		}

		// get created order with items
		var order models.Order
		err = db.QueryRow(`
			SELECT id, order_number, supplier_id, consumer_id, created_by_user,
				   status, delivery_method, delivery_address, delivery_date,
				   subtotal, discount_amount, total_amount, comment,
				   created_at, updated_at
			FROM orders WHERE id = $1
		`, orderID).Scan(
			&order.ID, &order.OrderNumber, &order.SupplierID, &order.ConsumerID, &order.CreatedByUser,
			&order.Status, &order.DeliveryMethod, &order.DeliveryAddress, &order.DeliveryDate,
			&order.Subtotal, &order.DiscountAmount, &order.TotalAmount, &order.Comment,
			&order.CreatedAt, &order.UpdatedAt,
		)

		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Order created but failed to retrieve"})
			return
		}

		// notify supplier owner about new order (best-effort)
		var ownerID uuid.UUID
		if err := db.QueryRow("SELECT owner_id FROM suppliers WHERE id = $1", order.SupplierID).Scan(&ownerID); err == nil {
			relatedType := "order"
			createNotification(db, ownerID, "new_order", "New order", "A new order was placed", &order.ID, &relatedType)
		}

		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(order)
	}
}

// listOrders returns orders based on user role
func listOrders(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// get authenticated user
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}

		userID, _ := uuid.Parse(user.UserID)
		var query string
		var args []interface{}

		if user.Role == "consumer" {
			// consumer sees their own orders
			var consumerID uuid.UUID
			err := db.QueryRow("SELECT id FROM consumers WHERE user_id = $1", userID).Scan(&consumerID)
			if err != nil {
				w.WriteHeader(http.StatusNotFound)
				json.NewEncoder(w).Encode(map[string]string{"error": "Consumer profile not found"})
				return
			}

			query = `
				SELECT id, order_number, supplier_id, consumer_id, created_by_user,
					   status, delivery_method, delivery_address, delivery_date,
					   subtotal, discount_amount, total_amount, comment,
					   created_at, updated_at
				FROM orders
				WHERE consumer_id = $1 AND is_deleted = false
				ORDER BY created_at DESC
			`
			args = []interface{}{consumerID}

		} else if user.Role == "supplier_owner" || user.Role == "supplier_manager" || user.Role == "supplier_sales" {
			// supplier staff sees orders for their supplier(s)
			var supplierID uuid.UUID
			if user.Role == "supplier_owner" {
				err := db.QueryRow("SELECT id FROM suppliers WHERE owner_id = $1", userID).Scan(&supplierID)
				if err != nil {
					w.WriteHeader(http.StatusNotFound)
					json.NewEncoder(w).Encode(map[string]string{"error": "Supplier not found"})
					return
				}
			} else {
				err := db.QueryRow("SELECT supplier_id FROM supplier_staff WHERE user_id = $1", userID).Scan(&supplierID)
				if err != nil {
					w.WriteHeader(http.StatusNotFound)
					json.NewEncoder(w).Encode(map[string]string{"error": "Supplier staff record not found"})
					return
				}
			}

			query = `
				SELECT id, order_number, supplier_id, consumer_id, created_by_user,
					   status, delivery_method, delivery_address, delivery_date,
					   subtotal, discount_amount, total_amount, comment,
					   created_at, updated_at
				FROM orders
				WHERE supplier_id = $1 AND is_deleted = false
				ORDER BY created_at DESC
			`
			args = []interface{}{supplierID}
		} else {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid role"})
			return
		}

		rows, err := db.Query(query, args...)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Database error"})
			return
		}
		defer rows.Close()

		orders := []models.Order{}
		for rows.Next() {
			var o models.Order
			err := rows.Scan(
				&o.ID, &o.OrderNumber, &o.SupplierID, &o.ConsumerID, &o.CreatedByUser,
				&o.Status, &o.DeliveryMethod, &o.DeliveryAddress, &o.DeliveryDate,
				&o.Subtotal, &o.DiscountAmount, &o.TotalAmount, &o.Comment,
				&o.CreatedAt, &o.UpdatedAt,
			)
			if err != nil {
				continue
			}
			orders = append(orders, o)
		}

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(orders)
	}
}

// getOrder returns a single order with items
func getOrder(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// get authenticated user
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}

		// get order ID from URL
		vars := mux.Vars(r)
		orderIDStr := vars["id"]
		orderID, err := uuid.Parse(orderIDStr)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid order ID"})
			return
		}

		// get order
		var order models.Order
		err = db.QueryRow(`
			SELECT id, order_number, supplier_id, consumer_id, created_by_user,
				   status, delivery_method, delivery_address, delivery_date,
				   subtotal, discount_amount, total_amount, comment,
				   created_at, updated_at
			FROM orders WHERE id = $1 AND is_deleted = false
		`, orderID).Scan(
			&order.ID, &order.OrderNumber, &order.SupplierID, &order.ConsumerID, &order.CreatedByUser,
			&order.Status, &order.DeliveryMethod, &order.DeliveryAddress, &order.DeliveryDate,
			&order.Subtotal, &order.DiscountAmount, &order.TotalAmount, &order.Comment,
			&order.CreatedAt, &order.UpdatedAt,
		)

		if err == sql.ErrNoRows {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "Order not found"})
			return
		}
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Database error"})
			return
		}

		// verify access
		userID, _ := uuid.Parse(user.UserID)
		hasAccess := false

		if user.Role == "consumer" {
			var consumerID uuid.UUID
			db.QueryRow("SELECT id FROM consumers WHERE user_id = $1", userID).Scan(&consumerID)
			hasAccess = (order.ConsumerID == consumerID)
		} else if user.Role == "supplier_owner" || user.Role == "supplier_manager" || user.Role == "supplier_sales" {
			var supplierID uuid.UUID
			if user.Role == "supplier_owner" {
				db.QueryRow("SELECT id FROM suppliers WHERE owner_id = $1", userID).Scan(&supplierID)
			} else {
				db.QueryRow("SELECT supplier_id FROM supplier_staff WHERE user_id = $1", userID).Scan(&supplierID)
			}
			hasAccess = (order.SupplierID == supplierID)
		}

		if !hasAccess {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Access denied"})
			return
		}

		// get order items
		rows, err := db.Query(`
			SELECT id, order_id, product_id, quantity, unit_price, 
				   line_total, product_name, product_unit
			FROM order_items
			WHERE order_id = $1
		`, orderID)

		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to get order items"})
			return
		}
		defer rows.Close()

		items := []models.OrderItem{}
		for rows.Next() {
			var item models.OrderItem
			err := rows.Scan(
				&item.ID, &item.OrderID, &item.ProductID, &item.Quantity, &item.UnitPrice,
				&item.LineTotal, &item.ProductName, &item.Unit,
			)
			if err != nil {
				continue
			}
			items = append(items, item)
		}

		result := models.OrderWithItems{
			Order: order,
			Items: items,
		}

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(result)
	}
}

// acceptOrder allows supplier owner/manager to accept an order
func acceptOrder(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// get authenticated user
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}

		// only supplier owner/manager can accept orders
		if user.Role != "supplier_owner" && user.Role != "supplier_manager" {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Only supplier owner or manager can accept orders"})
			return
		}

		// get order ID from URL
		vars := mux.Vars(r)
		orderIDStr := vars["id"]
		orderID, err := uuid.Parse(orderIDStr)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid order ID"})
			return
		}

		// get order
		var supplierID uuid.UUID
		var status string
		err = db.QueryRow("SELECT supplier_id, status FROM orders WHERE id = $1 AND is_deleted = false", orderID).Scan(&supplierID, &status)
		if err == sql.ErrNoRows {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "Order not found"})
			return
		}

		if status != models.OrderStatusPending {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Only pending orders can be accepted"})
			return
		}

		// verify access
		userID, _ := uuid.Parse(user.UserID)
		var hasAccess bool
		if user.Role == "supplier_owner" {
			err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM suppliers WHERE id = $1 AND owner_id = $2)", supplierID, userID).Scan(&hasAccess)
		} else {
			err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM supplier_staff WHERE supplier_id = $1 AND user_id = $2 AND role = 'supplier_manager')", supplierID, userID).Scan(&hasAccess)
		}

		if err != nil || !hasAccess {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Access denied"})
			return
		}

		// update order status
		_, err = db.Exec("UPDATE orders SET status = $1, updated_at = $2 WHERE id = $3", models.OrderStatusAccepted, time.Now(), orderID)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to accept order"})
			return
		}

		// notify consumer
		var consumerUser uuid.UUID
		if err := db.QueryRow("SELECT user_id FROM consumers WHERE id = (SELECT consumer_id FROM orders WHERE id = $1)", orderID).Scan(&consumerUser); err == nil {
			relatedType := "order"
			createNotification(db, consumerUser, "order_accepted", "Order accepted", "Your order was accepted", &orderID, &relatedType)
		}

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{"message": "Order accepted successfully"})
	}
}

// rejectOrder allows supplier owner/manager to reject an order
func rejectOrder(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// get authenticated user
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}

		// only supplier owner/manager can reject orders
		if user.Role != "supplier_owner" && user.Role != "supplier_manager" {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Only supplier owner or manager can reject orders"})
			return
		}

		// get order ID from URL
		vars := mux.Vars(r)
		orderIDStr := vars["id"]
		orderID, err := uuid.Parse(orderIDStr)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid order ID"})
			return
		}

		// parse reason (optional)
		var req struct {
			Reason string `json:"reason,omitempty"`
		}
		json.NewDecoder(r.Body).Decode(&req)

		// get order
		var supplierID uuid.UUID
		var status string
		err = db.QueryRow("SELECT supplier_id, status FROM orders WHERE id = $1 AND is_deleted = false", orderID).Scan(&supplierID, &status)
		if err == sql.ErrNoRows {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "Order not found"})
			return
		}

		if status != models.OrderStatusPending {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Only pending orders can be rejected"})
			return
		}

		// verify access
		userID, _ := uuid.Parse(user.UserID)
		var hasAccess bool
		if user.Role == "supplier_owner" {
			err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM suppliers WHERE id = $1 AND owner_id = $2)", supplierID, userID).Scan(&hasAccess)
		} else {
			err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM supplier_staff WHERE supplier_id = $1 AND user_id = $2 AND role = 'supplier_manager')", supplierID, userID).Scan(&hasAccess)
		}

		if err != nil || !hasAccess {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Access denied"})
			return
		}

		// update order status
		_, err = db.Exec("UPDATE orders SET status = $1, comment = $2, updated_at = $3 WHERE id = $4",
			models.OrderStatusRejected, req.Reason, time.Now(), orderID)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to reject order"})
			return
		}

		// notify consumer
		var consumerUser uuid.UUID
		if err := db.QueryRow("SELECT user_id FROM consumers WHERE id = (SELECT consumer_id FROM orders WHERE id = $1)", orderID).Scan(&consumerUser); err == nil {
			relatedType := "order"
			createNotification(db, consumerUser, "order_rejected", "Order rejected", "Your order was rejected", &orderID, &relatedType)
		}

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{"message": "Order rejected successfully"})
	}
}

// updateOrderStatus allows supplier owner/manager to update order status
func updateOrderStatus(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// get authenticated user
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}

		// only supplier owner/manager can update order status
		if user.Role != "supplier_owner" && user.Role != "supplier_manager" {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Only supplier owner or manager can update order status"})
			return
		}

		// get order ID from URL
		vars := mux.Vars(r)
		orderIDStr := vars["id"]
		orderID, err := uuid.Parse(orderIDStr)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid order ID"})
			return
		}

		// parse request
		var req struct {
			Status string `json:"status"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid request body"})
			return
		}

		// validate status
		validStatuses := []string{
			models.OrderStatusPreparing, models.OrderStatusShipped,
			models.OrderStatusDelivered, models.OrderStatusCancelled,
		}
		isValid := false
		for _, s := range validStatuses {
			if req.Status == s {
				isValid = true
				break
			}
		}
		if !isValid {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid status"})
			return
		}

		// get order
		var supplierID uuid.UUID
		err = db.QueryRow("SELECT supplier_id FROM orders WHERE id = $1 AND is_deleted = false", orderID).Scan(&supplierID)
		if err == sql.ErrNoRows {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "Order not found"})
			return
		}

		// verify access
		userID, _ := uuid.Parse(user.UserID)
		var hasAccess bool
		if user.Role == "supplier_owner" {
			err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM suppliers WHERE id = $1 AND owner_id = $2)", supplierID, userID).Scan(&hasAccess)
		} else {
			err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM supplier_staff WHERE supplier_id = $1 AND user_id = $2 AND role = 'supplier_manager')", supplierID, userID).Scan(&hasAccess)
		}

		if err != nil || !hasAccess {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Access denied"})
			return
		}

		// update status
		_, err = db.Exec("UPDATE orders SET status = $1, updated_at = $2 WHERE id = $3", req.Status, time.Now(), orderID)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to update order status"})
			return
		}

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{"message": "Order status updated successfully", "status": req.Status})
	}
}

// getOrderHistory returns order history (same as listOrders for now)
func getOrderHistory(db *sql.DB) http.HandlerFunc {
	return listOrders(db) // reuse the same logic
}
