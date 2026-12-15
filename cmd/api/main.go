package main

import (
	"database/sql"
	"log"
	"net/http"

	"github.com/CorradoPallucchini/telemetrygo-platform/internal/api"
	"github.com/CorradoPallucchini/telemetrygo-platform/internal/postgres"
	_ "github.com/lib/pq" // PostgreSQL driver (the blank import "_" only runs the driver's init())
)

func main() {
	// 1. Database connection (in production the parameters will come from environment variables)
	connStr := "postgres://postgres:postgres@localhost:5432/telemetry?sslmode=disable"
	db, err := sql.Open("postgres", connStr)
	if err != nil {
		log.Fatalf("Failed to initialize the database driver: %v", err)
	}

	// Ping verifies the actual connection (Open does not connect immediately)
	if err := db.Ping(); err != nil {
		log.Fatalf("Failed to connect to the database: %v", err)
	}
	defer db.Close()
	log.Println("Connected to the PostgreSQL database!")

	// 2. Repository and handler initialization (manual dependency injection)
	stationRepo := postgres.NewStationRepository(db)
	stationHandler := api.NewStationHandler(stationRepo)

	// 3. Router setup (mux)
	mux := http.NewServeMux()

	// Routes
	mux.HandleFunc("GET /health", healthCheckHandler)
	mux.HandleFunc("POST /stations", stationHandler.CreateStation)
	mux.HandleFunc("GET /stations", stationHandler.ListStations)

	// 4. Server startup
	log.Println("Server listening on port :8080...")
	err = http.ListenAndServe(":8080", mux)
	if err != nil {
		log.Fatal(err)
	}
}
