package main

import (
 "log"
 "os"
 "github.com/SrTristeSad/Layout/packages/platformconfig"
 "github.com/SrTristeSad/Layout/gateway/internal/gateway"
 "github.com/SrTristeSad/Layout/packages/httpkit"
)

func main() {
 h, err := gateway.NewWithPayments(httpkit.Env("IDENTITY_URL","http://127.0.0.1:8081"),httpkit.Env("USERS_URL","http://127.0.0.1:8082"),httpkit.Env("SOCIAL_URL","http://127.0.0.1:8083"),httpkit.Env("POSTS_URL","http://127.0.0.1:8084"),httpkit.Env("MEDIA_URL","http://127.0.0.1:8085"),httpkit.Env("FEED_URL","http://127.0.0.1:8086"),httpkit.Env("CHAT_URL","http://127.0.0.1:8087"),httpkit.Env("NOTIFICATIONS_URL","http://127.0.0.1:8088"),httpkit.Env("COMMUNITY_URL","http://127.0.0.1:8089"),httpkit.Env("ADMIN_URL","http://127.0.0.1:8090"),httpkit.Env("MODERATION_URL","http://127.0.0.1:8091"),httpkit.Env("PAYMENTS_URL","http://127.0.0.1:8092"))
 if err != nil { log.Fatal(err) }
 config,err:=platformconfig.NewClient(httpkit.Env("ADMIN_URL","http://127.0.0.1:8090"),os.Getenv("GATEWAY_ADMIN_KEY"));if err!=nil{log.Fatal("invalid Gateway Admin configuration")}
 h=gateway.WithPlatformConfig(h,config)
 if err := httpkit.Serve(httpkit.Env("GATEWAY_ADDR","127.0.0.1:8080"), h); err != nil { log.Fatal(err) }
}
