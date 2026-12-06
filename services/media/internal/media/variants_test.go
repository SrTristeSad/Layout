package media

import (
 "bytes"
 "context"
 "image"
 "image/color"
 "image/png"
 "net/http/httptest"
 "testing"
)
func TestResizeAndIntegrity(t *testing.T){
 im:=image.NewNRGBA(image.Rect(0,0,1024,512))
 im.SetNRGBA(0,0,color.NRGBA{255,0,0,128})
 var buf bytes.Buffer
 if err:=png.Encode(&buf,im);err!=nil{t.Fatal(err)}
 f,data,err:=sanitize(buf.Bytes(),"image/png");if err!=nil{t.Fatal(err)}
 for _,tc:=range []struct{max,w,h int}{{256,256,128},{768,768,384},{1600,1024,512}}{
  resized,err:=resize(context.Background(),data,f,tc.max);if err!=nil{t.Fatal(err)}
  cfg,_,err:=image.DecodeConfig(bytes.NewReader(resized))
  if err!=nil||cfg.Width!=tc.w||cfg.Height!=tc.h{t.Fatalf("size: %+v %v",cfg,err)}
 }
 if w,h:=fit(1,4096,256);w!=1||h!=256{t.Fatal(w,h)}
 if _,err=verifiedBytes(bytes.NewReader(data),f);err!=nil{t.Fatal(err)}
 bad:=bytes.Clone(data);bad[len(bad)-1]^=1
 if _,err=verifiedBytes(bytes.NewReader(bad),f);err!=ErrIntegrity{t.Fatal("corruption accepted",err)}
 if _,err=verifiedBytes(bytes.NewReader(append(bytes.Clone(data),0)),f);err!=ErrIntegrity{t.Fatal("extra bytes accepted",err)}
}
func TestVariantDownload(t *testing.T){
 local,err:=NewLocal(t.TempDir());if err!=nil{t.Fatal(err)}
 im:=image.NewRGBA(image.Rect(0,0,512,256));var buf bytes.Buffer
 if err=png.Encode(&buf,im);err!=nil{t.Fatal(err)}
 f,data,err:=sanitize(buf.Bytes(),"image/png");if err!=nil{t.Fatal(err)}
 f.ID=id;f.OwnerID=a
 ctx:=context.Background()
 if err=local.Put(ctx,id,data);err!=nil{t.Fatal(err)}
 s:=&storeFake{f:f};auth:=&authFake{actor:a};h:=New(s,local,auth)
 send:=func(query string,want int)*httptest.ResponseRecorder{
  t.Helper();r:=httptest.NewRequest("GET","/internal/v1/files/"+id+"/content"+query,nil)
  r.Header.Set("Authorization","Bearer test");w:=httptest.NewRecorder();h.ServeHTTP(w,r)
  if w.Code!=want{t.Fatalf("%s: %d",query,w.Code)};return w
 }
 w:=send("?variant=thumb",200)
 cfg,_,err:=image.DecodeConfig(w.Body);if err!=nil||cfg.Width!=256||cfg.Height!=128{t.Fatal(cfg,err)}
 send("?variant=arbitrary",400)
 send("?variant=thumb&variant=large",400)
 auth.actor=b;send("?variant=thumb",404);auth.actor=a
 if err=local.Remove(ctx,id);err!=nil{t.Fatal(err)}
 data[len(data)-1]^=1
 if err=local.Put(ctx,id,data);err!=nil{t.Fatal(err)}
 send("",503);send("?variant=thumb",503)
}
