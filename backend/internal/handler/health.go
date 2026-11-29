package handler

import (
	"encoding/json"
	"net/http"
)

type healthResponse struct {
	OK bool `json:"ok"`
}

// NewMux constructs the application's HTTP request multiplexer.
func NewMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", Health)
	return mux
}

// Health responds with a minimal JSON payload indicating the server is up.
func Health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(healthResponse{OK: true})
}
