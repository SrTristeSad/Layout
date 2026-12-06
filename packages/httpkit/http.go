package httpkit

import (
 "context"
 "encoding/json"
 "errors"
 "log"
 "net/http"
 "os"
 "os/signal"
 "syscall"
 "time"
)

func Env(key, fallback string) string {
 if v := os.Getenv(key); v != "" { return v }
 return fallback
}

func JSON(w http.ResponseWriter, status int, data any) {
 w.Header().Set("Content-Type", "application/json")
 w.Header().Set("X-Content-Type-Options", "nosniff")
 w.Header().Set("Cache-Control", "no-store")
 w.WriteHeader(status)
 _ = json.NewEncoder(w).Encode(data)
}

func Serve(addr string, handler http.Handler) error {
 srv := &http.Server{Addr:addr, Handler:handler, ReadHeaderTimeout:5*time.Second,
  ReadTimeout:15*time.Second, WriteTimeout:15*time.Second, IdleTimeout:60*time.Second, MaxHeaderBytes:1<<20}
 ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
 defer stop()
 done := make(chan error,1)
 go func(){ done <- srv.ListenAndServe() }()
 log.Printf("listening on %s",addr)
 select {
 case err := <-done:
  if errors.Is(err,http.ErrServerClosed) { return nil }; return err
 case <-ctx.Done():
  shutdown, cancel := context.WithTimeout(context.Background(),10*time.Second)
  defer cancel()
  return srv.Shutdown(shutdown)
 }
}
