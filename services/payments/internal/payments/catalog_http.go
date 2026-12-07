package payments

import(
 "crypto/rand"
 "encoding/hex"
 "net/http"
 "net/url"
 "strconv"
 "strings"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/identityclient"
)
func registerCatalog(mux *http.ServeMux,h *handler){
 for _,v:=range []struct{pattern string;write bool;fn action}{
  {"GET /catalog",false,h.catalog},{"GET /catalog/me",false,h.myCatalog},{"POST /catalog",true,h.createProduct},
  {"GET /catalog/{id}",false,h.product},{"PUT /catalog/{id}/active",true,h.setActive},
  {"POST /catalog/{id}/purchase",true,h.purchase},{"GET /catalog/{id}/content",false,h.content},
  {"GET /purchases/me",false,h.purchases},
 }{
  method,path,_:=strings.Cut(v.pattern," ");mux.HandleFunc(method+" /internal/v1"+path,h.protect(false,v.write,v.fn))
 }
}
func(h *handler) catalogStore(w http.ResponseWriter,r *http.Request)(CatalogStore,bool){
 if id:=r.PathValue("id");id!=""&&!accountID(id){fail(w,404,"product_not_found");return nil,false}
 s,ok:=h.store.(CatalogStore);if !ok{fail(w,503,"storage_unavailable")};return s,ok
}
func(h *handler) createProduct(w http.ResponseWriter,r *http.Request,p identityclient.Principal){
 s,ok:=h.catalogStore(w,r);if !ok{return}
 var in struct{
  Kind string `json:"kind"`
  Title string `json:"title"`
  Description string `json:"description"`
  Content string `json:"content"`
  Price int64 `json:"price"`
  Duration int `json:"duration_days"`
 }
 if !decodeLimit(w,r,&in,32768){return}
 var raw [16]byte;if _,err:=rand.Read(raw[:]);err!=nil{fail(w,500,"internal_error");return}
 v:=Product{ID:hex.EncodeToString(raw[:]),Creator:p.AccountID,Kind:in.Kind,Title:strings.TrimSpace(in.Title),Description:strings.TrimSpace(in.Description),Content:strings.TrimSpace(in.Content),Price:in.Price,Duration:in.Duration}
 if !v.Valid(){fail(w,400,"invalid_product");return}
 out,err:=s.CreateProduct(r.Context(),v);if err!=nil{storeError(w,err);return};httpkit.JSON(w,201,out)
}
func(h *handler) catalog(w http.ResponseWriter,r *http.Request,p identityclient.Principal){h.listCatalog(w,r,p,false)}
func(h *handler) myCatalog(w http.ResponseWriter,r *http.Request,p identityclient.Principal){h.listCatalog(w,r,p,true)}
func(h *handler) listCatalog(w http.ResponseWriter,r *http.Request,p identityclient.Principal,own bool){
 s,ok:=h.catalogStore(w,r);if !ok{return}
 q,err:=url.ParseQuery(r.URL.RawQuery);if err!=nil||len(q["after"])>1||len(q["limit"])>1{fail(w,400,"invalid_query");return}
 after:=q.Get("after");if after!=""&&!idPattern.MatchString(after){fail(w,400,"invalid_cursor");return}
 limit:=20;if raw:=q.Get("limit");raw!=""{limit,err=strconv.Atoi(raw);if err!=nil||limit<1||limit>50{fail(w,400,"invalid_limit");return}}
 items,err:=s.Catalog(r.Context(),p.AccountID,after,limit+1,own);if err!=nil{storeError(w,err);return}
 next:="";if len(items)>limit{items=items[:limit];next=items[len(items)-1].ID};if items==nil{items=[]Product{}}
 httpkit.JSON(w,200,map[string]any{"items":items,"next_cursor":next,"unit":"test_credit"})
}
func(h *handler) product(w http.ResponseWriter,r *http.Request,p identityclient.Principal){
 s,ok:=h.catalogStore(w,r);if !ok{return}
 v,err:=s.Product(r.Context(),r.PathValue("id"));if err!=nil{storeError(w,err);return}
 if !v.Active&&v.Creator!=p.AccountID{fail(w,404,"product_not_found");return};httpkit.JSON(w,200,v)
}
func(h *handler) setActive(w http.ResponseWriter,r *http.Request,p identityclient.Principal){
 s,ok:=h.catalogStore(w,r);if !ok{return}
 var in struct{Active *bool `json:"active"`};if !decode(w,r,&in){return}
 if in.Active==nil{fail(w,400,"invalid_product");return}
 v,err:=s.SetActive(r.Context(),r.PathValue("id"),p.AccountID,*in.Active);if err!=nil{storeError(w,err);return};httpkit.JSON(w,200,v)
}
func(h *handler) purchase(w http.ResponseWriter,r *http.Request,p identityclient.Principal){
 s,ok:=h.catalogStore(w,r);if !ok{return}
 var in struct{Request string `json:"request_id"`;ExpectedPrice int64 `json:"expected_price"`};if !decode(w,r,&in){return}
 if !idPattern.MatchString(in.Request)||in.ExpectedPrice<1||in.ExpectedPrice>MaxAmount{fail(w,400,"invalid_operation");return}
 product,err:=s.Product(r.Context(),r.PathValue("id"));if err!=nil{storeError(w,err);return}
 exists,err:=h.identity.AccountExists(r.Context(),product.Creator);if err!=nil{fail(w,503,"identity_unavailable");return};if !exists{fail(w,404,"creator_not_found");return}
 v,err:=s.Buy(r.Context(),p.AccountID,product.ID,in.Request,in.ExpectedPrice);if err!=nil{storeError(w,err);return};httpkit.JSON(w,200,v)
}
func(h *handler) content(w http.ResponseWriter,r *http.Request,p identityclient.Principal){
 s,ok:=h.catalogStore(w,r);if !ok{return}
 v,err:=s.Access(r.Context(),r.PathValue("id"),p.AccountID);if err!=nil{storeError(w,err);return}
 httpkit.JSON(w,200,map[string]any{"product":v,"content":v.Content})
}
func(h *handler) purchases(w http.ResponseWriter,r *http.Request,p identityclient.Principal){
 s,ok:=h.catalogStore(w,r);if !ok{return}
 before,limit,ok:=page(w,r);if !ok{return}
 items,err:=s.Purchases(r.Context(),p.AccountID,before,limit+1);if err!=nil{storeError(w,err);return}
 next:="";if len(items)>limit{items=items[:limit];next=strconv.FormatInt(items[len(items)-1].Seq,10)};if items==nil{items=[]Purchase{}}
 httpkit.JSON(w,200,map[string]any{"items":items,"next_cursor":next,"unit":"test_credit"})
}
