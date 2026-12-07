package payments

import(
 "context"
 "net/http/httptest"
 "strings"
 "testing"
)
type catalogFake struct{fakeStore;v Product;buyer string;paid bool}
func(f *catalogFake) CreateProduct(_ context.Context,v Product)(Product,error){v.Active=true;f.v=v;return v,nil}
func(f *catalogFake) Product(_ context.Context,id string)(Product,error){if id!=f.v.ID{return Product{},ErrMissing};return f.v,nil}
func(f *catalogFake) Catalog(context.Context,string,string,int,bool)([]Product,error){return []Product{f.v},nil}
func(f *catalogFake) SetActive(_ context.Context,id,actor string,active bool)(Product,error){if id!=f.v.ID||actor!=f.v.Creator{return Product{},ErrMissing};f.v.Active=active;return f.v,nil}
func(f *catalogFake) Buy(_ context.Context,buyer,id,req string,price int64)(Purchase,error){if id!=f.v.ID||price!=f.v.Price{return Purchase{},ErrConflict};f.buyer=buyer;f.paid=true;return Purchase{Seq:1,Buyer:buyer,Product:id,Request:req,Price:price},nil}
func(f *catalogFake) Purchases(context.Context,string,int64,int)([]Purchase,error){return []Purchase{},nil}
func(f *catalogFake) Access(_ context.Context,id,actor string)(Product,error){if id!=f.v.ID||(actor!=f.v.Creator&&(!f.paid||actor!=f.buyer)){return Product{},ErrMissing};return f.v,nil}
func TestCatalogHTTP(t *testing.T){
 f:=&catalogFake{v:Product{ID:c,Creator:b,Kind:"content",Title:"Title",Content:"secret payload",Price:20,Active:true}}
 auth:=&fakeIdentity{exists:true};h:=New(f,auth)
 send:=func(method,path,body string,session bool,want int)string{
  t.Helper();r:=httptest.NewRequest(method,"/internal/v1"+path,strings.NewReader(body));r.Header.Set("Content-Type","application/json");if session{r.Header.Set("Authorization","Bearer test")}
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=want{t.Fatal(path,w.Code,w.Body.String())};return w.Body.String()
 }
 path:="/catalog/"+c
 send("GET",path+"/content","",false,401)
 send("GET",path+"/content","",true,404)
 for _,url:=range []string{"/catalog",path}{if body:=send("GET",url,"",true,200);strings.Contains(body,"secret payload"){t.Fatal(body)}}
 send("PUT",path+"/active",`{"active":false}`,true,404)
 req:=`{"request_id":"`+a+`","expected_price":20}`
 auth.exists=false;send("POST",path+"/purchase",req,true,404);auth.exists=true
 send("POST",path+"/purchase",req,true,200)
 if f.buyer!=a{t.Fatal(f.buyer)}
 if body:=send("GET",path+"/content","",true,200);!strings.Contains(body,"secret payload"){t.Fatal(body)}
 send("POST","/catalog",`{"kind":"subscription","title":"x","content":"text","price":1,"duration_days":0}`,true,400)
 send("POST","/catalog",`{"kind":"content","title":"x","content":"new private payload","price":1,"creator_id":"`+b+`"}`,true,400)
 body:=send("POST","/catalog",`{"kind":"content","title":"x","content":"new private payload","price":1}`,true,201)
 if f.v.Creator!=a||strings.Contains(body,"new private payload"){t.Fatal(body,f.v.Creator)}
}
