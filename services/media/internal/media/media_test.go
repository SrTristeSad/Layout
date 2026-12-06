package media

import (
 "bytes"
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "image"
 "image/color"
 "image/png"
 "net/http/httptest"
 "os"
 "strings"
 "testing"
 "time"

 "github.com/SrTristeSad/Layout/packages/identityclient"
)
const a="00112233445566778899aabbccddeeff"
const b="11112233445566778899aabbccddeeff"
const id="22112233445566778899aabbccddeeff"
func sample(t *testing.T)[]byte{
 t.Helper();im:=image.NewRGBA(image.Rect(0,0,8,8));im.Set(0,0,color.RGBA{255,0,0,255})
 var buf bytes.Buffer;if err:=png.Encode(&buf,im);err!=nil{t.Fatal(err)};return buf.Bytes()
}
func TestImageSanitize(t *testing.T){
 src:=append(sample(t),[]byte("trailing-payload")...)
 f,clean,err:=sanitize(src,"image/png")
 if err!=nil||f.Width!=8||f.Height!=8||f.Size!=int64(len(clean))||len(f.SHA256)!=64||bytes.Contains(clean,[]byte("trailing-payload")){t.Fatal(f,err)}
 if _,_,err=sanitize(src,"image/jpeg");!errors.Is(err,ErrImage){t.Fatal("mime mismatch accepted",err)}
 if _,_,err=sanitize([]byte("<svg>"),"image/png");!errors.Is(err,ErrImage){t.Fatal("invalid image accepted",err)}
 var buf bytes.Buffer
 if err=png.Encode(&buf,image.NewGray(image.Rect(0,0,4097,1)));err!=nil{t.Fatal(err)}
 if _,_,err=sanitize(buf.Bytes(),"image/png");!errors.Is(err,ErrImageSize){t.Fatal("oversize accepted",err)}
}
func TestLocalStorage(t *testing.T){
 s,err:=NewLocal(t.TempDir());if err!=nil{t.Fatal(err)};ctx:=context.Background()
 if err=s.Put(ctx,"../escape",[]byte("bad"));err==nil{t.Fatal("traversal accepted")}
 if err=s.Put(ctx,id,[]byte("good"));err!=nil{t.Fatal(err)}
 if err=s.Put(ctx,id,[]byte("overwrite"));err==nil{t.Fatal("overwrite accepted")}
 f,err:=s.Open(ctx,id);if err!=nil{t.Fatal(err)};f.Close()
 if err=s.Remove(ctx,id);err!=nil{t.Fatal(err)}
 if _,err=s.Open(ctx,id);!errors.Is(err,os.ErrNotExist){t.Fatal(err)}
}
type authFake struct{actor string;err error}
func(f *authFake) Introspect(context.Context,string)(identityclient.Principal,error){return identityclient.Principal{AccountID:f.actor,Permissions:[]string{"account.self"}},f.err}
type storeFake struct{Store;f File}
func(s *storeFake) Create(_ context.Context,f File)(File,error){s.f=f;return f,nil}
func(s *storeFake) Get(_ context.Context,actor,id string)(File,error){if s.f.ID!=id||s.f.OwnerID!=actor{return File{},ErrMissing};return s.f,nil}
func(s *storeFake) Delete(_ context.Context,actor,id string)error{if s.f.ID!=id||s.f.OwnerID!=actor{return ErrMissing};s.f=File{};return nil}
func TestOwnerAccess(t *testing.T){
 local,err:=NewLocal(t.TempDir());if err!=nil{t.Fatal(err)}
 s:=&storeFake{};auth:=&authFake{actor:a}
 h:=New(s,local,auth)
 send:=func(method,path,ct string,body []byte,want int)*httptest.ResponseRecorder{
  t.Helper();r:=httptest.NewRequest(method,"/internal/v1/files"+path,bytes.NewReader(body))
  r.Header.Set("Authorization","Bearer test");r.Header.Set("X-User-ID",b);r.Header.Set("Content-Type",ct)
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=want{t.Fatalf("%s: %d %s",path,w.Code,w.Body.String())};return w
 }
 send("POST","","image/svg+xml",[]byte("<svg>"),415)
 send("POST","","image/png",[]byte("invalid"),400)
 w:=send("POST","","image/png",sample(t),201)
 var f File;if json.Unmarshal(w.Body.Bytes(),&f)!=nil||f.OwnerID!=a||!idPattern.MatchString(f.ID){t.Fatal("invalid response")}
 auth.actor=b;send("GET","/"+f.ID,"",nil,404);send("GET","/"+f.ID+"/content","",nil,404);send("DELETE","/"+f.ID,"",nil,404)
 auth.actor=a;auth.err=identityclient.ErrUnavailable;send("GET","/"+f.ID+"/content","",nil,503);auth.err=nil
 w=send("GET","/"+f.ID+"/content","",nil,200)
 if w.Header().Get("Content-Type")!="image/png"||!strings.Contains(w.Header().Get("Cache-Control"),"no-store"){t.Fatal("unsafe headers")}
 send("DELETE","/"+f.ID,"",nil,204);send("GET","/"+f.ID+"/content","",nil,404)
}
func TestPostgresMedia(t *testing.T){
 dsn:=os.Getenv("MEDIA_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 defer db.Exec("DELETE FROM media_files WHERE owner_id=$1",a)
 f:=File{ID:id,OwnerID:a,ContentType:"image/png",Width:8,Height:8,Size:100,SHA256:strings.Repeat("a",64)}
 if _,err=p.Create(ctx,f);err!=nil{t.Fatal(err)}
 if _,err=p.Get(ctx,b,id);!errors.Is(err,ErrMissing){t.Fatal("wrong owner",err)}
 if err=p.Delete(ctx,b,id);!errors.Is(err,ErrMissing){t.Fatal("wrong owner delete",err)}
 items,err:=p.List(ctx,a,"",10);if err!=nil||len(items)!=1{t.Fatal(items,err)}
 // Fill the owner's storage with synthetic metadata, without allocating disk.
 for i:=0;i<10;i++{v:=f;v.ID=strings.Repeat("0",30)+hexByte(i);v.Size=MaxOutput;if _,err=p.Create(ctx,v);err!=nil{t.Fatal(err)}}
 f.ID=strings.Repeat("f",32);f.Size=MaxOutput
 if _,err=p.Create(ctx,f);!errors.Is(err,ErrQuota){t.Fatal("quota not enforced",err)}
 if err=p.Delete(ctx,a,id);err!=nil{t.Fatal(err)}
}
func hexByte(i int)string{return "0"+string("0123456789abcdef"[i])}
