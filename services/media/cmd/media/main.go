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
 "github.com/SrTristeSad/Layout/services/media/internal/media"
)
func main(){
 dsn:=os.Getenv("MEDIA_DATABASE_URL");if dsn==""{log.Fatal("MEDIA_DATABASE_URL is required")}
 auth,err:=identityclient.New(httpkit.Env("IDENTITY_URL","http://127.0.0.1:8081"),"media",os.Getenv("MEDIA_IDENTITY_KEY"));if err!=nil{log.Fatal("invalid Media Identity configuration")}
 storage,err:=media.NewLocal(os.Getenv("MEDIA_STORAGE_DIR"));if err!=nil{log.Fatal("invalid MEDIA_STORAGE_DIR")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{log.Fatal("invalid Media database configuration")};defer db.Close()
 db.SetMaxOpenConns(8);db.SetMaxIdleConns(2);db.SetConnMaxLifetime(30*time.Minute)
 store:=media.Postgres{DB:db}
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);err=store.Migrate(ctx);cancel()
 if err!=nil{log.Fatal("media migration failed")}
 keys,err:=serviceauth.Parse(os.Getenv("MEDIA_SERVICE_KEYS"));if err!=nil{log.Fatal("invalid MEDIA_SERVICE_KEYS")}
 if err=httpkit.Serve(httpkit.Env("MEDIA_ADDR","127.0.0.1:8085"),media.NewWithServices(store,storage,auth,keys));err!=nil{log.Fatal(err)}
}
