package main

import (
 "log"
 "github.com/SrTristeSad/Layout/services/identity/internal/identity"
 "github.com/SrTristeSad/Layout/packages/httpkit"
)
func main(){
 if err:=httpkit.Serve(httpkit.Env("IDENTITY_ADDR","127.0.0.1:8081"),identity.New());err!=nil{log.Fatal(err)}
}
