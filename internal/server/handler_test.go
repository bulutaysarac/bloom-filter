package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/bulutaysarac/bloom-filter-benchmark/internal/bloom"
)

func setupServer(t *testing.T) *http.ServeMux {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	checker := bloom.New(client, 1000, 0.01)
	mux := http.NewServeMux()
	NewHandler(checker).RegisterRoutes(mux)
	return mux
}

func TestHealthEndpoint(t *testing.T) {
	mux := setupServer(t)
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}

func TestAddAndCheckEndpoints(t *testing.T) {
	mux := setupServer(t)

	// Add IDs.
	body, _ := json.Marshal(AddRequest{IDs: []string{"a", "b"}})
	req := httptest.NewRequest(http.MethodPost, "/add", bytes.NewReader(body))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("add: expected 200, got %d", w.Code)
	}

	// Check IDs (existing + non-existing).
	body, _ = json.Marshal(CheckRequest{IDs: []string{"a", "b", "z"}})
	req = httptest.NewRequest(http.MethodPost, "/check", bytes.NewReader(body))
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("check: expected 200, got %d", w.Code)
	}

	var resp CheckResponse
	json.NewDecoder(w.Body).Decode(&resp)

	if !resp.Results["a"] || !resp.Results["b"] {
		t.Error("expected a and b to be true")
	}
	if resp.Results["z"] {
		t.Error("expected z to be false")
	}
}

func TestAddEmptyIDs(t *testing.T) {
	mux := setupServer(t)

	body, _ := json.Marshal(AddRequest{IDs: []string{}})
	req := httptest.NewRequest(http.MethodPost, "/add", bytes.NewReader(body))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestStatsEndpoint(t *testing.T) {
	mux := setupServer(t)

	req := httptest.NewRequest(http.MethodGet, "/stats", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	var resp StatsResponse
	json.NewDecoder(w.Body).Decode(&resp)

	if resp.Stats == nil {
		t.Error("expected stats map, got nil")
	}
}

func TestInvalidJSON(t *testing.T) {
	mux := setupServer(t)

	req := httptest.NewRequest(http.MethodPost, "/add", bytes.NewReader([]byte("not json")))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}
