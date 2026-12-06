package main

import (
 "context"
 "database/sql"
 "log"
 "os"
 "time"
 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/notificationkit"
 "github.com/SrTristeSad/Layout/packages/identityclient"
 "github.com/SrTristeSad/Layout/services/moderation/internal/moderation"
)
func main(){
 dsn:=os.Getenv("MODERATION_DATABASE_URL");if dsn==""{log.Fatal("MODERATION_DATABASE_URL is required")}
 auth,err:=identityclient.New(httpkit.Env("IDENTITY_URL","http://127.0.0.1:8081"),"moderation",os.Getenv("MODERATION_IDENTITY_KEY"));if err!=nil{log.Fatal("invalid Moderation Identity configuration")}
 posts,err:=moderation.NewPostClient(httpkit.Env("POSTS_URL","http://127.0.0.1:8084"));if err!=nil{log.Fatal("invalid Posts origin")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{log.Fatal("invalid database configuration")};defer db.Close()
 db.SetMaxOpenConns(8);db.SetMaxIdleConns(2);db.SetConnMaxLifetime(30*time.Minute)
 var publisher *notificationkit.Client
 if key:=os.Getenv("MODERATION_NOTIFICATIONS_KEY");key!=""{publisher,err=notificationkit.New(httpkit.Env("NOTIFICATIONS_URL","http://127.0.0.1:8088"),"moderation",key);if err!=nil{log.Fatal("invalid Moderation Notifications configuration")}}
 store:=moderation.Postgres{DB:db,Notify:publisher!=nil}
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);err=store.Migrate(ctx);cancel();if err!=nil{log.Fatal("moderation migration failed")}
 enforcer,err:=moderation.NewEnforcementClient(posts,os.Getenv("MODERATION_POSTS_KEY"));if err!=nil{log.Fatal("invalid MODERATION_POSTS_KEY")}
 if err=enforcer.WithIdentity(httpkit.Env("IDENTITY_URL","http://127.0.0.1:8081"),os.Getenv("MODERATION_IDENTITY_KEY"));err!=nil{log.Fatal("invalid Identity enforcement configuration")}
 worker,stop:=context.WithCancel(context.Background());done:=make(chan struct{})
 go func(){defer close(done);store.RunEnforcement(worker,enforcer)}();defer func(){stop();<-done}()
 retentionDone:=make(chan struct{});go func(){defer close(retentionDone);store.RunEvidenceRetention(worker)}();defer func(){stop();<-retentionDone}()
 if publisher!=nil{notifyDone:=make(chan struct{});go func(){defer close(notifyDone);notificationkit.Outbox{DB:db}.Run(worker,publisher)}();defer func(){stop();<-notifyDone}()}
 if err=httpkit.Serve(httpkit.Env("MODERATION_ADDR","127.0.0.1:8091"),moderation.New(store,auth,posts));err!=nil{log.Fatal(err)}
}
