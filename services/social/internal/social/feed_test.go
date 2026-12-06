package social

import (
 "context"
 "database/sql"
 "os"
 "testing"
 "time"
)
func TestPostgresFeedAuthors(t *testing.T){
 dsn:=os.Getenv("SOCIAL_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 third:="22112233445566778899aabbccddeeff"
 defer db.Exec("DELETE FROM relationship_pairs WHERE low_id=$1 AND high_id IN ($2,$3)",a,b,third)
 change:=func(actor,target,op string){t.Helper();if e:=p.Change(ctx,actor,target,op);e!=nil{t.Fatal(e)}}
 change(a,b,"follow");change(third,a,"friend-request")
 authors,err:=p.FeedAuthors(ctx,a);if err!=nil||len(authors)!=1||authors[0].ID!=b||authors[0].Friend{t.Fatal(authors,err)}
 change(a,third,"friend-accept")
 authors,err=p.FeedAuthors(ctx,a);if err!=nil||len(authors)!=2||authors[1].ID!=third||!authors[1].Friend{t.Fatal(authors,err)}
 change(b,a,"block")
 authors,err=p.FeedAuthors(ctx,a);if err!=nil||len(authors)!=1||authors[0].ID!=third{t.Fatal(authors,err)}
}
