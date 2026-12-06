package main

import (
 "log"
 "os"

 "github.com/SrTristeSad/Layout/packages/feedkit"
 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/identityclient"
 "github.com/SrTristeSad/Layout/services/feed/internal/feed"
)
func main(){
 auth,err:=identityclient.New(httpkit.Env("IDENTITY_URL","http://127.0.0.1:8081"),"feed",os.Getenv("FEED_IDENTITY_KEY"));if err!=nil{log.Fatal("invalid Feed Identity configuration")}
 graph,err:=feedkit.NewClient(httpkit.Env("SOCIAL_URL","http://127.0.0.1:8083"),os.Getenv("FEED_SOCIAL_KEY"));if err!=nil{log.Fatal("invalid Feed Social configuration")}
 content,err:=feedkit.NewClient(httpkit.Env("POSTS_URL","http://127.0.0.1:8084"),os.Getenv("FEED_POSTS_KEY"));if err!=nil{log.Fatal("invalid Feed Posts configuration")}
 if err=httpkit.Serve(httpkit.Env("FEED_ADDR","127.0.0.1:8086"),feed.New(auth,graph,content));err!=nil{log.Fatal(err)}
}
