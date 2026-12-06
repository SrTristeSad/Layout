package main

import (
 "context"
 "database/sql"
 "log"
 "os"
 "time"

 "github.com/SrTristeSad/Layout/services/identity/internal/identity"
 "github.com/SrTristeSad/Layout/packages/httpkit"
)
func main(){
 dsn:=os.Getenv("IDENTITY_DATABASE_URL")
 if dsn==""{log.Fatal("IDENTITY_DATABASE_URL is required")}
 db,err:=sql.Open("postgres",dsn)
 if err!=nil{log.Fatal("invalid database configuration")}
 defer db.Close()
 db.SetMaxOpenConns(12);db.SetMaxIdleConns(4);db.SetConnMaxLifetime(30*time.Minute)
 store:=identity.Postgres{DB:db}
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second)
 err=store.Migrate(ctx);cancel()
 if err!=nil{log.Fatal("identity database migration failed; verify connection and database permissions")}
 cleanupCtx,stopCleanup:=context.WithCancel(context.Background())
 done:=make(chan struct{})
 go func(){
  defer close(done)
  ticker:=time.NewTicker(15*time.Minute);defer ticker.Stop()
  for {
   ctx,cancel:=context.WithTimeout(cleanupCtx,10*time.Second)
   if _,err:=store.PurgeExpired(ctx);err!=nil && cleanupCtx.Err()==nil{log.Print("identity session cleanup failed")};cancel()
   select{case <-cleanupCtx.Done():return;case <-ticker.C:}
  }
 }()
 defer func(){stopCleanup();<-done}()
 if err=httpkit.Serve(httpkit.Env("IDENTITY_ADDR","127.0.0.1:8081"),identity.New(store));err!=nil{log.Print(err);stopCleanup();<-done;os.Exit(1)}
}
