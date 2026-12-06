package main

import(
 "context"
 "database/sql"
 "log"
 "os"
 "time"
 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/identityclient"
 "github.com/SrTristeSad/Layout/services/payments/internal/payments"
)
func main(){
 if os.Getenv("PAYMENTS_TEST_MODE")!="true"{log.Fatal("Payments supports test credits only; set PAYMENTS_TEST_MODE=true explicitly")}
 dsn:=os.Getenv("PAYMENTS_DATABASE_URL");if dsn==""{log.Fatal("PAYMENTS_DATABASE_URL is required")}
 auth,err:=identityclient.New(httpkit.Env("IDENTITY_URL","http://127.0.0.1:8081"),"payments",os.Getenv("PAYMENTS_IDENTITY_KEY"));if err!=nil{log.Fatal("invalid Payments Identity configuration")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{log.Fatal("invalid database configuration")};defer db.Close()
 db.SetMaxOpenConns(8);db.SetMaxIdleConns(2);db.SetConnMaxLifetime(30*time.Minute)
 store:=payments.Postgres{DB:db}
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);err=store.Migrate(ctx);cancel();if err!=nil{log.Fatal("payments migration failed")}
 if err=httpkit.Serve(httpkit.Env("PAYMENTS_ADDR","127.0.0.1:8092"),payments.New(store,auth));err!=nil{log.Fatal(err)}
}
