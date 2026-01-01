package handlers

import (
	"api/internal/models"
	"database/sql"
	"encoding/json"
	"net/http"

	"github.com/gorilla/mux"
)

func RegisterUserRoutes(router *mux.Router, db *sql.DB) {
	// defining handler functions and HTTP methods
	router.HandleFunc("/users", getUsers(db)).Methods("GET")
	// so if a request comes to /users/5 with GET - Mux runs getUser(db) with {id} = 5
	router.HandleFunc("/users/{id}", getUser(db)).Methods("GET")
	router.HandleFunc("/users", createUser(db)).Methods("POST")
	router.HandleFunc("/users/{id}", updateUser(db)).Methods("PUT")
	router.HandleFunc("/users/{id}", deleteUser(db)).Methods("DELETE")
}

// handler functions:

// get all users
func getUsers(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// run SQL query on the database
		rows, err := db.Query("SELECT id, email, full_name, phone, role, status, created_at, updated_at FROM users WHERE is_deleted = false")
		if err != nil {
			http.Error(w, "Failed to fetch users", http.StatusInternalServerError)
			return
		}
		defer rows.Close()

		// prepare a slice to hold the results
		users := []models.User{}
		// iterate through each row in the result set
		for rows.Next() {
			var u models.User
			// copy column values into u
			if err := rows.Scan(&u.ID, &u.Email, &u.FullName, &u.Phone, &u.Role, &u.Status, &u.CreatedAt, &u.UpdatedAt); err != nil {
				http.Error(w, "Failed to scan user", http.StatusInternalServerError)
				return
			}
			// add this user to the slice
			users = append(users, u)
		}
		// check if we had any hidden errors
		if err := rows.Err(); err != nil {
			http.Error(w, "Error reading users", http.StatusInternalServerError)
			return
		}

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(users)
	}
}

// get user by id
func getUser(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// get id from query parameters from the router
		vars := mux.Vars(r)
		id := vars["id"]

		var u models.User
		err := db.QueryRow("SELECT * FROM users WHERE id = $1", id).Scan(&u.ID, &u.FullName, &u.Email)
		// specific case of user not being found
		if err == sql.ErrNoRows {
			// instead of making app crash, we go http status not found
			http.Error(w, "User was not found", http.StatusNotFound)
			return
		}
		// the rest of the cases
		if err != nil {
			// instead of making app crash, we go http status not found
			http.Error(w, "Failed to fetch user", http.StatusInternalServerError)
			return
		}

		json.NewEncoder(w).Encode(u)
	}
}

// create user - NOTE: Use /auth/register instead for proper user creation
func createUser(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Use /auth/register endpoint to create users", http.StatusBadRequest)
	}
}

// update user - simplified version
func updateUser(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "User updates should be done through specific endpoints", http.StatusBadRequest)
	}
}

// delete user - soft delete
func deleteUser(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		vars := mux.Vars(r)
		id := vars["id"]

		result, err := db.Exec(`
			UPDATE users 
			SET is_deleted = true, deleted_at = CURRENT_TIMESTAMP 
			WHERE id = $1 AND is_deleted = false
		`, id)
		if err != nil {
			http.Error(w, "Failed to delete user", http.StatusInternalServerError)
			return
		}

		rowsAffected, _ := result.RowsAffected()
		if rowsAffected == 0 {
			http.Error(w, "User not found", http.StatusNotFound)
			return
		}

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{"message": "User deleted successfully"})
	}
}
