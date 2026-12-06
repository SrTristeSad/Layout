package main

import (
 "context"
 "database/sql"
 "log"
 "os"
 "time"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/identityclient"
 "github.com/SrTristeSad/Layout/packages/notificationkit"
 "github.com/SrTristeSad/Layout/packages/socialclient"
 "github.com/SrTristeSad/Layout/packages/mediaclient"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
 "github.com/SrTristeSad/Layout/packages/communityclient"
 "github.com/SrTristeSad/Layout/services/posts/internal/posts"
)
func main(){
 dsn:=os.Getenv("POSTS_DATABASE_URL");if dsn==""{log.Fatal("POSTS_DATABASE_URL is required")}
 auth,err:=identityclient.New(httpkit.Env("IDENTITY_URL","http://127.0.0.1:8081"),"posts",os.Getenv("POSTS_IDENTITY_KEY"));if err!=nil{log.Fatal("invalid Posts Identity configuration")}
 social,err:=socialclient.New(httpkit.Env("SOCIAL_URL","http://127.0.0.1:8083"),os.Getenv("POSTS_SOCIAL_KEY"));if err!=nil{log.Fatal("invalid Posts Social configuration")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{log.Fatal("invalid Posts database configuration")};defer db.Close()
 db.SetMaxOpenConns(12);db.SetMaxIdleConns(4);db.SetConnMaxLifetime(30*time.Minute)
 var publisher *notificationkit.Client
 if key:=os.Getenv("POSTS_NOTIFICATIONS_KEY");key!=""{
  publisher,err=notificationkit.New(httpkit.Env("NOTIFICATIONS_URL","http://127.0.0.1:8088"),"posts",key)
  if err!=nil{log.Fatal("invalid Notifications configuration")}
 }
 store:=posts.Postgres{DB:db,Notify:publisher!=nil}
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);err=store.Migrate(ctx);cancel()
 if err!=nil{log.Fatal("posts migration failed")}
 var media mediaclient.Media
 if key:=os.Getenv("POSTS_MEDIA_KEY");key!=""{client,e:=mediaclient.New(httpkit.Env("MEDIA_URL","http://127.0.0.1:8085"),"posts",key);if e!=nil{log.Fatal("invalid Posts Media configuration")};media=client}
 keys,err:=serviceauth.Parse(os.Getenv("POSTS_SERVICE_KEYS"));if err!=nil{log.Fatal("invalid POSTS_SERVICE_KEYS")}
 if publisher!=nil{worker,stop:=context.WithCancel(context.Background());done:=make(chan struct{});go func(){defer close(done);notificationkit.Outbox{DB:db}.Run(worker,publisher)}();defer func(){stop();<-done}()}
 var community posts.CommunityAccess
 if key:=os.Getenv("POSTS_COMMUNITY_KEY");key!=""{client,e:=communityclient.New(httpkit.Env("COMMUNITY_URL","http://127.0.0.1:8089"),key);if e!=nil{log.Fatal("invalid Posts Community configuration")};community=client}
 if err=httpkit.Serve(httpkit.Env("POSTS_ADDR","127.0.0.1:8084"),posts.NewWithCommunity(store,auth,social,media,keys,community));err!=nil{log.Fatal(err)}
}
