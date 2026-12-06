package posts

import (
 "context"
 "database/sql"
 "errors"
 "os"
 "testing"
 "time"
)
const a="00112233445566778899aabbccddeeff"
const b="11112233445566778899aabbccddeeff"
const c="22112233445566778899aabbccddeeff"
func TestPostgresPosts(t *testing.T){
 dsn:=os.Getenv("POSTS_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 id,err:=newID();if err!=nil{t.Fatal(err)};defer db.Exec("DELETE FROM posts WHERE id=$1",id)
 v,err:=p.Create(ctx,Post{ID:id,AuthorID:a,Body:"hello",Visibility:"public"});if err!=nil{t.Fatal(err)}
 if v.Revision!=1{t.Fatal(v.Revision)}
 if _,err=p.Update(ctx,Post{ID:id,AuthorID:b,Body:"bad",Visibility:"private"});!errors.Is(err,ErrMissing){t.Fatalf("unauthorized update: %v",err)}
 if err=p.Delete(ctx,id,b);!errors.Is(err,ErrMissing){t.Fatalf("unauthorized delete: %v",err)}
 cid,err:=newID();if err!=nil{t.Fatal(err)}
 if _,err=p.AddComment(ctx,Comment{ID:cid,PostID:id,AuthorID:b,Body:"comment"},v.Revision);err!=nil{t.Fatal(err)}
 if err=p.React(ctx,id,b,"like",v.Revision);err!=nil{t.Fatal(err)}
 if err=p.React(ctx,id,b,"love",v.Revision);err!=nil{t.Fatal(err)}
 var n int
 if err=db.QueryRowContext(ctx,"SELECT count(*) FROM reactions WHERE post_id=$1",id).Scan(&n);err!=nil||n!=1{t.Fatal(n,err)}
 v,err=p.Update(ctx,Post{ID:id,AuthorID:a,Body:"edited",Visibility:"private"});if err!=nil||v.Revision!=2{t.Fatal(v,err)}
 if err=p.React(ctx,id,c,"like",1);!errors.Is(err,ErrChanged){t.Fatal("stale authorization",err)}
 if _,err=p.AddComment(ctx,Comment{ID:c,PostID:id,AuthorID:b,Body:"late"},1);!errors.Is(err,ErrChanged){t.Fatal("stale comment",err)}
 if err=p.DeleteComment(ctx,id,cid,c);!errors.Is(err,ErrMissing){t.Fatal("unauthorized comment deletion",err)}
 if err=p.DeleteComment(ctx,id,cid,b);err!=nil{t.Fatal(err)}
 if err=p.Delete(ctx,id,a);err!=nil{t.Fatal(err)}
 if err=db.QueryRowContext(ctx,"SELECT count(*) FROM reactions WHERE post_id=$1",id).Scan(&n);err!=nil||n!=0{t.Fatal("cascade",n,err)}
}
