package posts

import (
 "context"
 "database/sql"
 "errors"
 "net/http/httptest"
 "os"
 "strings"
 "testing"
 "time"

 "github.com/SrTristeSad/Layout/packages/communityclient"
 "github.com/SrTristeSad/Layout/packages/feedkit"
 "github.com/SrTristeSad/Layout/packages/socialclient"
)
type moderationFake struct{communityPostFake}
func(f *moderationFake) Moderate(_ context.Context,community,id,actor string,hidden bool)error{
 if f.p.ID!=id||f.p.CommunityID!=community{return ErrMissing}
 f.p.Hidden=hidden;f.p.Revision++;return nil
}
func(f *moderationFake) ModerationAudit(context.Context,string,int64,int)([]ModerationEntry,error){return []ModerationEntry{},nil}
func TestCommunityModerationAPI(t *testing.T){
 s:=&moderationFake{communityPostFake:communityPostFake{attachmentFake:attachmentFake{fakeStore:fakeStore{p:Post{ID:a,AuthorID:b,CommunityID:c,Visibility:"private",Body:"hidden body",MediaIDs:[]string{c}}}}}}
 access:=&communityFake{access:communityclient.Access{Read:true,Interact:true,Publish:true,Kind:"group"}}
 auth:=&fakeAuth{actor:a};social:=&fakeSocial{relations:map[string]socialclient.Relation{}}
 h:=NewWithCommunity(s,auth,social,&mediaFake{owner:b},nil,access)
 send:=func(method,path,body string,want int)string{
  t.Helper();r:=httptest.NewRequest(method,"/internal/v1"+path,strings.NewReader(body));r.Header.Set("Content-Type","application/json");r.Header.Set("Authorization","Bearer test")
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=want{t.Fatalf("%s: %d %s",path,w.Code,w.Body.String())};return w.Body.String()
 }
 timeline:="/communities/"+c+"/posts";mod:=timeline+"/"+a+"/moderation";post:="/posts/"+a
 send("PUT",mod,`{"hidden":true}`,403)
 access.access.Moderate=true;send("PUT",mod,`{"hidden":true}`,204)
 send("GET",post,"",404);send("GET",post+"/media/"+c,"",404);send("GET",post+"/comments","",404)
 if strings.Contains(send("GET",timeline,"",200),"hidden body"){t.Fatal("hidden timeline leak")}
 auth.actor=b;send("PUT",post+"/media",`{"media_ids":[]}`,404);auth.actor=a
 send("PUT",mod,`{"hidden":false}`,204);send("GET",post,"",200)
}
func TestPostgresCommunityModeration(t *testing.T){
 dsn:=os.Getenv("POSTS_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 id,err:=newID();if err!=nil{t.Fatal(err)}
 v,err:=p.Create(ctx,Post{ID:id,AuthorID:a,CommunityID:c,Visibility:"private",Body:"moderation"});if err!=nil{t.Fatal(err)}
 defer db.Exec("DELETE FROM posts WHERE id=$1",id)
 defer db.Exec("DELETE FROM community_post_audit WHERE post_id=$1",id)
 if err=p.Moderate(ctx,b,id,b,true);!errors.Is(err,ErrMissing){t.Fatal("wrong community",err)}
 if err=p.Moderate(ctx,c,id,b,true);err!=nil{t.Fatal(err)}
 if err=p.Moderate(ctx,c,id,b,true);err!=nil{t.Fatal(err)}
 current,err:=p.Get(ctx,id);if err!=nil||!current.Hidden||current.Revision!=v.Revision+1{t.Fatal(current,err)}
 items,err:=p.CommunityTimeline(ctx,c,feedkit.Cursor{},50);if err!=nil||len(items)!=0{t.Fatal(items,err)}
 if _,err=p.UpdateCommunity(ctx,Post{ID:id,AuthorID:a,CommunityID:c,Body:"bad"});!errors.Is(err,ErrMissing){t.Fatal("hidden edit",err)}
 if _,err=p.SetMedia(ctx,id,a,[]string{b});!errors.Is(err,ErrMissing){t.Fatal("hidden media",err)}
 if err=p.React(ctx,id,b,"like",v.Revision);!errors.Is(err,ErrChanged){t.Fatal("stale reaction",err)}
 if err=p.Moderate(ctx,c,id,b,false);err!=nil{t.Fatal(err)}
 items,err=p.CommunityTimeline(ctx,c,feedkit.Cursor{},50);if err!=nil||len(items)!=1{t.Fatal(items,err)}
 audit,err:=p.ModerationAudit(ctx,c,0,50);if err!=nil||len(audit)!=2||audit[0].Hidden||!audit[1].Hidden{t.Fatal(audit,err)}
}
