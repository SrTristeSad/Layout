package posts

import (
 "context"
 "database/sql"
 "os"
 "testing"
 "time"

 "github.com/SrTristeSad/Layout/packages/feedkit"
)
func TestPostgresFeed(t *testing.T){
 dsn:=os.Getenv("POSTS_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 stranger:="33112233445566778899aabbccddeeff"
 fixed:=time.Date(2026,1,1,12,0,0,0,time.UTC)
 created:=[]string{}
 defer func(){for _,id:=range created{_,_=db.Exec("DELETE FROM posts WHERE id=$1",id)}}()
 for _,v:=range []struct{author,visibility string}{{a,"private"},{b,"public"},{b,"friends"},{b,"private"},{c,"public"},{c,"friends"},{stranger,"public"}}{
  id,e:=newID();if e!=nil{t.Fatal(e)}
  _,e=p.Create(ctx,Post{ID:id,AuthorID:v.author,Body:"feed",Visibility:v.visibility});if e!=nil{t.Fatal(e)}
  created=append(created,id)
  if _,e=db.ExecContext(ctx,"UPDATE posts SET created_at=$2 WHERE id=$1",id,fixed);e!=nil{t.Fatal(e)}
 }
 q:=feedkit.Query{Viewer:a,Authors:[]feedkit.Author{{ID:b,Friend:true},{ID:c}},Limit:2}
 first,err:=p.FeedPosts(ctx,q);if err!=nil||len(first)!=2{t.Fatal(first,err)}
 q.Before=feedkit.Encode(feedkit.Cursor{Time:first[1].CreatedAt,ID:first[1].ID})
 next,err:=p.FeedPosts(ctx,q);if err!=nil||len(next)!=2{t.Fatal(next,err)}
 all:=append(first,next...)
 seen:=map[string]bool{}
 for i,v:=range all{
  if seen[v.ID]||!feedkit.Allowed(a,map[string]bool{b:true,c:false},v)||(i>0&&all[i-1].ID<=v.ID){t.Fatal("invalid feed order/visibility",all)}
  seen[v.ID]=true
 }
 q.Before=feedkit.Encode(feedkit.Cursor{Time:next[1].CreatedAt,ID:next[1].ID})
 last,err:=p.FeedPosts(ctx,q);if err!=nil||len(last)!=0{t.Fatal(last,err)}
}
