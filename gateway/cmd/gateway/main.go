package main

import (
 "log"
 "github.com/SrTristeSad/Layout/gateway/internal/gateway"
 "github.com/SrTristeSad/Layout/packages/httpkit"
)

func main() {
 h, err := gateway.NewWithFeed(httpkit.Env("IDENTITY_URL","http://127.0.0.1:8081"),httpkit.Env("USERS_URL","http://127.0.0.1:8082"),httpkit.Env("SOCIAL_URL","http://127.0.0.1:8083"),httpkit.Env("POSTS_URL","http://127.0.0.1:8084"),httpkit.Env("MEDIA_URL","http://127.0.0.1:8085"),httpkit.Env("FEED_URL","http://127.0.0.1:8086"))
 if err != nil { log.Fatal(err) }
 if err := httpkit.Serve(httpkit.Env("GATEWAY_ADDR","127.0.0.1:8080"), h); err != nil { log.Fatal(err) }
}
