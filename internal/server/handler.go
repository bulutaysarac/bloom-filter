package server

import (
	"encoding/json"
	"net/http"

	"github.com/bulutaysarac/bloom-filter-benchmark/internal/checker"
)

// maxRequestBody limits the request body to 1MB to prevent abuse.
const maxRequestBody = 1 << 20

// Handler wraps a Checker implementation and exposes it over HTTP.
type Handler struct {
	checker checker.Checker
}

func NewHandler(c checker.Checker) *Handler {
	return &Handler{checker: c}
}

type AddRequest struct {
	IDs []string `json:"ids"`
}

type CheckRequest struct {
	IDs []string `json:"ids"`
}

type CheckResponse struct {
	Results map[string]bool `json:"results"`
}

type StatsResponse struct {
	Stats map[string]int64 `json:"stats"`
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /add", h.handleAdd)
	mux.HandleFunc("POST /check", h.handleCheck)
	mux.HandleFunc("GET /stats", h.handleStats)
	mux.HandleFunc("GET /health", h.handleHealth)
}

func (h *Handler) handleAdd(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)

	var req AddRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if len(req.IDs) == 0 {
		writeError(w, "ids array is required", http.StatusBadRequest)
		return
	}

	if err := h.checker.Add(r.Context(), req.IDs); err != nil {
		writeError(w, "internal server error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]int{"added": len(req.IDs)})
}

func (h *Handler) handleCheck(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)

	var req CheckRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if len(req.IDs) == 0 {
		writeError(w, "ids array is required", http.StatusBadRequest)
		return
	}

	results, err := h.checker.Check(r.Context(), req.IDs)
	if err != nil {
		writeError(w, "internal server error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, CheckResponse{Results: results})
}

func (h *Handler) handleStats(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, StatsResponse{Stats: h.checker.Stats()})
}

func (h *Handler) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, msg string, status int) {
	writeJSON(w, status, map[string]string{"error": msg})
}
