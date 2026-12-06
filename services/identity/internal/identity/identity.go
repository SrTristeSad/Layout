package identity

import (
 "net/http"
 "github.com/SrTristeSad/Layout/packages/httpkit"
)
func New() http.Handler {
 mux:=http.NewServeMux()
 mux.HandleFunc("GET /healthz",func(w http.ResponseWriter,r *http.Request){
  httpkit.JSON(w,200,map[string]string{"service":"identity","status":"ok"})
 })
 mux.HandleFunc("GET /internal/v1/status",func(w http.ResponseWriter,r *http.Request){
  httpkit.JSON(w,200,map[string]any{"service":"identity","status":"ok","authentication_enabled":false})
 })
 return mux
}
