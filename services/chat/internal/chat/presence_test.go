package chat

import (
 "context"
 "net/http/httptest"
 "strings"
 "testing"
 "time"

 "github.com/gorilla/websocket"
 "github.com/SrTristeSad/Layout/packages/identityclient"
)
func TestPresenceHub(t *testing.T){
 h:=newPresenceHub();now:=time.Now()
 first:=h.join(c,a);second:=h.join(c,b);third:=h.join(c,b)
 unrelated:=h.join(b,b);own:=h.join(c,a)
 if got:=h.peer(first,now);!got.Online||got.Typing{t.Fatal(got)}
 h.typing(second,true,now)
 if got:=h.peer(first,now);!got.Online||!got.Typing{t.Fatal(got)}
 if got:=h.peer(third,now);!got.Online||got.Typing{t.Fatal("own account leaked",got)}
 if got:=h.peer(unrelated,now);got.Online||got.Typing{t.Fatal("cross-room leak",got)}
 if got:=h.peer(first,now.Add(typingTTL));got.Typing{t.Fatal("typing did not expire")}
 h.typing(third,true,now);h.typing(second,false,now)
 if !h.peer(first,now).Typing{t.Fatal("multi-connection state lost")}
 h.leave(third)
 if got:=h.peer(first,now);!got.Online||got.Typing{t.Fatal("incorrect disconnect",got)}
 h.leave(second)
 if h.peer(first,now).Online{t.Fatal("peer still online")}
 for i:=0;i<100;i++{h.notify(c)}
 if len(first.wake)!=1{t.Fatal("unbounded wake queue")}
 h.leave(first);h.leave(own);h.leave(unrelated)
 if len(h.rooms)!=0{t.Fatal("empty rooms retained")}
}
type presenceIdentity struct{}
func(presenceIdentity) Introspect(_ context.Context,token string)(identityclient.Principal,error){
 actor:=""
 switch token{case "Bearer alice":actor=a;case "Bearer bob":actor=b;default:return identityclient.Principal{},identityclient.ErrInvalidSession}
 return identityclient.Principal{AccountID:actor,Permissions:[]string{"account.self"}},nil
}
func(presenceIdentity) AccountExists(context.Context,string)(bool,error){return true,nil}
type presenceStore struct{Store}
func(presenceStore) Get(_ context.Context,id,actor string)(Conversation,error){
 if id!=c||(actor!=a&&actor!=b){return Conversation{},ErrMissing}
 peer:=b;if actor==b{peer=a}
 return Conversation{ID:c,PeerID:peer},nil
}
func(s presenceStore) Sync(ctx context.Context,id,actor string,after int64,limit int)(SyncPage,error){
 v,err:=s.Get(ctx,id,actor);if err!=nil{return SyncPage{},err}
 return SyncPage{Conversation:v,Items:[]Message{},NextSeq:after},nil
}
func TestPresenceStream(t *testing.T){
 social:=&streamSocial{}
 server:=httptest.NewServer(New(presenceStore{},presenceIdentity{},social));defer server.Close()
 endpoint:="ws"+strings.TrimPrefix(server.URL,"http")+"/internal/v1/conversations/"+c+"/stream"
 connect:=func(token string)*websocket.Conn{
  t.Helper();conn,_,err:=websocket.DefaultDialer.Dial(endpoint,nil);if err!=nil{t.Fatal(err)}
  t.Cleanup(func(){conn.Close()})
  if err=conn.WriteJSON(map[string]any{"authorization":token,"after":0});err!=nil{t.Fatal(err)}
  return conn
 }
 read:=func(conn *websocket.Conn,online,typing bool){
  t.Helper();conn.SetReadDeadline(time.Now().Add(9*time.Second))
  for {
   var event socketEvent
   if err:=conn.ReadJSON(&event);err!=nil{t.Fatal(err)}
   if event.Presence!=nil&&event.Presence.Online==online&&event.Presence.Typing==typing{return}
  }
 }
 alice:=connect("Bearer alice");read(alice,false,false)
 bob:=connect("Bearer bob");read(bob,true,false);read(alice,true,false)
 if err:=bob.WriteJSON(map[string]any{"type":"typing","active":true});err!=nil{t.Fatal(err)}
 read(alice,true,true)
 if err:=bob.WriteJSON(map[string]any{"type":"typing","active":false});err!=nil{t.Fatal(err)}
 read(alice,true,false)
 bob.Close();read(alice,false,false)
 if err:=alice.WriteJSON(map[string]any{"type":"typing","active":true,"actor":b});err!=nil{t.Fatal(err)}
 alice.SetReadDeadline(time.Now().Add(5*time.Second))
 if _,_,err:=alice.ReadMessage();!websocket.IsCloseError(err,websocket.ClosePolicyViolation){t.Fatal("invalid command accepted",err)}
}
