package payments

import(
 "context"
 "database/sql"
 "errors"
 "strings"
 "time"
 "unicode"
 "unicode/utf8"
)
var ErrMissing=errors.New("product not found")
var ErrUnavailable=errors.New("product unavailable")
var ErrOwned=errors.New("product already owned")
type Product struct{
 ID string `json:"id"`
 Creator string `json:"creator_id"`
 Kind string `json:"kind"`
 Title string `json:"title"`
 Description string `json:"description"`
 Price int64 `json:"price"`
 Duration int `json:"duration_days"`
 Active bool `json:"active"`
 Created time.Time `json:"created_at"`
 Content string `json:"-"`
}
func textOK(v string,min,max int)bool{
 if !utf8.ValidString(v)||strings.TrimSpace(v)!=v||utf8.RuneCountInString(v)<min||utf8.RuneCountInString(v)>max{return false}
 for _,r:=range v{if unicode.IsControl(r)&&r!='\n'&&r!='\t'{return false}};return true
}
func(p Product) Valid()bool{
 return accountID(p.ID)&&accountID(p.Creator)&&textOK(p.Title,1,100)&&textOK(p.Description,0,500)&&textOK(p.Content,1,5000)&&p.Price>=1&&p.Price<=MaxAmount&&((p.Kind=="content"&&p.Duration==0)||(p.Kind=="subscription"&&p.Duration>=1&&p.Duration<=365))
}
type Purchase struct{
 Seq int64 `json:"ledger_seq"`
 Buyer string `json:"buyer_id"`
 Request string `json:"request_id"`
 Product string `json:"product_id"`
 Price int64 `json:"price"`
 ExpiresAt *time.Time `json:"expires_at"`
 Created time.Time `json:"created_at"`
}
type CatalogStore interface{
 CreateProduct(context.Context,Product)(Product,error)
 Product(context.Context,string)(Product,error)
 Catalog(context.Context,string,string,int,bool)([]Product,error)
 SetActive(context.Context,string,string,bool)(Product,error)
 Buy(context.Context,string,string,string,int64)(Purchase,error)
 Purchases(context.Context,string,int64,int)([]Purchase,error)
 Access(context.Context,string,string)(Product,error)
}
const productCols="id,creator_id,kind,title,description,price,duration_days,active,created_at"
const purchaseCols="ledger_seq,buyer_id,request_id,product_id,price,expires_at,created_at"
func scanProduct(s scanner)(v Product,err error){
 err=s.Scan(&v.ID,&v.Creator,&v.Kind,&v.Title,&v.Description,&v.Price,&v.Duration,&v.Active,&v.Created)
 if errors.Is(err,sql.ErrNoRows){err=ErrMissing};return
}
func scanPurchase(s scanner)(v Purchase,err error){
 err=s.Scan(&v.Seq,&v.Buyer,&v.Request,&v.Product,&v.Price,&v.ExpiresAt,&v.Created)
 if errors.Is(err,sql.ErrNoRows){err=ErrMissing};return
}
func(p Postgres) CreateProduct(ctx context.Context,v Product)(Product,error){
 if !v.Valid(){return Product{},ErrInvalid}
 return scanProduct(p.DB.QueryRowContext(ctx,"INSERT INTO digital_products(id,creator_id,kind,title,description,content,price,duration_days) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING "+productCols,v.ID,v.Creator,v.Kind,v.Title,v.Description,v.Content,v.Price,v.Duration))
}
func(p Postgres) Product(ctx context.Context,id string)(Product,error){
 return scanProduct(p.DB.QueryRowContext(ctx,"SELECT "+productCols+" FROM digital_products WHERE id=$1",id))
}
func(p Postgres) Catalog(ctx context.Context,creator,after string,limit int,own bool)([]Product,error){
 if !accountID(creator)||limit<1||limit>51{return nil,ErrInvalid}
 rows,err:=p.DB.QueryContext(ctx,"SELECT "+productCols+" FROM digital_products WHERE id>$2 AND (($4::boolean AND creator_id=$1) OR (NOT $4::boolean AND active)) ORDER BY id LIMIT $3",creator,after,limit,own);if err!=nil{return nil,err};defer rows.Close()
 out:=[]Product{};for rows.Next(){v,e:=scanProduct(rows);if e!=nil{return nil,e};out=append(out,v)};return out,rows.Err()
}
func(p Postgres) SetActive(ctx context.Context,id,creator string,active bool)(Product,error){
 return scanProduct(p.DB.QueryRowContext(ctx,"UPDATE digital_products SET active=$3 WHERE id=$1 AND creator_id=$2 RETURNING "+productCols,id,creator,active))
}
func(p Postgres) Buy(ctx context.Context,buyer,id,request string,expectedPrice int64)(Purchase,error){
 if !accountID(buyer)||!accountID(id)||!idPattern.MatchString(request)||expectedPrice<1||expectedPrice>MaxAmount{return Purchase{},ErrInvalid}
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return Purchase{},err};defer tx.Rollback()
 // Product lock serializes purchase/renewal and sale state. Ledger request
 // uniqueness also guards reuse of a request ID across distinct products.
 product,err:=scanProduct(tx.QueryRowContext(ctx,"SELECT "+productCols+" FROM digital_products WHERE id=$1 FOR UPDATE",id));if err!=nil{return Purchase{},err}
 prev,err:=scanPurchase(tx.QueryRowContext(ctx,"SELECT "+purchaseCols+" FROM product_purchases WHERE buyer_id=$1 AND request_id=$2",buyer,request))
 if err==nil{if prev.Product!=id||prev.Price!=expectedPrice{return Purchase{},ErrConflict};return prev,tx.Commit()}
 if !errors.Is(err,ErrMissing){return Purchase{},err}
 if product.Creator==buyer{return Purchase{},ErrInvalid}
 if !product.Active{return Purchase{},ErrUnavailable}
 if product.Price!=expectedPrice{return Purchase{},ErrConflict}
 var old sql.NullTime
 err=tx.QueryRowContext(ctx,"SELECT expires_at FROM product_entitlements WHERE buyer_id=$1 AND product_id=$2",buyer,id).Scan(&old)
 if err==nil&&product.Kind=="content"{return Purchase{},ErrOwned}
 if err!=nil&&!errors.Is(err,sql.ErrNoRows){return Purchase{},err}
 var expires *time.Time
 if product.Kind=="subscription"{
  var end time.Time
  if err=tx.QueryRowContext(ctx,"SELECT GREATEST(clock_timestamp(),COALESCE($1::timestamptz,clock_timestamp()))+($2::integer*interval '24 hours')",old,product.Duration).Scan(&end);err!=nil{return Purchase{},err}
  // Prevent unreasonable prepaid durations; one year from current time.
  if end.After(time.Now().Add(366*24*time.Hour)){return Purchase{},ErrCapacity};expires=&end
 }
 entry,err:=applyTx(ctx,tx,Command{Actor:buyer,Request:request,Kind:"purchase",Debit:buyer,Credit:product.Creator,Amount:product.Price,Reason:id});if err!=nil{return Purchase{},err}
 // A ledger record and its purchase are inseparable. A conflicting key
 // from another product or operation is rejected by applyTx.
 v,err:=scanPurchase(tx.QueryRowContext(ctx,"INSERT INTO product_purchases(ledger_seq,buyer_id,request_id,product_id,price,expires_at) VALUES($1,$2,$3,$4,$5,$6) RETURNING "+purchaseCols,entry.Seq,buyer,request,id,product.Price,expires))
 if err!=nil{return Purchase{},err}
 if _,err=tx.ExecContext(ctx,"INSERT INTO product_entitlements(buyer_id,product_id,expires_at) VALUES($1,$2,$3) ON CONFLICT(buyer_id,product_id) DO UPDATE SET expires_at=EXCLUDED.expires_at",buyer,id,expires);err!=nil{return Purchase{},err}
 return v,tx.Commit()
}
func(p Postgres) Purchases(ctx context.Context,buyer string,before int64,limit int)([]Purchase,error){
 if !accountID(buyer)||before<0||limit<1||limit>51{return nil,ErrInvalid}
 rows,err:=p.DB.QueryContext(ctx,"SELECT "+purchaseCols+" FROM product_purchases WHERE buyer_id=$1 AND ($2::bigint=0 OR ledger_seq<$2) ORDER BY ledger_seq DESC LIMIT $3",buyer,before,limit);if err!=nil{return nil,err};defer rows.Close()
 out:=[]Purchase{};for rows.Next(){v,e:=scanPurchase(rows);if e!=nil{return nil,e};out=append(out,v)};return out,rows.Err()
}
func(p Postgres) Access(ctx context.Context,id,actor string)(v Product,err error){
 // Sale deactivation does not revoke paid access. This is the only path
 // that reads product content; never return it from catalog or purchase.
 err=p.DB.QueryRowContext(ctx,`SELECT id,creator_id,kind,title,description,price,duration_days,active,created_at,content
 FROM digital_products p WHERE id=$1 AND (creator_id=$2 OR EXISTS(SELECT 1 FROM product_entitlements e WHERE e.product_id=p.id AND e.buyer_id=$2 AND (e.expires_at IS NULL OR e.expires_at>clock_timestamp())))`,id,actor).Scan(&v.ID,&v.Creator,&v.Kind,&v.Title,&v.Description,&v.Price,&v.Duration,&v.Active,&v.Created,&v.Content)
 if errors.Is(err,sql.ErrNoRows){err=ErrMissing};return
}
