package social

import (
 "context"
 "database/sql"
 "errors"
 "os"
 "sync"
 "testing"
 "time"
)

const a="00112233445566778899aabbccddeeff"
const b="11112233445566778899aabbccddeeff"

func TestPairTransitions(t *testing.T){
 var p pair
 run:=func(actor,op string,low bool,want error){
  t.Helper();if err:=p.change(actor,op,low);!errors.Is(err,want){t.Fatalf("%s: %v",op,err)}
 }
 run(a,"follow",true,nil);run(b,"follow",false,nil)
 run(a,"friend-request",true,nil)
 if s:=p.state(b,false);s.Friendship!="incoming"||!s.Following||!s.FollowedBy{t.Fatalf("state: %+v",s)}
 run(a,"friend-accept",true,ErrState)
 run(b,"friend-request",false,ErrState)
 run(b,"friend-decline",false,nil)
 run(a,"friend-request",true,nil);run(b,"friend-accept",false,nil)
 run(b,"block",false,nil)
 if s:=p.state(a,true);s.Friendship!="none"||s.Following||s.FollowedBy||s.Blocking{t.Fatalf("state after block: %+v",s)}
 run(a,"follow",true,ErrBlocked)
 run(a,"friend-request",true,ErrBlocked)
 run(a,"block",true,nil);run(b,"unblock",false,nil)
 run(b,"follow",false,ErrBlocked)
 run(a,"unblock",true,nil)
 if s:=p.state(a,true);s.Friendship!="none"||s.Following||s.FollowedBy||s.Blocking{t.Fatal("unblock restored relationships")}
}
func TestPostgresRelationships(t *testing.T){
 dsn:=os.Getenv("SOCIAL_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 defer db.Exec("DELETE FROM relationship_pairs WHERE low_id=$1 AND high_id=$2",a,b)
 change:=func(actor,target,op string,want error){t.Helper();if err:=p.Change(ctx,actor,target,op);!errors.Is(err,want){t.Fatalf("%s: %v",op,err)}}
 change(a,b,"follow",nil);change(a,b,"follow",nil)
 c,err:=p.Counts(ctx,b);if err!=nil||c.Followers!=1{t.Fatalf("counts: %+v %v",c,err)}
 ids,err:=p.List(ctx,b,"followers","",10);if err!=nil||len(ids)!=1||ids[0]!=a{t.Fatalf("list: %+v %v",ids,err)}
 ids,err=p.List(ctx,b,"followers",a,10);if err!=nil||len(ids)!=0{t.Fatalf("cursor: %+v %v",ids,err)}
 change(a,b,"friend-request",nil);change(a,b,"friend-accept",ErrState);change(b,a,"friend-accept",nil)
 c,err=p.Counts(ctx,a);if err!=nil||c.Friends!=1||c.Following!=1{t.Fatalf("counts: %+v %v",c,err)}
 // Concurrent follow and block must never leave a following edge.
 var wg sync.WaitGroup
 wg.Add(2)
 go func(){defer wg.Done();if e:=p.Change(ctx,a,b,"follow");e!=nil&&!errors.Is(e,ErrBlocked){t.Errorf("follow: %v",e)}}()
 go func(){defer wg.Done();if e:=p.Change(ctx,b,a,"block");e!=nil{t.Errorf("block: %v",e)}}()
 wg.Wait()
 s,err:=p.State(ctx,a,b);if err!=nil||s.Following||s.FollowedBy||s.Friendship!="none"||s.Blocking{t.Fatalf("state: %+v %v",s,err)}
 change(a,b,"friend-request",ErrBlocked)
 change(b,a,"unblock",nil);change(a,b,"follow",nil)
 change(a,b,"unfollow",nil)
 var n int
 if err=db.QueryRowContext(ctx,"SELECT count(*) FROM relationship_pairs WHERE low_id=$1 AND high_id=$2",a,b).Scan(&n);err!=nil||n!=0{t.Fatalf("empty row: %d %v",n,err)}
}
