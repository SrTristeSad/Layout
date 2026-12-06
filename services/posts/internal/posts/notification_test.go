package posts

import (
 "context"
 "database/sql"
 "os"
 "testing"
 "time"
 "github.com/SrTristeSad/Layout/packages/notificationkit"
)
func TestPostNotificationOutbox(t *testing.T){
 dsn:=os.Getenv("POSTS_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db,Notify:true};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 id,err:=newID();if err!=nil{t.Fatal(err)}
 post,err:=p.Create(ctx,Post{ID:id,AuthorID:a,Body:"notification test",Visibility:"public"});if err!=nil{t.Fatal(err)}
 defer db.Exec("DELETE FROM posts WHERE id=$1",id)
 defer db.Exec("DELETE FROM notification_outbox WHERE resource_id=$1",id)
 cid,err:=newID();if err!=nil{t.Fatal(err)}
 if _,err=p.AddComment(ctx,Comment{ID:cid,PostID:id,AuthorID:b,Body:"hello"},post.Revision);err!=nil{t.Fatal(err)}
 if err=p.React(ctx,id,b,"like",post.Revision);err!=nil{t.Fatal(err)}
 if err=p.React(ctx,id,b,"love",post.Revision);err!=nil{t.Fatal(err)}
 if err=p.React(ctx,id,a,"like",post.Revision);err!=nil{t.Fatal(err)}
 events,err:= (notificationkit.Outbox{DB:db}).Claim(ctx);if err!=nil{t.Fatal(err)}
 count:=map[string]int{}
 for _,e:=range events{if e.Resource==id{if e.Recipient!=a||e.Actor!=b||!e.Valid("posts"){t.Fatal(e)};count[e.Kind]++}}
 if count["comment"]!=1||count["reaction"]!=1{t.Fatal(count)}
 if err=p.React(ctx,id,b,"",0);err!=nil{t.Fatal(err)}
 if err=p.React(ctx,id,b,"like",post.Revision);err!=nil{t.Fatal(err)}
 var n int
 if err=db.QueryRowContext(ctx,"SELECT count(*) FROM notification_outbox WHERE resource_id=$1",id).Scan(&n);err!=nil||n!=3{t.Fatal(n,err)}
}
