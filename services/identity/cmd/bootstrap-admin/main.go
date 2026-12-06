// bootstrap-admin promotes an existing verified account once, locally.
package main

import (
 "context"
 "database/sql"
 "encoding/hex"
 "errors"
 "log"
 "os"
 "time"

 "github.com/SrTristeSad/Layout/services/identity/internal/identity"
)

func main(){
 if len(os.Args)!=2{log.Fatal("usage: bootstrap-admin ACCOUNT_ID")}
 id:=os.Args[1];raw,err:=hex.DecodeString(id)
 if err!=nil||len(raw)!=16||hex.EncodeToString(raw)!=id{log.Fatal("invalid account ID")}
 dsn:=os.Getenv("IDENTITY_DATABASE_URL");if dsn==""{log.Fatal("IDENTITY_DATABASE_URL is required")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{log.Fatal("invalid database configuration")};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 store:=identity.Postgres{DB:db}
 if err=store.Migrate(ctx);err!=nil{log.Fatal("identity migration failed")}
 if err=store.BootstrapAdmin(ctx,id);err!=nil{
  switch{
  case errors.Is(err,identity.ErrBootstrap):log.Fatal("administrator already initialized")
  case errors.Is(err,identity.ErrMissing):log.Fatal("account not found")
  case errors.Is(err,identity.ErrForbidden):log.Fatal("account email must be verified")
  default:log.Fatal("administrator initialization failed")
  }
 }
 log.Print("first administrator initialized")
}
