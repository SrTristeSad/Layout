package main

import (
 "context"
 "errors"
 "log"
 "net/http"
 "os"
 "os/signal"
 "syscall"
 "time"

 "github.com/SrTristeSad/Layout/internal/api"
)

func main() {
 addr := os.Getenv("LAYOUT_ADDR")
 if addr == "" { addr = "127.0.0.1:8080" }
 srv := &http.Server{
  Addr: addr, Handler: api.New(),
  ReadHeaderTimeout: 5*time.Second, ReadTimeout: 15*time.Second,
  WriteTimeout: 15*time.Second, IdleTimeout: 60*time.Second,
 }
 ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
 defer stop()
 go func() {
  <-ctx.Done()
  shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
  defer cancel()
  if err := srv.Shutdown(shutdown); err != nil { log.Print(err) }
 }()
 log.Printf("Layout listening on %s", addr)
 if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) { log.Fatal(err) }
}
