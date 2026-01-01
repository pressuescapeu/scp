package main

import (
	"api/config"
	"api/internal/database"
	"api/internal/handlers"
	"log"
	"net/http"

	"github.com/gorilla/mux"
	_ "github.com/lib/pq"
)

func init() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
}

func main() {
	// load configuration
	cfg := config.Load()
	// connection to a postgres database
	db, err := database.Connect(cfg.DatabaseURL)
	if err != nil {
		log.Fatal("Failed to connect to database:", err)
	}
	defer db.Close()

	// run migrations
	if err := database.RunMigrations(db, "migrations"); err != nil {
		log.Fatal("Failed to run migrations: ", err)
	}

	// run seeds
	if err := database.RunSeeds(db); err != nil {
		log.Fatal("Failed to run seeds: ", err)
	}
	// create router - mechanism that maps incoming HTTP requests to specific handler functions
	// so essentially, router defines which URL endpoint and HTTP method -
	// - should trigger a particular function to process the request,
	// and send back a response
	router := mux.NewRouter()

	// register auth routes that are public
	handlers.RegisterAuthRoutes(router, db, cfg.JWTSecret)

	// register supplier routes (protected)
	handlers.RegisterSupplierRoutes(router, db, cfg.JWTSecret)

	// register consumer routes (protected)
	handlers.RegisterConsumerRoutes(router, db, cfg.JWTSecret)

	// register link routes (protected)
	handlers.RegisterLinkRoutes(router, db, cfg.JWTSecret)

	// register product routes (protected)
	handlers.RegisterProductRoutes(router, db, cfg.JWTSecret)

	// register order routes (protected)
	handlers.RegisterOrderRoutes(router, db, cfg.JWTSecret)

	// register chat routes (protected)
	handlers.RegisterChatRoutes(router, db, cfg.JWTSecret)

	// register file upload routes (protected)
	handlers.RegisterFileRoutes(router, db, cfg.JWTSecret)

	// register complaint routes (protected)
	handlers.RegisterComplaintRoutes(router, db, cfg.JWTSecret)

	// register incident routes (protected)
	handlers.RegisterIncidentRoutes(router, db, cfg.JWTSecret)

	// register notification routes (protected)
	handlers.RegisterNotificationRoutes(router, db, cfg.JWTSecret)

	// register user routes (will update later)
	handlers.RegisterUserRoutes(router, db)
	

	// start the server
	log.Printf("Server starting on port %s", cfg.Port)

	// serve uploaded files statically
	router.PathPrefix("/uploads/").Handler(http.StripPrefix("/uploads/", http.FileServer(http.Dir("uploads"))))
	// add header on the response with the jsonContentTypeMiddleware

	corsHandler := corsMiddleware(jsonContentTypeMiddleware(router))
	log.Fatal(http.ListenAndServe(":"+cfg.Port, corsHandler))
}

// Global CORS middleware for all endpoints
func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "" {
			origin = "http://localhost:5173"
		}
		
		// Set CORS headers
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		
		// Handle preflight requests
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}
		
		next.ServeHTTP(w, r)
	})
}

// MIDDLEWARE - extra layer that runs before/after the main handler
// basically adding common logic without repeating it in every handler
// in this case, we automatically include Content-Type: application/json
// in every response our server gives

// also, every HTTP response has a header and a body
// header - metadata about the response (type, caching info, etc.)
// body - actual data (JSON object, image bytes, etc.)

// middleware function that sets header
func jsonContentTypeMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// we are setting "application/json" as header
		// this line runs before the header
		w.Header().Set("Content-Type", "application/json")
		// and then this line calls an actual header
		next.ServeHTTP(w, r)
	})
}
