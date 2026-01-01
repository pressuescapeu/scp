package handlers

import (
	"api/internal/auth"
	"api/internal/models"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

// RegisterProductRoutes registers all product-related routes
func RegisterProductRoutes(router *mux.Router, db *sql.DB, jwtSecret string) {
	// all product routes require authentication
	productRouter := router.PathPrefix("").Subrouter()
	productRouter.Use(auth.AuthMiddleware(jwtSecret))

	// Product CRUD operations
	productRouter.HandleFunc("/suppliers/{supplier_id}/products", createProduct(db)).Methods("POST")
	productRouter.HandleFunc("/suppliers/{supplier_id}/products", listProducts(db)).Methods("GET")
	productRouter.HandleFunc("/products/{id}", getProduct(db)).Methods("GET")
	productRouter.HandleFunc("/products/{id}", updateProduct(db)).Methods("PUT")
	productRouter.HandleFunc("/products/{id}", deleteProduct(db)).Methods("DELETE")

	// Specific update endpoints
	productRouter.HandleFunc("/products/{id}/stock", updateStock(db)).Methods("PATCH")
	productRouter.HandleFunc("/products/{id}/pricing", updatePricing(db)).Methods("PATCH")
}

// createProduct creates a new product (supplier owner/manager only)
func createProduct(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// get authenticated user
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}

		// only supplier owner/manager can create products
		if user.Role != "supplier_owner" && user.Role != "supplier_manager" {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Only supplier owner or manager can create products"})
			return
		}

		// get supplier_id from URL
		vars := mux.Vars(r)
		supplierIDStr := vars["supplier_id"]
		supplierID, err := uuid.Parse(supplierIDStr)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid supplier ID"})
			return
		}

		// verify user has access to this supplier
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

		// parse request body
		var req models.CreateProductRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid request body"})
			return
		}

		// validate required fields
		if req.Name == "" || req.SKU == "" || req.Unit == "" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Name, SKU, and Unit are required"})
			return
		}

		// validate unit
		validUnits := []string{"kg", "g", "l", "ml", "pcs", "box", "pack"}
		isValidUnit := false
		for _, unit := range validUnits {
			if req.Unit == unit {
				isValidUnit = true
				break
			}
		}
		if !isValidUnit {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid unit. Must be: kg, g, l, ml, pcs, box, pack"})
			return
		}

		// check if SKU already exists for this supplier
		var exists bool
		err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM products WHERE supplier_id = $1 AND sku = $2 AND is_deleted = false)", supplierID, req.SKU).Scan(&exists)
		if err == nil && exists {
			w.WriteHeader(http.StatusConflict)
			json.NewEncoder(w).Encode(map[string]string{"error": "Product with this SKU already exists"})
			return
		}

		// create product
		var product models.Product
		err = db.QueryRow(`
			INSERT INTO products (
				supplier_id, name, description, sku, unit, unit_price,
				minimum_order_quantity, stock_quantity, discount_percentage,
				status, category, image_url, lead_time_days
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
			RETURNING id, supplier_id, name, description, sku, unit, unit_price,
					  minimum_order_quantity, stock_quantity, discount_percentage,
					  status, category, image_url, lead_time_days,
					  created_at, updated_at
		`, supplierID, req.Name, req.Description, req.SKU, req.Unit, req.UnitPrice,
			req.MinimumOrderQuantity, req.StockQuantity, req.DiscountPercentage,
			"active", req.Category, req.ImageURL, req.LeadTimeDays).Scan(
			&product.ID, &product.SupplierID, &product.Name, &product.Description,
			&product.SKU, &product.Unit, &product.UnitPrice,
			&product.MinimumOrderQuantity, &product.StockQuantity, &product.DiscountPercentage,
			&product.Status, &product.Category, &product.ImageURL, &product.LeadTimeDays,
			&product.CreatedAt, &product.UpdatedAt,
		)

		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to create product", "details": err.Error()})
			return
		}

		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(product)
	}
}

// listProducts returns all products for a supplier (with optional filters)
func listProducts(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// get authenticated user
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			fmt.Printf("[PRODUCT HANDLER] Unauthorized - no user in context\n")
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}

		fmt.Printf("[PRODUCT HANDLER] listProducts called by user: %s (role: %s)\n", user.Email, user.Role)

		// get supplier_id from URL
		vars := mux.Vars(r)
		supplierIDStr := vars["supplier_id"]
		fmt.Printf("[PRODUCT HANDLER] supplier_id from URL: %s\n", supplierIDStr)
		supplierID, err := uuid.Parse(supplierIDStr)
		if err != nil {
			fmt.Printf("[PRODUCT HANDLER] Invalid supplier ID: %v\n", err)
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid supplier ID"})
			return
		}

		// if consumer, verify they have accepted link
		if user.Role == "consumer" {
			userID, _ := uuid.Parse(user.UserID)
			var consumerID uuid.UUID
			err = db.QueryRow("SELECT id FROM consumers WHERE user_id = $1", userID).Scan(&consumerID)
			if err != nil {
				w.WriteHeader(http.StatusForbidden)
				json.NewEncoder(w).Encode(map[string]string{"error": "Consumer profile not found"})
				return
			}

			var linkStatus string
			err = db.QueryRow("SELECT status FROM links WHERE supplier_id = $1 AND consumer_id = $2 AND is_deleted = false", supplierID, consumerID).Scan(&linkStatus)
			if err != nil || linkStatus != "accepted" {
				w.WriteHeader(http.StatusForbidden)
				json.NewEncoder(w).Encode(map[string]string{"error": "You must have an accepted link to view this supplier's products"})
				return
			}
		}

		// get query parameters for filtering and pagination
		category := r.URL.Query().Get("category")
		status := r.URL.Query().Get("status")
		pageSize := 50
		if v := r.URL.Query().Get("page_size"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 200 {
				pageSize = n
			}
		}
		page := 1
		if v := r.URL.Query().Get("page"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				page = n
			}
		}

		// build query
		query := `
			SELECT id, supplier_id, name, description, sku, unit, unit_price,
				   minimum_order_quantity, stock_quantity, discount_percentage,
				   status, category, image_url, lead_time_days,
				   created_at, updated_at
			FROM products
			WHERE supplier_id = $1 AND is_deleted = false
		`
		args := []interface{}{supplierID}
		argCount := 1

		if category != "" {
			argCount++
			query += fmt.Sprintf(" AND category = $%d", argCount)
			args = append(args, category)
		}
		if status != "" {
			argCount++
			query += fmt.Sprintf(" AND status = $%d", argCount)
			args = append(args, status)
		}

		query += " ORDER BY created_at DESC"
		query += fmt.Sprintf(" LIMIT %d OFFSET %d", pageSize, (page-1)*pageSize)

		rows, err := db.Query(query, args...)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Database error"})
			return
		}
		defer rows.Close()

	products := []models.Product{}
	fmt.Printf("[PRODUCT HANDLER] Executing query: %s with args: %v\n", query, args)
	rowCount := 0
	for rows.Next() {
		rowCount++
		fmt.Printf("[PRODUCT HANDLER] Processing row %d...\n", rowCount)
		var p models.Product
		var description sql.NullString
		var sku sql.NullString
		var category sql.NullString
		var imageURL sql.NullString

		err := rows.Scan(
			&p.ID, &p.SupplierID, &p.Name, &description, &sku, &p.Unit, &p.UnitPrice,
			&p.MinimumOrderQuantity, &p.StockQuantity, &p.DiscountPercentage,
			&p.Status, &category, &imageURL, &p.LeadTimeDays,
			&p.CreatedAt, &p.UpdatedAt,
		)
		if err != nil {
			fmt.Printf("[PRODUCT HANDLER] ERROR: Failed to scan product row: %v\n", err)
			continue
		}

		fmt.Printf("[PRODUCT HANDLER] Raw scanned values: name=%s, sku=%v, description=%v, category=%v, imageURL=%v\n",
			p.Name, sku, description, category, imageURL)

		// Handle nullable fields
		if description.Valid {
			p.Description = description.String
		} else {
			p.Description = ""
		}

		if sku.Valid {
			p.SKU = sku.String
		} else {
			p.SKU = ""
		}

		if category.Valid {
			p.Category = category.String
		} else {
			p.Category = ""
		}

		if imageURL.Valid {
			p.ImageURL = imageURL.String
		} else {
			p.ImageURL = ""
		}

		products = append(products, p)
		fmt.Printf("[PRODUCT HANDLER] Successfully processed product: %s (SKU: %s)\n", p.Name, p.SKU)
	}

		fmt.Printf("[PRODUCT HANDLER] Returning %d products to user %s\n", len(products), user.Email)
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(products)
	}
}

// getProduct returns a single product by ID
func getProduct(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// get authenticated user
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}

		// get product ID from URL
		vars := mux.Vars(r)
		productIDStr := vars["id"]
		productID, err := uuid.Parse(productIDStr)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid product ID"})
			return
		}

		// get product
		var product models.Product
		err = db.QueryRow(`
			SELECT id, supplier_id, name, description, sku, unit, unit_price,
				   minimum_order_quantity, stock_quantity, discount_percentage,
				   status, category, image_url, lead_time_days,
				   created_at, updated_at
			FROM products
			WHERE id = $1 AND is_deleted = false
		`, productID).Scan(
			&product.ID, &product.SupplierID, &product.Name, &product.Description,
			&product.SKU, &product.Unit, &product.UnitPrice,
			&product.MinimumOrderQuantity, &product.StockQuantity, &product.DiscountPercentage,
			&product.Status, &product.Category, &product.ImageURL, &product.LeadTimeDays,
			&product.CreatedAt, &product.UpdatedAt,
		)

		if err == sql.ErrNoRows {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "Product not found"})
			return
		}
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Database error"})
			return
		}

		// if consumer, verify they have accepted link
		if user.Role == "consumer" {
			userID, _ := uuid.Parse(user.UserID)
			var consumerID uuid.UUID
			err = db.QueryRow("SELECT id FROM consumers WHERE user_id = $1", userID).Scan(&consumerID)
			if err != nil {
				w.WriteHeader(http.StatusForbidden)
				json.NewEncoder(w).Encode(map[string]string{"error": "Access denied"})
				return
			}

			var linkStatus string
			err = db.QueryRow("SELECT status FROM links WHERE supplier_id = $1 AND consumer_id = $2 AND is_deleted = false", product.SupplierID, consumerID).Scan(&linkStatus)
			if err != nil || linkStatus != "accepted" {
				w.WriteHeader(http.StatusForbidden)
				json.NewEncoder(w).Encode(map[string]string{"error": "Access denied"})
				return
			}
		}

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(product)
	}
}

// updateProduct updates a product (owner/manager only)
func updateProduct(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// get authenticated user
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}

		// only supplier owner/manager can update products
		if user.Role != "supplier_owner" && user.Role != "supplier_manager" {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Only supplier owner or manager can update products"})
			return
		}

		// get product ID from URL
		vars := mux.Vars(r)
		productIDStr := vars["id"]
		productID, err := uuid.Parse(productIDStr)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid product ID"})
			return
		}

		// get product's supplier_id
		var supplierID uuid.UUID
		err = db.QueryRow("SELECT supplier_id FROM products WHERE id = $1 AND is_deleted = false", productID).Scan(&supplierID)
		if err == sql.ErrNoRows {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "Product not found"})
			return
		}
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Database error"})
			return
		}

		// verify user has access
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

		// parse request body
		var req models.UpdateProductRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid request body"})
			return
		}

		// build dynamic update query
		setClauses := []string{}
		args := []interface{}{}
		argCount := 1

		if req.Name != nil {
			setClauses = append(setClauses, fmt.Sprintf("name = $%d", argCount))
			args = append(args, *req.Name)
			argCount++
		}
		if req.Description != nil {
			setClauses = append(setClauses, fmt.Sprintf("description = $%d", argCount))
			args = append(args, *req.Description)
			argCount++
		}
		if req.UnitPrice != nil {
			setClauses = append(setClauses, fmt.Sprintf("unit_price = $%d", argCount))
			args = append(args, *req.UnitPrice)
			argCount++
		}
		if req.StockQuantity != nil {
			setClauses = append(setClauses, fmt.Sprintf("stock_quantity = $%d", argCount))
			args = append(args, *req.StockQuantity)
			argCount++
		}
		if req.DiscountPercentage != nil {
			setClauses = append(setClauses, fmt.Sprintf("discount_percentage = $%d", argCount))
			args = append(args, *req.DiscountPercentage)
			argCount++
		}
		if req.Status != nil {
			setClauses = append(setClauses, fmt.Sprintf("status = $%d", argCount))
			args = append(args, *req.Status)
			argCount++
		}
		if req.Category != nil {
			setClauses = append(setClauses, fmt.Sprintf("category = $%d", argCount))
			args = append(args, *req.Category)
			argCount++
		}
		if req.ImageURL != nil {
			setClauses = append(setClauses, fmt.Sprintf("image_url = $%d", argCount))
			args = append(args, *req.ImageURL)
			argCount++
		}

		if len(setClauses) == 0 {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "No fields to update"})
			return
		}

		// add updated_at
		setClauses = append(setClauses, fmt.Sprintf("updated_at = $%d", argCount))
		args = append(args, time.Now())
		argCount++

		// add product ID for WHERE clause
		args = append(args, productID)

		query := fmt.Sprintf(`
			UPDATE products SET %s
			WHERE id = $%d
			RETURNING id, supplier_id, name, description, sku, unit, unit_price,
					  minimum_order_quantity, stock_quantity, discount_percentage,
					  status, category, image_url, lead_time_days,
					  created_at, updated_at
		`, strings.Join(setClauses, ", "), argCount)

		var product models.Product
		err = db.QueryRow(query, args...).Scan(
			&product.ID, &product.SupplierID, &product.Name, &product.Description,
			&product.SKU, &product.Unit, &product.UnitPrice,
			&product.MinimumOrderQuantity, &product.StockQuantity, &product.DiscountPercentage,
			&product.Status, &product.Category, &product.ImageURL, &product.LeadTimeDays,
			&product.CreatedAt, &product.UpdatedAt,
		)

		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to update product"})
			return
		}

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(product)
	}
}

// deleteProduct soft-deletes a product (owner/manager only)
func deleteProduct(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// get authenticated user
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}

		// only supplier owner/manager can delete products
		if user.Role != "supplier_owner" && user.Role != "supplier_manager" {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Only supplier owner or manager can delete products"})
			return
		}

		// get product ID from URL
		vars := mux.Vars(r)
		productIDStr := vars["id"]
		productID, err := uuid.Parse(productIDStr)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid product ID"})
			return
		}

		// get product's supplier_id
		var supplierID uuid.UUID
		err = db.QueryRow("SELECT supplier_id FROM products WHERE id = $1 AND is_deleted = false", productID).Scan(&supplierID)
		if err == sql.ErrNoRows {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "Product not found"})
			return
		}
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Database error"})
			return
		}

		// verify user has access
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

		// soft delete
		now := time.Now()
		_, err = db.Exec("UPDATE products SET is_deleted = true, deleted_at = $1 WHERE id = $2", now, productID)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to delete product"})
			return
		}

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{"message": "Product deleted successfully"})
	}
}

// updateStock updates product stock quantity
func updateStock(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// get authenticated user
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}

		// only supplier owner/manager can update stock
		if user.Role != "supplier_owner" && user.Role != "supplier_manager" {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Only supplier owner or manager can update stock"})
			return
		}

		// get product ID from URL
		vars := mux.Vars(r)
		productIDStr := vars["id"]
		productID, err := uuid.Parse(productIDStr)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid product ID"})
			return
		}

		// parse request body
		var req struct {
			StockQuantity float64 `json:"stock_quantity"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid request body"})
			return
		}

		// get product's supplier_id
		var supplierID uuid.UUID
		err = db.QueryRow("SELECT supplier_id FROM products WHERE id = $1 AND is_deleted = false", productID).Scan(&supplierID)
		if err == sql.ErrNoRows {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "Product not found"})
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

		// update stock
		_, err = db.Exec("UPDATE products SET stock_quantity = $1, updated_at = $2 WHERE id = $3", req.StockQuantity, time.Now(), productID)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to update stock"})
			return
		}

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{"message": "Stock updated successfully", "stock_quantity": fmt.Sprintf("%.2f", req.StockQuantity)})
	}
}

// updatePricing updates product price and discount
func updatePricing(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// get authenticated user
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}

		// only supplier owner/manager can update pricing
		if user.Role != "supplier_owner" && user.Role != "supplier_manager" {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": "Only supplier owner or manager can update pricing"})
			return
		}

		// get product ID from URL
		vars := mux.Vars(r)
		productIDStr := vars["id"]
		productID, err := uuid.Parse(productIDStr)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid product ID"})
			return
		}

		// parse request body
		var req struct {
			UnitPrice          *float64 `json:"unit_price,omitempty"`
			DiscountPercentage *float64 `json:"discount_percentage,omitempty"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid request body"})
			return
		}

		if req.UnitPrice == nil && req.DiscountPercentage == nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Provide unit_price or discount_percentage"})
			return
		}

		// get product's supplier_id
		var supplierID uuid.UUID
		err = db.QueryRow("SELECT supplier_id FROM products WHERE id = $1 AND is_deleted = false", productID).Scan(&supplierID)
		if err == sql.ErrNoRows {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "Product not found"})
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

		// build update query
		setClauses := []string{"updated_at = $1"}
		args := []interface{}{time.Now()}
		argCount := 2

		if req.UnitPrice != nil {
			setClauses = append(setClauses, fmt.Sprintf("unit_price = $%d", argCount))
			args = append(args, *req.UnitPrice)
			argCount++
		}
		if req.DiscountPercentage != nil {
			setClauses = append(setClauses, fmt.Sprintf("discount_percentage = $%d", argCount))
			args = append(args, *req.DiscountPercentage)
			argCount++
		}

		args = append(args, productID)
		query := fmt.Sprintf("UPDATE products SET %s WHERE id = $%d", strings.Join(setClauses, ", "), argCount)

		_, err = db.Exec(query, args...)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to update pricing"})
			return
		}

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{"message": "Pricing updated successfully"})
	}
}
