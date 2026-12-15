package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthCheckHandler(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/health", nil)

	rr := httptest.NewRecorder()

	healthCheckHandler(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("Wrong status code: got %v, want %v", rr.Code, http.StatusOK)
	}

	expectedBody := `{"status": "ok"}`
	if rr.Body.String() != expectedBody {
		t.Errorf("Wrong body: got %v, want %v", rr.Body.String(), expectedBody)
	}
}
