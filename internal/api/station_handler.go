package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/CorradoPallucchini/telemetrygo-platform/internal/domain"
	"github.com/google/uuid"
)

const (
	maxBodyBytes   = 1 << 20 // 1 MiB
	maxFieldLength = 255     // matches VARCHAR(255) in the stations table
)

type StationHandler struct {
	repo domain.StationRepository
}

func NewStationHandler(repo domain.StationRepository) *StationHandler {
	return &StationHandler{repo: repo}
}

// CreateStation handles POST /stations
func (h *StationHandler) CreateStation(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name     string `json:"name"`
		Location string `json:"location"`
	}

	// 1. Decode and validate the request
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	input.Name = strings.TrimSpace(input.Name)
	input.Location = strings.TrimSpace(input.Location)
	if err := validateField("name", input.Name); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := validateField("location", input.Location); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// 2. Create the actual domain entity
	// (PostgreSQL stores microseconds: truncating keeps this response equal to later reads)
	now := time.Now().UTC().Truncate(time.Microsecond)
	station := &domain.Station{
		ID:        uuid.NewString(), // Generate a unique UUID
		Name:      input.Name,
		Location:  input.Location,
		CreatedAt: now,
		UpdatedAt: now,
	}

	// 3. Call the repository with the HTTP request context
	// (if the client closes the connection, the context is cancelled!)
	if err := h.repo.Create(r.Context(), station); err != nil {
		log.Printf("Failed to save station: %v", err)
		writeError(w, http.StatusInternalServerError, "failed to save station")
		return
	}

	// 4. Respond to the client (status 201 Created) with the stored data
	writeJSON(w, http.StatusCreated, station)
}

// ListStations handles GET /stations
func (h *StationHandler) ListStations(w http.ResponseWriter, r *http.Request) {
	stations, err := h.repo.List(r.Context())
	if err != nil {
		log.Printf("Failed to fetch stations: %v", err)
		writeError(w, http.StatusInternalServerError, "failed to fetch stations")
		return
	}

	// If the list is nil, return an empty array [] instead of null
	if stations == nil {
		stations = make([]*domain.Station, 0)
	}
	writeJSON(w, http.StatusOK, stations)
}

func validateField(field, value string) error {
	if value == "" {
		return fmt.Errorf("%s is required", field)
	}
	if utf8.RuneCountInString(value) > maxFieldLength {
		return fmt.Errorf("%s must be at most %d characters", field, maxFieldLength)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("Failed to write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
