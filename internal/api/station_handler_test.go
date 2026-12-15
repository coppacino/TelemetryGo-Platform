package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CorradoPallucchini/telemetrygo-platform/internal/domain"
	"github.com/google/uuid"
)

// mockStationRepository embeds the interface, so only the methods used here
// need an implementation. Calling any other method panics.
type mockStationRepository struct {
	domain.StationRepository
	created  []*domain.Station
	stations []*domain.Station
	err      error
}

func (m *mockStationRepository) Create(_ context.Context, station *domain.Station) error {
	m.created = append(m.created, station)
	return m.err
}

func (m *mockStationRepository) List(_ context.Context) ([]*domain.Station, error) {
	return m.stations, m.err
}

func postStation(repo *mockStationRepository, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/stations", strings.NewReader(body))
	rr := httptest.NewRecorder()
	NewStationHandler(repo).CreateStation(rr, req)
	return rr
}

func getStations(repo *mockStationRepository) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/stations", nil)
	rr := httptest.NewRecorder()
	NewStationHandler(repo).ListStations(rr, req)
	return rr
}

func assertStatus(t *testing.T, rr *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rr.Code != want {
		t.Fatalf("Wrong status code: got %d, want %d (body: %s)", rr.Code, want, rr.Body)
	}
	if got := rr.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Wrong content type: got %q, want %q", got, "application/json")
	}
}

func assertError(t *testing.T, rr *httptest.ResponseRecorder, status int, message string) {
	t.Helper()
	assertStatus(t, rr, status)
	var body map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("Error body is not valid JSON: %v", err)
	}
	if len(body) != 1 || body["error"] != message {
		t.Errorf("Wrong error body: got %v, want error %q", body, message)
	}
}

func TestCreateStation(t *testing.T) {
	repo := &mockStationRepository{}

	rr := postStation(repo, `{"name": "  Roof ", "location": " Rome  "}`)

	assertStatus(t, rr, http.StatusCreated)
	var got domain.Station
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatalf("Body is not a valid station: %v", err)
	}
	if err := uuid.Validate(got.ID); err != nil {
		t.Errorf("ID %q is not a valid UUID: %v", got.ID, err)
	}
	if got.Name != "Roof" || got.Location != "Rome" {
		t.Errorf("Fields not trimmed: got name %q and location %q", got.Name, got.Location)
	}
	if got.CreatedAt.IsZero() || !got.CreatedAt.Equal(got.UpdatedAt) {
		t.Errorf("Timestamps must be set and equal: got %v and %v", got.CreatedAt, got.UpdatedAt)
	}
	if !got.CreatedAt.Equal(got.CreatedAt.Truncate(time.Microsecond)) {
		t.Errorf("Timestamp %v is more precise than PostgreSQL can store", got.CreatedAt)
	}
	if len(repo.created) != 1 {
		t.Fatalf("Wrong number of saved stations: got %d, want 1", len(repo.created))
	}
	if *repo.created[0] != got {
		t.Errorf("Saved station %+v differs from the response %+v", *repo.created[0], got)
	}
}

func TestCreateStationAcceptsMaxLengthInCharacters(t *testing.T) {
	repo := &mockStationRepository{}
	value := strings.Repeat("è", 255) // 255 characters, 510 bytes

	rr := postStation(repo, `{"name": "`+value+`", "location": "`+value+`"}`)

	assertStatus(t, rr, http.StatusCreated)
}

func TestCreateStationRejectsInvalidInput(t *testing.T) {
	tooLong := strings.Repeat("a", 256)
	tests := []struct {
		name    string
		body    string
		status  int
		message string
	}{
		{"malformed JSON", `{"name":`, http.StatusBadRequest, "invalid JSON body"},
		{"empty body", ``, http.StatusBadRequest, "invalid JSON body"},
		{"missing name", `{"location": "Rome"}`, http.StatusBadRequest, "name is required"},
		{"blank name", `{"name": "  ", "location": "Rome"}`, http.StatusBadRequest, "name is required"},
		{"name too long", `{"name": "` + tooLong + `", "location": "Rome"}`, http.StatusBadRequest, "name must be at most 255 characters"},
		{"missing location", `{"name": "Roof"}`, http.StatusBadRequest, "location is required"},
		{"blank location", `{"name": "Roof", "location": "  "}`, http.StatusBadRequest, "location is required"},
		{"location too long", `{"name": "Roof", "location": "` + tooLong + `"}`, http.StatusBadRequest, "location must be at most 255 characters"},
		{"oversized body", `{"name": "` + strings.Repeat("a", 1<<20) + `"}`, http.StatusRequestEntityTooLarge, "request body too large"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &mockStationRepository{}

			rr := postStation(repo, tt.body)

			assertError(t, rr, tt.status, tt.message)
			if len(repo.created) != 0 {
				t.Error("Repository must not be called for invalid input")
			}
		})
	}
}

func TestCreateStationRepositoryError(t *testing.T) {
	repo := &mockStationRepository{err: errors.New("connection refused")}

	rr := postStation(repo, `{"name": "Roof", "location": "Rome"}`)

	assertError(t, rr, http.StatusInternalServerError, "failed to save station")
}

func TestListStations(t *testing.T) {
	repo := &mockStationRepository{stations: []*domain.Station{
		{ID: "1", Name: "Roof", Location: "Rome"},
		{ID: "2", Name: "Garden", Location: "Milan"},
	}}

	rr := getStations(repo)

	assertStatus(t, rr, http.StatusOK)
	var got []domain.Station
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatalf("Body is not a valid station list: %v", err)
	}
	if len(got) != 2 || got[0] != *repo.stations[0] || got[1] != *repo.stations[1] {
		t.Errorf("Wrong stations: got %+v", got)
	}
}

func TestListStationsEmpty(t *testing.T) {
	rr := getStations(&mockStationRepository{})

	assertStatus(t, rr, http.StatusOK)
	if got := strings.TrimSpace(rr.Body.String()); got != "[]" {
		t.Errorf("Wrong body: got %s, want []", got)
	}
}

func TestListStationsRepositoryError(t *testing.T) {
	rr := getStations(&mockStationRepository{err: errors.New("connection refused")})

	assertError(t, rr, http.StatusInternalServerError, "failed to fetch stations")
}
