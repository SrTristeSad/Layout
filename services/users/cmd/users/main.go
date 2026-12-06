package main

import (
 "context"
 "database/sql"
 "log"
 "os"
 "time"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/identityclient"
 "github.com/SrTristeSad/Layout/services/users/internal/users"
)
func main(){
 dsn:=os.Getenv("USERS_DATABASE_URL");if dsn==""{log.Fatal("USERS_DATABASE_URL is required")}
 auth,err:=identityclient.New(httpkit.Env("IDENTITY_URL","http://127.0.0.1:8081"),"users",os.Getenv("USERS_IDENTITY_KEY"))
 if err!=nil{log.Fatal("invalid users Identity configuration")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{log.Fatal("invalid users database configuration")};defer db.Close()
 db.SetMaxOpenConns(12);db.SetMaxIdleConns(4);db.SetConnMaxLifetime(30*time.Minute)
 store:=users.Postgres{DB:db}
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second)
 err=store.Migrate(ctx);cancel()
 if err!=nil{log.Fatal("users migration failed; verify database connection and permissions")}
 if err=httpkit.Serve(httpkit.Env("USERS_ADDR","127.0.0.1:8082"),users.New(store,auth));err!=nil{log.Fatal(err)}
}
