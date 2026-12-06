package main

import (
 "context"
 "database/sql"
 "log"
 "os"
 "time"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/identityclient"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
 "github.com/SrTristeSad/Layout/services/social/internal/social"
)
func main(){
 dsn:=os.Getenv("SOCIAL_DATABASE_URL");if dsn==""{log.Fatal("SOCIAL_DATABASE_URL is required")}
 id,err:=identityclient.New(httpkit.Env("IDENTITY_URL","http://127.0.0.1:8081"),"social",os.Getenv("SOCIAL_IDENTITY_KEY"));if err!=nil{log.Fatal("invalid Social Identity configuration")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{log.Fatal("invalid Social database configuration")};defer db.Close()
 db.SetMaxOpenConns(12);db.SetMaxIdleConns(4);db.SetConnMaxLifetime(30*time.Minute)
 store:=social.Postgres{DB:db}
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);err=store.Migrate(ctx);cancel()
 if err!=nil{log.Fatal("social migration failed")}
 keys,err:=serviceauth.Parse(os.Getenv("SOCIAL_SERVICE_KEYS"));if err!=nil{log.Fatal("invalid SOCIAL_SERVICE_KEYS")}
 if err=httpkit.Serve(httpkit.Env("SOCIAL_ADDR","127.0.0.1:8083"),social.NewWithAccess(store,id,keys));err!=nil{log.Fatal(err)}
}
