package main

import (
 "context"
 "database/sql"
 "log"
 "os"
 "time"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/identityclient"
 "github.com/SrTristeSad/Layout/packages/socialclient"
 "github.com/SrTristeSad/Layout/services/chat/internal/chat"
)
func main(){
 dsn:=os.Getenv("CHAT_DATABASE_URL");if dsn==""{log.Fatal("CHAT_DATABASE_URL is required")}
 identity,err:=identityclient.New(httpkit.Env("IDENTITY_URL","http://127.0.0.1:8081"),"chat",os.Getenv("CHAT_IDENTITY_KEY"));if err!=nil{log.Fatal("invalid Chat Identity configuration")}
 social,err:=socialclient.NewForService(httpkit.Env("SOCIAL_URL","http://127.0.0.1:8083"),"chat",os.Getenv("CHAT_SOCIAL_KEY"));if err!=nil{log.Fatal("invalid Chat Social configuration")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{log.Fatal("invalid Chat database configuration")};defer db.Close()
 db.SetMaxOpenConns(12);db.SetMaxIdleConns(4);db.SetConnMaxLifetime(30*time.Minute)
 store:=chat.Postgres{DB:db}
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);err=store.Migrate(ctx);cancel()
 if err!=nil{log.Fatal("chat migration failed")}
 origins,err:=chat.ParseOrigins(os.Getenv("CHAT_WS_ORIGINS"));if err!=nil{log.Fatal("invalid CHAT_WS_ORIGINS")}
 if err=httpkit.Serve(httpkit.Env("CHAT_ADDR","127.0.0.1:8087"),chat.NewWithOrigins(store,identity,social,origins));err!=nil{log.Fatal(err)}
}
