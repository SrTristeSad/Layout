package main

import (
 "log"
 "context"
 "database/sql"
 "time"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
 "os"
 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/identityclient"
 "github.com/SrTristeSad/Layout/services/admin/internal/admin"
)
func main(){
 client,err:=identityclient.New(httpkit.Env("IDENTITY_URL","http://127.0.0.1:8081"),"admin",os.Getenv("ADMIN_IDENTITY_KEY"));if err!=nil{log.Fatal("invalid Admin Identity configuration")}
 dsn:=os.Getenv("ADMIN_DATABASE_URL");if dsn==""{log.Fatal("ADMIN_DATABASE_URL is required")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{log.Fatal("invalid Admin database configuration")};defer db.Close()
 db.SetMaxOpenConns(8);db.SetMaxIdleConns(2);db.SetConnMaxLifetime(30*time.Minute)
 store:=admin.Postgres{DB:db}
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);err=store.Migrate(ctx);cancel();if err!=nil{log.Fatal("Admin migration failed")}
 keys,err:=serviceauth.Parse(os.Getenv("ADMIN_SERVICE_KEYS"));if err!=nil{log.Fatal("invalid ADMIN_SERVICE_KEYS")}
 if err=httpkit.Serve(httpkit.Env("ADMIN_ADDR","127.0.0.1:8090"),admin.NewWithSettings(client,store,client,keys));err!=nil{log.Fatal(err)}
}
