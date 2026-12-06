package chat

import (
 "context"
 "net/http/httptest"
 "strings"
 "testing"

 "github.com/SrTristeSad/Layout/packages/identityclient"
 "github.com/SrTristeSad/Layout/packages/socialclient"
)
type fakeIdentity struct{actor string;exists bool;err error}
func(f *fakeIdentity) Introspect(context.Context,string)(identityclient.Principal,error){return identityclient.Principal{AccountID:f.actor,Permissions:[]string{"account.self"}},f.err}
func(f *fakeIdentity) AccountExists(context.Context,string)(bool,error){return f.exists,nil}
type fakeSocial struct{blocked bool;err error}
func(f *fakeSocial) Check(_ context.Context,_ string,targets []string)(map[string]socialclient.Relation,error){
 out:=map[string]socialclient.Relation{};for _,id:=range targets{out[id]=socialclient.Relation{Blocked:f.blocked}};return out,f.err
}
type fakeStore struct{Store; sent,created,read int}
func(f *fakeStore) Get(_ context.Context,id,actor string)(Conversation,error){
 if actor!=a||id!=c{return Conversation{},ErrMissing};return Conversation{ID:c,PeerID:b,LastSeq:2},nil
}
func(f *fakeStore) Create(_ context.Context,_ ,actor,peer string)(Conversation,error){f.created++;return Conversation{ID:c,PeerID:peer},nil}
func(f *fakeStore) Send(_ context.Context,id,actor,client,body string)(Message,error){f.sent++;return Message{ConversationID:id,SenderID:actor,ClientID:client,Body:body,Seq:1},nil}
func(f *fakeStore) History(_ context.Context,id,actor string,_ int64,_ int)([]Message,error){if actor!=a||id!=c{return nil,ErrMissing};return []Message{{Body:"old"}},nil}
func(f *fakeStore) Read(_ context.Context,id,actor string,seq int64)(Conversation,error){f.read++;return Conversation{ID:id,PeerID:b,ReadSeq:seq},nil}
func TestChatAPI(t *testing.T){
 s:=&fakeStore{};identity:=&fakeIdentity{actor:a,exists:true};social:=&fakeSocial{}
 h:=New(s,identity,social)
 send:=func(method,path,body string,auth bool,want int){
  t.Helper();r:=httptest.NewRequest(method,"/internal/v1/conversations"+path,strings.NewReader(body));r.Header.Set("Content-Type","application/json");r.Header.Set("X-User-ID",b)
  if auth{r.Header.Set("Authorization","Bearer test")};w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=want{t.Fatalf("%s: %d %s",path,w.Code,w.Body.String())}
 }
 input:=`{"peer_id":"`+b+`"}`
 msg:=`{"client_id":"`+a+`","body":"hello"}`
 send("POST","",input,false,401)
 send("POST","",`{"peer_id":"`+a+`"}`,true,400)
 identity.exists=false;send("POST","",input,true,404);identity.exists=true
 social.blocked=true;send("POST","",input,true,409);social.blocked=false
 send("POST","",input,true,200)
 identity.actor=b;send("POST","/"+c+"/messages",msg,true,404);identity.actor=a
 social.blocked=true;send("POST","/"+c+"/messages",msg,true,409)
 send("GET","/"+c+"/messages","",true,200)
 send("PUT","/"+c+"/read",`{"seq":2}`,true,409)
 social.blocked=false;social.err=socialclient.ErrUnavailable;send("POST","/"+c+"/messages",msg,true,503);social.err=nil
 send("POST","/"+c+"/messages",`{"client_id":"`+a+`","body":"hello","sender_id":"fake"}`,true,400)
 send("POST","/"+c+"/messages",msg,true,200)
 send("PUT","/"+c+"/read",`{"seq":3}`,true,400)
 send("PUT","/"+c+"/read",`{"seq":2}`,true,200)
 if s.sent!=1||s.created!=1||s.read!=1{t.Fatal("unexpected writes")}
}
