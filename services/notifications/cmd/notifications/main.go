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
 "github.com/SrTristeSad/Layout/packages/socialclient"
 "github.com/SrTristeSad/Layout/services/notifications/internal/notifications"
)
func main(){
 dsn:=os.Getenv("NOTIFICATIONS_DATABASE_URL");if dsn==""{log.Fatal("NOTIFICATIONS_DATABASE_URL is required")}
 auth,err:=identityclient.New(httpkit.Env("IDENTITY_URL","http://127.0.0.1:8081"),"notifications",os.Getenv("NOTIFICATIONS_IDENTITY_KEY"));if err!=nil{log.Fatal("invalid Notifications Identity configuration")}
 keys,err:=serviceauth.Parse(os.Getenv("NOTIFICATIONS_SERVICE_KEYS"));if err!=nil{log.Fatal("invalid NOTIFICATIONS_SERVICE_KEYS")}
 social,err:=socialclient.NewForService(httpkit.Env("SOCIAL_URL","http://127.0.0.1:8083"),"notifications",os.Getenv("NOTIFICATIONS_SOCIAL_KEY"));if err!=nil{log.Fatal("invalid Notifications Social configuration")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{log.Fatal("invalid database configuration")};defer db.Close()
 db.SetMaxOpenConns(8);db.SetMaxIdleConns(2);db.SetConnMaxLifetime(30*time.Minute)
 store:=notifications.Postgres{DB:db}
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);err=store.Migrate(ctx);cancel()
 if err!=nil{log.Fatal("notifications migration failed")}
 if err=httpkit.Serve(httpkit.Env("NOTIFICATIONS_ADDR","127.0.0.1:8088"),notifications.NewWithSocial(store,auth,keys,social));err!=nil{log.Fatal(err)}
}
