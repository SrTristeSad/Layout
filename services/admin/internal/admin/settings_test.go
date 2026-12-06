package admin

import (
 "context"
 "database/sql"
 "errors"
 "os"
 "testing"
 "time"
 "github.com/SrTristeSad/Layout/packages/platformconfig"
)
func TestPostgresSettings(t *testing.T){
 dsn:=os.Getenv("ADMIN_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 v,err:=p.Get(ctx);if err!=nil||v.Name!="Layout"||!v.Valid()||!v.Registration||v.Maintenance{t.Fatal(v,err)}
 defer db.Exec("UPDATE platform_settings SET name='Layout',registration_enabled=true,maintenance=false,chat_enabled=true,community_enabled=true,revision=1; DELETE FROM settings_audit")
 actor:="00112233445566778899aabbccddeeff"
 next:=v;next.Name="Test";next.Registration=false
 updated,err:=p.Set(ctx,actor,next);if err!=nil||updated.Revision!=v.Revision+1||updated.Registration{t.Fatal(updated,err)}
 if _,err=p.Set(ctx,actor,next);!errors.Is(err,ErrConflict){t.Fatal("stale write",err)}
 same,err:=p.Set(ctx,actor,updated);if err!=nil||same!=updated{t.Fatal(same,err)}
 entries,err:=p.Audit(ctx,0,50);if err!=nil||len(entries)!=1||entries[0].Actor!=actor{t.Fatal(entries,err)}
 if _,err=p.Set(ctx,actor,platformconfig.Config{});!errors.Is(err,ErrConflict){t.Fatal(err)}
}
