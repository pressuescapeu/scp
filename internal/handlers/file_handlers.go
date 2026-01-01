package handlers

import (
	"api/internal/auth"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

// RegisterFileRoutes registers file upload endpoint
func RegisterFileRoutes(router *mux.Router, db *sql.DB, jwtSecret string) {
	fr := router.PathPrefix("/files").Subrouter()
	fr.Use(auth.AuthMiddleware(jwtSecret))
	fr.HandleFunc("/upload", uploadFile(db)).Methods("POST")
}

// uploadFile accepts multipart file under field 'file' and stores metadata
func uploadFile(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.GetUserFromContext(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}

		if err := r.ParseMultipartForm(32 << 20); err != nil { // 32MB
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid form data"})
			return
		}

		file, header, err := r.FormFile("file")
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "file field is required"})
			return
		}
		defer file.Close()

		entityType := r.FormValue("entity_type") // product, message, complaint, supplier, consumer
		entityID := r.FormValue("entity_id")

		// ensure uploads dir exists
		_ = os.MkdirAll("uploads", 0755)

		// save file
		fname := uuid.New().String() + "_" + header.Filename
		path := filepath.Join("uploads", fname)
		out, err := os.Create(path)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to save file"})
			return
		}
		defer out.Close()
		if _, err := io.Copy(out, file); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Failed to write file"})
			return
		}

		// insert metadata
		uploaderID, _ := uuid.Parse(user.UserID)
		var entID uuid.UUID
		if entityID != "" {
			if parsed, err := uuid.Parse(entityID); err == nil {
				entID = parsed
			}
		}

		_, _ = db.Exec(`
            INSERT INTO files (uploaded_by, entity_type, entity_id, file_name, file_path, file_size, created_at)
            VALUES ($1, $2, $3, $4, $5, $6, $7)
        `, uploaderID, entityType, entID, header.Filename, "/uploads/"+fname, header.Size, time.Now())

		json.NewEncoder(w).Encode(map[string]string{
			"file_url":  "/uploads/" + fname,
			"file_name": header.Filename,
		})
	}
}
