package main

import (
 "context"
 "database/sql"
 "log"
 "os"
 "time"

 "github.com/SrTristeSad/Layout/services/identity/internal/identity"
 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/mailkit"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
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
 var recovery *identity.Recovery
 if address:=os.Getenv("IDENTITY_SMTP_ADDR");address!=""{
  mailer:=mailkit.SMTP{Address:address,From:os.Getenv("IDENTITY_SMTP_FROM"),Username:os.Getenv("IDENTITY_SMTP_USER"),Password:os.Getenv("IDENTITY_SMTP_PASSWORD"),Mode:httpkit.Env("IDENTITY_SMTP_MODE","starttls")}
  if err:=mailer.Validate();err!=nil{log.Fatal("invalid Identity SMTP configuration")}
  recovery=identity.NewRecovery(store,mailer)
  workerDone:=make(chan struct{})
  go func(){defer close(workerDone);recovery.Run(cleanupCtx)}()
  defer func(){stopCleanup();<-workerDone}()
 }
 var mfa *identity.MFA
 if key:=os.Getenv("IDENTITY_MFA_KEY");key!=""{
  mfa,err=identity.NewMFA(key);if err!=nil{log.Fatal("invalid IDENTITY_MFA_KEY")}
 }
 keys,err:=serviceauth.Parse(os.Getenv("IDENTITY_SERVICE_KEYS"));if err!=nil{log.Fatal("invalid IDENTITY_SERVICE_KEYS")}
 if err=httpkit.Serve(httpkit.Env("IDENTITY_ADDR","127.0.0.1:8081"),identity.NewWithServices(store,recovery,mfa,keys));err!=nil{log.Print(err);stopCleanup();<-done;os.Exit(1)}
}
