package api

import (
 "encoding/json"
 "net/http"
)

func New() http.Handler {
 mux := http.NewServeMux()
 mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
  respond(w, map[string]string{"status":"ok"})
 })
 mux.HandleFunc("GET /api/v1", func(w http.ResponseWriter, r *http.Request) {
  respond(w, map[string]string{"name":"Layout","version":"v1"})
 })
 return mux
}

func respond(w http.ResponseWriter, value any) {
 w.Header().Set("Content-Type", "application/json")
 w.Header().Set("X-Content-Type-Options", "nosniff")
 w.Header().Set("Cache-Control", "no-store")
 _ = json.NewEncoder(w).Encode(value)
}
