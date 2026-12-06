package chat

import (
 "context"
 "net/http"
 "net/http/httptest"
 "strings"
 "sync/atomic"
 "testing"
 "time"

 "github.com/gorilla/websocket"
 "github.com/SrTristeSad/Layout/packages/identityclient"
 "github.com/SrTristeSad/Layout/packages/socialclient"
)
type streamIdentity struct{revoked atomic.Bool}
func(i *streamIdentity) Introspect(_ context.Context,token string)(identityclient.Principal,error){
 if token!="Bearer test"||i.revoked.Load(){return identityclient.Principal{},identityclient.ErrInvalidSession}
 return identityclient.Principal{AccountID:a,Permissions:[]string{"account.self"}},nil
}
func(*streamIdentity) AccountExists(context.Context,string)(bool,error){return true,nil}
type streamSocial struct{blocked atomic.Bool}
func(s *streamSocial) Check(_ context.Context,_ string,targets []string)(map[string]socialclient.Relation,error){
 out:=map[string]socialclient.Relation{};for _,id:=range targets{out[id]=socialclient.Relation{Blocked:s.blocked.Load()}};return out,nil
}
type streamStore struct{fakeStore;seq atomic.Int64}
func(s *streamStore) Sync(_ context.Context,id,actor string,after int64,limit int)(SyncPage,error){
 if actor!=a||id!=c{return SyncPage{},ErrMissing}
 seq:=s.seq.Load();if after>seq{return SyncPage{},ErrRead}
 page:=SyncPage{Conversation:Conversation{ID:id,PeerID:b,LastSeq:seq},Items:[]Message{},NextSeq:after}
 if seq>after{page.Items=append(page.Items,Message{ConversationID:id,SenderID:b,Seq:after+1,Body:"hello"});page.NextSeq=after+1;page.HasMore=seq>page.NextSeq}
 return page,nil
}
func TestSocket(t *testing.T){
 identity:=&streamIdentity{};social:=&streamSocial{};store:=&streamStore{}
 store.seq.Store(1)
 server:=httptest.NewServer(NewWithOrigins(store,identity,social,[]string{"https://layout.example"}));defer server.Close()
 endpoint:="ws"+strings.TrimPrefix(server.URL,"http")+"/internal/v1/conversations/"+c+"/stream"
 rejected,resp,err:=websocket.DefaultDialer.Dial(endpoint,http.Header{"Origin":{"https://other.example"}})
 if rejected!=nil{rejected.Close()};if err==nil||resp==nil||resp.StatusCode!=403{t.Fatal("origin accepted",err)}
 connect:=func(after int64,token string)*websocket.Conn{
  t.Helper();conn,_,err:=websocket.DefaultDialer.Dial(endpoint,http.Header{"Origin":{"https://layout.example"}});if err!=nil{t.Fatal(err)}
  t.Cleanup(func(){conn.Close()})
  if err=conn.WriteJSON(map[string]any{"authorization":token,"after":after});err!=nil{t.Fatal(err)}
  conn.SetReadDeadline(time.Now().Add(8*time.Second))
  return conn
 }
 invalid:=connect(0,"bad")
 if _,_,err=invalid.ReadMessage();!websocket.IsCloseError(err,websocket.ClosePolicyViolation){t.Fatal("invalid token accepted",err)}
 conn:=connect(0,"Bearer test")
 var event socketEvent
 if err=conn.ReadJSON(&event);err!=nil||event.Type!="sync"||event.Page==nil||event.Page.NextSeq!=1||len(event.Page.Items)!=1{t.Fatal("initial event",event,err)}
 store.seq.Store(2)
 if err=conn.ReadJSON(&event);err!=nil||event.Page==nil||event.Page.NextSeq!=2||event.Page.Items[0].Seq!=2{t.Fatal("next event",event,err)}
 conn.Close()
 resumed:=connect(2,"Bearer test")
 if err=resumed.ReadJSON(&event);err!=nil||event.Page==nil||event.Page.NextSeq!=2||len(event.Page.Items)!=0{t.Fatal("resume",event,err)}
 social.blocked.Store(true)
 if _,_,err=resumed.ReadMessage();!websocket.IsCloseError(err,websocket.ClosePolicyViolation){t.Fatal("blocked socket not closed",err)}
 social.blocked.Store(false)
 revoked:=connect(2,"Bearer test")
 if err=revoked.ReadJSON(&event);err!=nil{t.Fatal(err)}
 identity.revoked.Store(true)
 if _,_,err=revoked.ReadMessage();!websocket.IsCloseError(err,websocket.ClosePolicyViolation){t.Fatal("revoked socket not closed",err)}
}
func TestSocketPool(t *testing.T){
 p:=newSocketPool(nil)
 for i:=0;i<maxAccountSockets;i++{if !p.claim(a){t.Fatal("premature limit")}}
 if p.claim(a){t.Fatal("account limit not applied")}
 p.release(a);if !p.claim(a){t.Fatal("slot not released")}
 if _,err:=ParseOrigins("https://example.com/path");err==nil{t.Fatal("invalid origin accepted")}
}
