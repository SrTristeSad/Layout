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
 "github.com/SrTristeSad/Layout/packages/mediaclient"
 "github.com/SrTristeSad/Layout/services/community/internal/community"
)
func main(){
 dsn:=os.Getenv("COMMUNITY_DATABASE_URL");if dsn==""{log.Fatal("COMMUNITY_DATABASE_URL is required")}
 auth,err:=identityclient.New(httpkit.Env("IDENTITY_URL","http://127.0.0.1:8081"),"community",os.Getenv("COMMUNITY_IDENTITY_KEY"));if err!=nil{log.Fatal("invalid Community Identity configuration")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{log.Fatal("invalid database configuration")};defer db.Close()
 db.SetMaxOpenConns(8);db.SetMaxIdleConns(2);db.SetConnMaxLifetime(30*time.Minute)
 store:=community.Postgres{DB:db}
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);err=store.Migrate(ctx);cancel()
 if err!=nil{log.Fatal("community migration failed")}
 keys,err:=serviceauth.Parse(os.Getenv("COMMUNITY_SERVICE_KEYS"));if err!=nil{log.Fatal("invalid COMMUNITY_SERVICE_KEYS")}
 var media mediaclient.Media
 if key:=os.Getenv("COMMUNITY_MEDIA_KEY");key!=""{client,e:=mediaclient.New(httpkit.Env("MEDIA_URL","http://127.0.0.1:8085"),"community",key);if e!=nil{log.Fatal("invalid Community Media configuration")};media=client}
 if err=httpkit.Serve(httpkit.Env("COMMUNITY_ADDR","127.0.0.1:8089"),community.NewWithMedia(store,auth,keys,media));err!=nil{log.Fatal(err)}
}
