package main

import (
 "log"
 "os"
 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/identityclient"
 "github.com/SrTristeSad/Layout/services/admin/internal/admin"
)
func main(){
 client,err:=identityclient.New(httpkit.Env("IDENTITY_URL","http://127.0.0.1:8081"),"admin",os.Getenv("ADMIN_IDENTITY_KEY"));if err!=nil{log.Fatal("invalid Admin Identity configuration")}
 if err=httpkit.Serve(httpkit.Env("ADMIN_ADDR","127.0.0.1:8090"),admin.New(client));err!=nil{log.Fatal(err)}
}
